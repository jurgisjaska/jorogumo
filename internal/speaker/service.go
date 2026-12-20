package speaker

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

//go:embed embed_worker.py
var embedWorkerScript string

const (
	EngineCAMPPlusMLX = "campplus-mlx"
	EngineAcousticGo  = "acoustic-go"

	// Default cosine similarity thresholds tuned for 192-dim L2-normalized CAM++ embeddings
	// across a small household roster (two unrelated male voices score ~0.45-0.50; same speaker scores ~0.65-0.90).
	defaultNeuralMinScore   = 0.56
	defaultNeuralMinMargin  = 0.06
	defaultAcousticMinScore = 0.65
	defaultAcousticMargin   = 0.03
)

type (
	// Config configures the local neural speaker embedding worker.
	Config struct {
		Enabled    bool
		PythonPath string
		ModelID    string
	}

	// Status reports the active speaker embedding engine state for the Admin UI.
	Status struct {
		Enabled   bool   `json:"enabled"`
		Available bool   `json:"available"`
		Engine    string `json:"engine"`
		Model     string `json:"model,omitempty"`
		Error     string `json:"error,omitempty"`
	}

	// EmbedResult holds a normalized speaker embedding vector and clip metadata.
	EmbedResult struct {
		Embedding   []float64
		DurationSec float64
		Engine      string
		LatencyMs   int64
	}

	// Candidate represents an enrolled household member's stored voiceprint embeddings.
	Candidate struct {
		MemberID   string
		Name       string
		Engine     string
		Centroid   []float64
		Embeddings [][]float64
	}

	// MatchResult summarizes the best matching household speaker (or Matched=false if below threshold).
	MatchResult struct {
		Matched    bool               `json:"matched"`
		MemberID   string             `json:"member_id,omitempty"`
		Name       string             `json:"name,omitempty"`
		Confidence float64            `json:"confidence"`
		Margin     float64            `json:"margin,omitempty"`
		Engine     string             `json:"engine"`
		LatencyMs  int64              `json:"latency_ms,omitempty"`
		Scores     map[string]float64 `json:"scores,omitempty"`
	}

	// Service extracts neural speaker embeddings (via local MLX CAM++ worker, with pure-Go acoustic fallback)
	// and identifies household speakers by cosine similarity.
	Service struct {
		cfg Config

		mu         sync.Mutex
		cmd        *exec.Cmd
		stdin      io.WriteCloser
		stdout     *bufio.Scanner
		scriptPath string
		ready      bool
		starting   bool
		stopped    bool
		lastErr    string
	}
)

// CreateService constructs a speaker identification Service.
func CreateService(cfg Config) *Service {
	if strings.TrimSpace(cfg.PythonPath) == "" {
		cfg.PythonPath = "var/tts-venv/bin/python"
	}
	if strings.TrimSpace(cfg.ModelID) == "" {
		cfg.ModelID = "mlx-community/chatterbox-turbo-fp16"
	}
	return &Service{cfg: cfg}
}

// StartAsync warms up the persistent MLX CAM++ speaker encoder worker in the background.
func (s *Service) StartAsync(ctx context.Context) {
	if s == nil || !s.cfg.Enabled {
		return
	}
	go func() {
		if err := s.ensureWorkerLocked(ctx); err != nil {
			slog.Warn("neural speaker encoder unavailable; using pure-Go acoustic fallback", "error", err)
		} else {
			slog.Info("neural speaker encoder ready", "engine", EngineCAMPPlusMLX, "model", s.cfg.ModelID)
		}
	}()
}

// Stop terminates the background speaker embedding worker cleanly.
func (s *Service) Stop() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopped = true
	s.teardownWorkerLocked()
}

// Status returns the current speaker engine status.
func (s *Service) Status() Status {
	if s == nil || !s.cfg.Enabled {
		return Status{Enabled: false, Available: false, Engine: EngineAcousticGo}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ready {
		return Status{
			Enabled:   true,
			Available: true,
			Engine:    EngineCAMPPlusMLX,
			Model:     s.cfg.ModelID,
		}
	}
	return Status{
		Enabled:   true,
		Available: true,
		Engine:    EngineAcousticGo,
		Model:     s.cfg.ModelID,
		Error:     s.lastErr,
	}
}

// Embed extracts a normalized speaker embedding from audio bytes (WAV, WebM, M4A, MP3, etc.).
func (s *Service) Embed(ctx context.Context, audioBytes []byte, filename string) (EmbedResult, error) {
	if len(audioBytes) == 0 {
		return EmbedResult{}, errors.New("audio payload is empty")
	}
	start := time.Now()

	if s != nil && s.cfg.Enabled {
		if vec, dur, err := s.embedViaMLXWorker(ctx, audioBytes, filename); err == nil && len(vec) > 0 {
			return EmbedResult{
				Embedding:   vec,
				DurationSec: dur,
				Engine:      EngineCAMPPlusMLX,
				LatencyMs:   time.Since(start).Milliseconds(),
			}, nil
		} else if err != nil {
			slog.Debug("mlx speaker worker embed failed; falling back to pure-Go acoustic embedding", "error", err)
		}
	}

	// Pure-Go fallback (supports WAV directly; converts WebM/M4A via ffmpeg when available).
	wavBytes := audioBytes
	if len(wavBytes) < 12 || string(wavBytes[0:4]) != "RIFF" {
		if converted, err := convertToWAV16k(ctx, audioBytes, filename); err == nil {
			wavBytes = converted
		}
	}
	vec, dur, err := ExtractAcousticEmbedding(wavBytes)
	if err != nil {
		return EmbedResult{}, err
	}
	return EmbedResult{
		Embedding:   vec,
		DurationSec: dur,
		Engine:      EngineAcousticGo,
		LatencyMs:   time.Since(start).Milliseconds(),
	}, nil
}

// Identify compares an utterance's audio against enrolled household candidates and returns the best match.
func (s *Service) Identify(ctx context.Context, audioBytes []byte, filename string, candidates []Candidate) (MatchResult, error) {
	if len(candidates) == 0 {
		return MatchResult{Matched: false}, nil
	}

	embRes, err := s.Embed(ctx, audioBytes, filename)
	if err != nil {
		return MatchResult{Matched: false}, err
	}

	return MatchEmbedding(embRes.Embedding, embRes.Engine, embRes.LatencyMs, candidates), nil
}

// MatchEmbedding scores a normalized embedding against enrolled candidates with threshold + margin checks.
func MatchEmbedding(vec []float64, engine string, latencyMs int64, candidates []Candidate) MatchResult {
	res := MatchResult{
		Engine:    engine,
		LatencyMs: latencyMs,
		Scores:    make(map[string]float64, len(candidates)),
	}
	if len(vec) == 0 || len(candidates) == 0 {
		return res
	}

	minScore := defaultNeuralMinScore
	minMargin := defaultNeuralMinMargin
	if engine == EngineAcousticGo {
		minScore = defaultAcousticMinScore
		minMargin = defaultAcousticMargin
	}

	var (
		bestCand   Candidate
		bestScore  = -2.0
		secondBest = -2.0
		compared   = 0
	)

	for _, cand := range candidates {
		score, ok := scoreCandidate(vec, cand)
		if !ok {
			continue
		}
		compared++
		res.Scores[cand.Name] = math.Round(score*1000) / 1000
		if score > bestScore {
			secondBest = bestScore
			bestScore = score
			bestCand = cand
		} else if score > secondBest {
			secondBest = score
		}
	}

	if compared == 0 || bestScore < minScore {
		if bestScore > -1 {
			res.Confidence = math.Round(math.Max(0, bestScore)*1000) / 1000
		}
		return res
	}

	margin := 1.0
	if compared > 1 && secondBest > -1.0 {
		margin = bestScore - secondBest
		if margin < minMargin {
			res.Confidence = math.Round(bestScore*1000) / 1000
			res.Margin = math.Round(margin*1000) / 1000
			return res
		}
	}

	res.Matched = true
	res.MemberID = bestCand.MemberID
	res.Name = bestCand.Name
	res.Confidence = math.Round(bestScore*1000) / 1000
	res.Margin = math.Round(margin*1000) / 1000
	return res
}

func scoreCandidate(vec []float64, cand Candidate) (float64, bool) {
	best := -2.0
	hasAny := false

	if len(cand.Centroid) == len(vec) {
		best = CosineSimilarity(vec, cand.Centroid)
		hasAny = true
	}

	// Blend centroid score with best individual sample similarity so varied utterances
	// (e.g. close mic vs desk distance) match reliably.
	bestSample := -2.0
	for _, sampleEmb := range cand.Embeddings {
		if len(sampleEmb) != len(vec) {
			continue
		}
		sim := CosineSimilarity(vec, sampleEmb)
		if sim > bestSample {
			bestSample = sim
		}
	}

	if bestSample > -1.5 {
		if hasAny {
			return 0.65*best + 0.35*bestSample, true
		}
		return bestSample, true
	}
	return best, hasAny
}

// NormalizeVector returns an L2-normalized copy of v.
func NormalizeVector(v []float64) []float64 {
	if len(v) == 0 {
		return nil
	}
	var sumSq float64
	for _, x := range v {
		sumSq += x * x
	}
	norm := math.Sqrt(sumSq)
	out := make([]float64, len(v))
	if norm < 1e-12 {
		return out
	}
	for i, x := range v {
		out[i] = x / norm
	}
	return out
}

// Centroid computes the L2-normalized mean vector of a list of same-dimension embeddings.
func Centroid(embeddings [][]float64) []float64 {
	if len(embeddings) == 0 {
		return nil
	}
	dim := len(embeddings[0])
	if dim == 0 {
		return nil
	}
	sum := make([]float64, dim)
	count := 0
	for _, e := range embeddings {
		if len(e) != dim {
			continue
		}
		for i, x := range e {
			sum[i] += x
		}
		count++
	}
	if count == 0 {
		return nil
	}
	for i := range sum {
		sum[i] /= float64(count)
	}
	return NormalizeVector(sum)
}

// CosineSimilarity computes the cosine similarity in [-1, 1] between two equal-length vectors.
func CosineSimilarity(a, b []float64) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		dot += a[i] * b[i]
		na += a[i] * a[i]
		nb += b[i] * b[i]
	}
	denom := math.Sqrt(na * nb)
	if denom < 1e-12 {
		return 0
	}
	return dot / denom
}

func (s *Service) embedViaMLXWorker(ctx context.Context, audioBytes []byte, filename string) ([]float64, float64, error) {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(filename)))
	if ext == "" || len(ext) > 8 {
		ext = ".wav"
	}
	tmpFile, err := os.CreateTemp("", "jorogumo-spk-*"+ext)
	if err != nil {
		return nil, 0, err
	}
	tmpPath := tmpFile.Name()
	defer func() { _ = os.Remove(tmpPath) }()
	if _, err := tmpFile.Write(audioBytes); err != nil {
		_ = tmpFile.Close()
		return nil, 0, err
	}
	_ = tmpFile.Close()

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.ensureWorkerLockedAlreadyHeld(ctx); err != nil {
		return nil, 0, err
	}

	reqBytes, err := json.Marshal(map[string]string{"path": tmpPath})
	if err != nil {
		return nil, 0, err
	}
	if _, err := s.stdin.Write(append(reqBytes, '\n')); err != nil {
		s.teardownWorkerLocked()
		return nil, 0, fmt.Errorf("speaker worker write failed: %w", err)
	}

	type scanResult struct {
		line string
		ok   bool
		err  error
	}
	ch := make(chan scanResult, 1)
	scanner := s.stdout
	go func() {
		ok := scanner.Scan()
		ch <- scanResult{line: scanner.Text(), ok: ok, err: scanner.Err()}
	}()

	select {
	case <-ctx.Done():
		return nil, 0, ctx.Err()
	case <-time.After(15 * time.Second):
		s.teardownWorkerLocked()
		return nil, 0, errors.New("speaker worker timed out")
	case r := <-ch:
		if !r.ok {
			s.teardownWorkerLocked()
			if r.err != nil {
				return nil, 0, r.err
			}
			return nil, 0, errors.New("speaker worker exited unexpectedly")
		}
		var parsed struct {
			Embedding   []float64 `json:"embedding"`
			DurationSec float64   `json:"duration_sec"`
			Error       string    `json:"error"`
		}
		if err := json.Unmarshal([]byte(r.line), &parsed); err != nil {
			return nil, 0, fmt.Errorf("invalid speaker worker response: %w", err)
		}
		if parsed.Error != "" {
			return nil, parsed.DurationSec, errors.New(parsed.Error)
		}
		if len(parsed.Embedding) == 0 {
			return nil, parsed.DurationSec, errors.New("empty speaker embedding")
		}
		return NormalizeVector(parsed.Embedding), parsed.DurationSec, nil
	}
}

func (s *Service) ensureWorkerLocked(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ensureWorkerLockedAlreadyHeld(ctx)
}

func (s *Service) ensureWorkerLockedAlreadyHeld(ctx context.Context) error {
	if s.stopped {
		return errors.New("speaker service stopped")
	}
	if s.ready && s.cmd != nil && s.stdin != nil && s.stdout != nil {
		return nil
	}

	pythonBin := strings.TrimSpace(s.cfg.PythonPath)
	if _, err := os.Stat(pythonBin); err != nil {
		s.lastErr = "local mlx-audio Python environment not found"
		return errors.New(s.lastErr)
	}

	s.teardownWorkerLocked()

	tmpScript, err := os.CreateTemp("", "jorogumo-speaker-worker-*.py")
	if err != nil {
		s.lastErr = err.Error()
		return err
	}
	if _, err := tmpScript.WriteString(embedWorkerScript); err != nil {
		_ = tmpScript.Close()
		_ = os.Remove(tmpScript.Name())
		s.lastErr = err.Error()
		return err
	}
	_ = tmpScript.Close()
	s.scriptPath = tmpScript.Name()

	cmd := exec.Command(pythonBin, "-u", s.scriptPath, s.cfg.ModelID)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		s.teardownWorkerLocked()
		s.lastErr = err.Error()
		return err
	}
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		s.teardownWorkerLocked()
		s.lastErr = err.Error()
		return err
	}
	cmd.Stderr = io.Discard

	if err := cmd.Start(); err != nil {
		s.teardownWorkerLocked()
		s.lastErr = err.Error()
		return err
	}

	scanner := bufio.NewScanner(stdoutPipe)
	scanner.Buffer(make([]byte, 0, 64*1024), 2*1024*1024)

	s.cmd = cmd
	s.stdin = stdin
	s.stdout = scanner

	readyCh := make(chan string, 1)
	go func() {
		if scanner.Scan() {
			readyCh <- scanner.Text()
		} else {
			readyCh <- ""
		}
	}()

	select {
	case <-ctx.Done():
		s.teardownWorkerLocked()
		return ctx.Err()
	case <-time.After(35 * time.Second):
		s.teardownWorkerLocked()
		s.lastErr = "timed out waiting for CAM++ neural speaker worker"
		return errors.New(s.lastErr)
	case line := <-readyCh:
		if line == "" {
			s.teardownWorkerLocked()
			s.lastErr = "CAM++ neural speaker worker failed to start"
			return errors.New(s.lastErr)
		}
		var initMsg struct {
			Ready bool   `json:"ready"`
			Error string `json:"error"`
		}
		if err := json.Unmarshal([]byte(line), &initMsg); err != nil || !initMsg.Ready {
			s.teardownWorkerLocked()
			if initMsg.Error != "" {
				s.lastErr = initMsg.Error
			} else {
				s.lastErr = "CAM++ neural speaker worker initialization failed"
			}
			return errors.New(s.lastErr)
		}
		s.ready = true
		s.lastErr = ""
		return nil
	}
}

func (s *Service) teardownWorkerLocked() {
	s.ready = false
	if s.stdin != nil {
		_ = s.stdin.Close()
		s.stdin = nil
	}
	if s.cmd != nil {
		if s.cmd.Process != nil {
			_ = s.cmd.Process.Kill()
		}
		_ = s.cmd.Wait()
		s.cmd = nil
	}
	s.stdout = nil
	if s.scriptPath != "" {
		_ = os.Remove(s.scriptPath)
		s.scriptPath = ""
	}
}

func convertToWAV16k(ctx context.Context, audioBytes []byte, filename string) ([]byte, error) {
	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, err
	}
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(filename)))
	if ext == "" || len(ext) > 8 {
		ext = ".webm"
	}
	inFile, err := os.CreateTemp("", "jorogumo-in-*"+ext)
	if err != nil {
		return nil, err
	}
	inPath := inFile.Name()
	defer func() { _ = os.Remove(inPath) }()
	if _, err := inFile.Write(audioBytes); err != nil {
		_ = inFile.Close()
		return nil, err
	}
	_ = inFile.Close()

	outPath := inPath + ".wav"
	defer func() { _ = os.Remove(outPath) }()

	cmd := exec.CommandContext(ctx, ffmpegPath,
		"-y", "-loglevel", "error",
		"-i", inPath,
		"-ac", "1", "-ar", "16000", "-acodec", "pcm_s16le",
		outPath,
	)
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	return os.ReadFile(outPath)
}
