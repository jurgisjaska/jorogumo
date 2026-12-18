package emotion

import "context"

const (
	// DefaultModel is a compact DistilBERT GoEmotions ONNX model compatible with Hugot's pure-Go backend.
	DefaultModel = "Cohee/distilbert-base-uncased-go-emotions-onnx"
	// DefaultOnnxFile selects the standard float32 ONNX graph inside DefaultModel.
	DefaultOnnxFile = "onnx/model.onnx"
	// DefaultModelDir is the local cache directory for downloaded ONNX models.
	DefaultModelDir = "var/models"

	defaultSoftmaxThreshold = float32(0.18)
	defaultSigmoidThreshold = float32(0.30)

	SourceONNX      = "onnx"
	SourceHeuristic = "heuristic"
)

type (
	// Config controls local ONNX emotion detection in the Jorogumo Brain.
	Config struct {
		Enabled   bool
		Model     string
		OnnxFile  string
		ModelDir  string
		Threshold float32
	}

	// Result captures a detected facial expression, its raw classifier label, confidence, and source.
	Result struct {
		Expression string  `json:"expression"`
		Label      string  `json:"label,omitempty"`
		Score      float32 `json:"score,omitempty"`
		Source     string  `json:"source"`
	}

	// Detector classifies an utterance or assistant reply into a supported Jorogumo expression.
	Detector interface {
		Detect(ctx context.Context, text string) Result
		Ready() bool
		Close() error
	}
)

// DefaultConfig returns sensible local GoEmotions defaults.
func DefaultConfig() Config {
	return Config{
		Enabled:  true,
		Model:    DefaultModel,
		OnnxFile: DefaultOnnxFile,
		ModelDir: DefaultModelDir,
	}
}
