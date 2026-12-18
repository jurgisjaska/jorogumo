package emotion

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/jurgisjaska/jorogumo/internal/hardware"
	"github.com/knights-analytics/hugot"
	"github.com/knights-analytics/hugot/pipelines"
)

// HugotDetector runs a local GoEmotions ONNX transformer in pure Go using Hugot.
// If the model is still downloading, fails to load, or is disabled, it falls back gracefully
// to the in-process heuristic detector so requests are never blocked.
type HugotDetector struct {
	cfg Config

	mu        sync.RWMutex
	inferMu   sync.Mutex
	session   *hugot.Session
	pipeline  *pipelines.TextClassificationPipeline
	threshold float32
	closed    bool
}

type hfModelConfig struct {
	ProblemType string `json:"problem_type"`
}

// CreateHugotDetector initializes a HugotDetector configured for local ONNX inference.
// Call Load or StartAsync to download (if needed) and load the model into memory.
func CreateHugotDetector(cfg Config) *HugotDetector {
	defaults := DefaultConfig()
	if strings.TrimSpace(cfg.Model) == "" {
		cfg.Model = defaults.Model
		if strings.TrimSpace(cfg.OnnxFile) == "" {
			cfg.OnnxFile = defaults.OnnxFile
		}
	}
	if strings.TrimSpace(cfg.ModelDir) == "" {
		cfg.ModelDir = defaults.ModelDir
	}

	return &HugotDetector{
		cfg: cfg,
	}
}

// StartAsync downloads (when not already cached) and loads the ONNX model in the background
// so the Jorogumo Brain starts accepting HTTP/SSE traffic immediately.
func (d *HugotDetector) StartAsync(ctx context.Context) {
	if !d.cfg.Enabled {
		slog.Info("local ONNX emotion model disabled; using heuristic fallback")
		return
	}

	go func() {
		start := time.Now()
		slog.Info("loading local emotion model", "model", d.cfg.Model, "dir", d.cfg.ModelDir)
		if err := d.Load(ctx); err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return
			}
			slog.Warn("local emotion model unavailable; continuing with heuristic fallback", "model", d.cfg.Model, "error", err)
			return
		}
		slog.Info("local emotion model ready", "model", d.cfg.Model, "load_ms", time.Since(start).Milliseconds())
	}()
}

// Load ensures the ONNX model is present on disk and initializes the pure-Go Hugot pipeline.
func (d *HugotDetector) Load(ctx context.Context) error {
	if !d.cfg.Enabled {
		return nil
	}

	d.mu.RLock()
	alreadyReady := d.pipeline != nil
	closed := d.closed
	d.mu.RUnlock()
	if closed {
		return errors.New("emotion detector is closed")
	}
	if alreadyReady {
		return nil
	}

	if err := os.MkdirAll(d.cfg.ModelDir, 0o755); err != nil {
		return fmt.Errorf("create emotion model directory: %w", err)
	}

	modelPath, err := d.ensureModelFiles(ctx)
	if err != nil {
		return err
	}

	isMultiLabel := detectMultiLabelModel(modelPath)
	opts := []hugot.TextClassificationOption{pipelines.WithMultiLabel()}
	threshold := d.cfg.Threshold
	if isMultiLabel {
		opts = append(opts, pipelines.WithSigmoid())
		if threshold <= 0 {
			threshold = defaultSigmoidThreshold
		}
	} else {
		opts = append(opts, pipelines.WithSoftmax())
		if threshold <= 0 {
			threshold = defaultSoftmaxThreshold
		}
	}

	session, err := hugot.NewGoSession(ctx)
	if err != nil {
		return fmt.Errorf("create hugot go session: %w", err)
	}

	pipelineCfg := hugot.TextClassificationConfig{
		ModelPath: modelPath,
		Name:      "jorogumo-goemotions",
		Options:   opts,
	}
	pipe, err := hugot.NewPipeline(session, pipelineCfg)
	if err != nil {
		_ = session.Destroy()
		return fmt.Errorf("create emotion classification pipeline: %w", err)
	}

	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		_ = session.Destroy()
		return errors.New("emotion detector is closed")
	}
	d.session = session
	d.pipeline = pipe
	d.threshold = threshold
	d.mu.Unlock()

	return nil
}

// Ready reports whether the local ONNX pipeline is loaded and serving inference.
func (d *HugotDetector) Ready() bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.pipeline != nil && !d.closed
}

// Detect classifies text into a Jorogumo facial expression using the local ONNX model when ready,
// falling back to DetectHeuristic if the model is still loading or encounters an error.
func (d *HugotDetector) Detect(ctx context.Context, text string) Result {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return Result{Expression: hardware.ExpressionIdle, Label: "neutral", Source: SourceHeuristic}
	}

	d.mu.RLock()
	pipe := d.pipeline
	threshold := d.threshold
	closed := d.closed
	d.mu.RUnlock()

	if pipe == nil || closed {
		return DetectHeuristic(trimmed)
	}

	// Keep special Jorogumo states not represented in GoEmotions (e.g., sleepy/bored/playful) responsive.
	if special := detectNonGoEmotionsCue(trimmed); special != "" {
		return Result{
			Expression: special,
			Label:      special,
			Score:      0.6,
			Source:     SourceHeuristic,
		}
	}

	d.inferMu.Lock()
	out, err := pipe.RunPipeline(ctx, []string{trimmed})
	d.inferMu.Unlock()
	if err != nil || out == nil || len(out.ClassificationOutputs) == 0 {
		if err != nil {
			slog.Debug("emotion ONNX inference failed; using heuristic fallback", "error", err)
		}
		return DetectHeuristic(trimmed)
	}

	rawOutputs := out.ClassificationOutputs[0]
	scores := make([]LabelScore, 0, len(rawOutputs))
	for _, item := range rawOutputs {
		scores = append(scores, LabelScore{
			Label: item.Label,
			Score: item.Score,
		})
	}

	expr, label, score := SelectExpression(scores, threshold)
	if expr != "" {
		return Result{
			Expression: expr,
			Label:      label,
			Score:      score,
			Source:     SourceONNX,
		}
	}

	// Model classified the text as neutral; check if a question mark or mild cue suggests an expression.
	if fallback := DetectHeuristic(trimmed); fallback.Expression != hardware.ExpressionIdle {
		return fallback
	}

	return Result{
		Expression: hardware.ExpressionIdle,
		Label:      label,
		Score:      score,
		Source:     SourceONNX,
	}
}

// Close releases the underlying Hugot session and model resources.
func (d *HugotDetector) Close() error {
	d.mu.Lock()
	d.closed = true
	session := d.session
	d.session = nil
	d.pipeline = nil
	d.mu.Unlock()

	if session != nil {
		return session.Destroy()
	}
	return nil
}

func (d *HugotDetector) ensureModelFiles(ctx context.Context) (string, error) {
	// Support pointing EMOTION_MODEL directly at a local directory containing model.onnx & tokenizer.json.
	if hasLocalModelFiles(d.cfg.Model) {
		return d.cfg.Model, nil
	}

	cachedDir := cachedModelPath(d.cfg.ModelDir, d.cfg.Model)
	if hasLocalModelFiles(cachedDir) {
		return cachedDir, nil
	}

	opts := hugot.NewDownloadOptions()
	opts.OnnxFilePath = d.cfg.OnnxFile
	opts.Verbose = false

	modelPath, err := hugot.DownloadModel(ctx, d.cfg.Model, d.cfg.ModelDir, opts)
	if err != nil {
		return "", fmt.Errorf("download emotion model %q: %w", d.cfg.Model, err)
	}
	return modelPath, nil
}

func cachedModelPath(modelDir, modelName string) string {
	cleanName := modelName
	if idx := strings.Index(cleanName, ":"); idx >= 0 {
		cleanName = cleanName[:idx]
	}
	return filepath.Join(modelDir, strings.ReplaceAll(cleanName, "/", "_"))
}

func hasLocalModelFiles(dir string) bool {
	if strings.TrimSpace(dir) == "" {
		return false
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	var hasConfig, hasTokenizer, hasOnnx bool
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		switch {
		case name == "config.json":
			hasConfig = true
		case name == "tokenizer.json":
			hasTokenizer = true
		case strings.HasSuffix(name, ".onnx"):
			hasOnnx = true
		}
	}
	return hasConfig && hasTokenizer && hasOnnx
}

func detectMultiLabelModel(modelPath string) bool {
	data, err := os.ReadFile(filepath.Join(modelPath, "config.json"))
	if err != nil {
		return false
	}
	var cfg hfModelConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(cfg.ProblemType), "multi_label_classification")
}

// detectNonGoEmotionsCue catches Jorogumo-specific emotions that have no GoEmotions dataset class.
func detectNonGoEmotionsCue(text string) string {
	lower := strings.ToLower(text)
	switch {
	case containsAny(lower, "sleepy", "goodnight", "good night", "nap", "yawn", "bedtime"):
		return hardware.ExpressionSleepy
	case containsAny(lower, "bored", "boring", "meh"):
		return hardware.ExpressionBored
	case containsAny(lower, "wink", "cheeky", "playful", ";)"):
		return hardware.ExpressionPlayful
	default:
		return ""
	}
}
