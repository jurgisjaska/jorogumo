package internal

import (
	"errors"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
	"github.com/jurgisjaska/jorogumo/internal/ai"
	"github.com/jurgisjaska/jorogumo/internal/emotion"
)

const (
	defaultPort            = 8201
	defaultAIProvider      = "mock"
	defaultAIModel         = "local-mock"
	defaultTTSProvider     = "mlx-audio"
	defaultTTSBaseURL      = "http://127.0.0.1:8890/v1"
	defaultTTSModel        = "mlx-community/Kokoro-82M-bf16"
	defaultTTSCloneModel   = "mlx-community/chatterbox-turbo-fp16"
	defaultSTTModel        = "mlx-community/whisper-large-v3-turbo-asr-4bit"
	defaultKokoroBaseURL   = "http://localhost:8880/v1"
	defaultKokoroModel     = "kokoro"
	defaultTTSDefaultVoice = "am_puck"
	defaultTTSVoicesDir    = "var/voices"
	defaultTTSPython       = "var/tts-venv/bin/python"
	defaultTTSLogDir       = "var/logs"
)

type (
	// Config represents the configuration for the application.
	// It contains environment variables, database, AI, emotion, and TTS configuration.
	Config struct {
		ServiceName string
		Secret      string
		Port        int
		Database    *Database
		AI          *AI
		Emotion     *Emotion
		TTS         *TTS
	}

	// Database represents the database configuration.
	// It holds the database name and connection configuration.
	Database struct {
		Name       string
		Connection *Connection
	}

	// AI represents the AI provider configuration used by the character engine.
	AI struct {
		Provider string
		APIKey   string
		Model    string
		BaseURL  string
	}

	// Emotion represents local ONNX emotion detection configuration for the Brain.
	Emotion struct {
		Enabled   bool
		Model     string
		OnnxFile  string
		ModelDir  string
		Threshold float32
	}

	// TTS represents neural text-to-speech service configuration (local mlx-audio and optional Kokoro-FastAPI Docker).
	TTS struct {
		Enabled       bool
		Provider      string
		BaseURL       string
		APIKey        string
		Model         string
		CloneModel    string
		STTModel      string
		KokoroBaseURL string
		KokoroModel   string
		DefaultVoice  string
		VoicesDir     string
		AutoStart     bool
		PythonPath    string
		LogDir        string
	}

	// Connection represents the connection configuration for local or 3rd party service.
	Connection struct {
		Hostname string
		Port     int
		Username string
		Password string
	}
)

// CreateConfig loads the configuration from the environment and creates an instance of Config.
// If a local .env file is missing, it falls back to existing process environment variables.
func CreateConfig() (*Config, error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	port, _ := strconv.Atoi(os.Getenv("SERVICE_PORT"))
	if port == 0 {
		port = defaultPort
	}

	databasePort, _ := strconv.Atoi(os.Getenv("DATABASE_PORT"))

	serviceName := os.Getenv("SERVICE_NAME")
	if serviceName == "" {
		serviceName = "jorogumo"
	}

	aiAPIKey := strings.TrimSpace(os.Getenv("AI_API_KEY"))
	if aiAPIKey == "" {
		aiAPIKey = strings.TrimSpace(os.Getenv("GEMINI_API_KEY"))
	}

	aiProvider := ai.NormalizeProvider(os.Getenv("AI_PROVIDER"))
	if aiProvider == ai.ProviderDefault {
		if aiAPIKey != "" {
			aiProvider = ai.ProviderGemini
		} else {
			aiProvider = defaultAIProvider
		}
	}

	aiModel := strings.TrimSpace(os.Getenv("AI_MODEL"))
	if aiProvider == ai.ProviderGemini {
		if aiModel == "" || strings.EqualFold(aiModel, defaultAIModel) {
			aiModel = ai.DefaultGeminiModel
		}
	} else if aiModel == "" {
		aiModel = defaultAIModel
	}

	emotionDefaults := emotion.DefaultConfig()
	emotionEnabled := emotionDefaults.Enabled
	if raw := strings.TrimSpace(os.Getenv("EMOTION_ENABLED")); raw != "" {
		if parsed, err := strconv.ParseBool(raw); err == nil {
			emotionEnabled = parsed
		}
	}
	emotionModel := strings.TrimSpace(os.Getenv("EMOTION_MODEL"))
	emotionOnnxFile := strings.TrimSpace(os.Getenv("EMOTION_ONNX_FILE"))
	if emotionModel == "" {
		emotionModel = emotionDefaults.Model
		if emotionOnnxFile == "" {
			emotionOnnxFile = emotionDefaults.OnnxFile
		}
	}
	emotionModelDir := strings.TrimSpace(os.Getenv("EMOTION_MODEL_DIR"))
	if emotionModelDir == "" {
		emotionModelDir = emotionDefaults.ModelDir
	}
	var emotionThreshold float32
	if raw := strings.TrimSpace(os.Getenv("EMOTION_THRESHOLD")); raw != "" {
		if parsed, err := strconv.ParseFloat(raw, 32); err == nil && parsed > 0 {
			emotionThreshold = float32(parsed)
		}
	}

	ttsEnabled := true
	if raw := strings.TrimSpace(os.Getenv("TTS_ENABLED")); raw != "" {
		if parsed, err := strconv.ParseBool(raw); err == nil {
			ttsEnabled = parsed
		}
	}
	ttsProvider := strings.TrimSpace(os.Getenv("TTS_PROVIDER"))
	if ttsProvider == "" {
		ttsProvider = defaultTTSProvider
	}
	ttsBaseURL := strings.TrimSpace(os.Getenv("TTS_BASE_URL"))
	if ttsBaseURL == "" {
		ttsBaseURL = defaultTTSBaseURL
	}
	ttsModel := strings.TrimSpace(os.Getenv("TTS_MODEL"))
	if ttsModel == "" {
		if strings.EqualFold(ttsProvider, "kokoro") {
			ttsModel = "kokoro"
		} else {
			ttsModel = defaultTTSModel
		}
	}
	ttsCloneModel := strings.TrimSpace(os.Getenv("TTS_CLONE_MODEL"))
	if ttsCloneModel == "" {
		ttsCloneModel = defaultTTSCloneModel
	}
	sttModel := strings.TrimSpace(os.Getenv("STT_MODEL"))
	if sttModel == "" {
		sttModel = defaultSTTModel
	}
	ttsKokoroBaseURL := strings.TrimSpace(os.Getenv("TTS_KOKORO_BASE_URL"))
	if ttsKokoroBaseURL == "" {
		ttsKokoroBaseURL = defaultKokoroBaseURL
	}
	ttsKokoroModel := strings.TrimSpace(os.Getenv("TTS_KOKORO_MODEL"))
	if ttsKokoroModel == "" {
		ttsKokoroModel = defaultKokoroModel
	}
	ttsDefaultVoice := strings.TrimSpace(os.Getenv("TTS_DEFAULT_VOICE"))
	if ttsDefaultVoice == "" {
		ttsDefaultVoice = defaultTTSDefaultVoice
	}
	ttsVoicesDir := strings.TrimSpace(os.Getenv("TTS_VOICES_DIR"))
	if ttsVoicesDir == "" {
		ttsVoicesDir = defaultTTSVoicesDir
	}
	ttsAutoStart := strings.EqualFold(ttsProvider, defaultTTSProvider) || strings.EqualFold(ttsProvider, "mlx_audio") || strings.EqualFold(ttsProvider, "mlx")
	if raw := strings.TrimSpace(os.Getenv("TTS_AUTO_START")); raw != "" {
		if parsed, err := strconv.ParseBool(raw); err == nil {
			ttsAutoStart = parsed
		}
	}
	ttsPython := strings.TrimSpace(os.Getenv("TTS_PYTHON"))
	if ttsPython == "" {
		ttsPython = defaultTTSPython
	}
	ttsLogDir := strings.TrimSpace(os.Getenv("TTS_LOG_DIR"))
	if ttsLogDir == "" {
		ttsLogDir = defaultTTSLogDir
	}

	return &Config{
		ServiceName: serviceName,
		Secret:      os.Getenv("SERVICE_SECRET"),
		Port:        port,
		Database: &Database{
			Name: os.Getenv("DATABASE_NAME"),
			Connection: &Connection{
				Hostname: os.Getenv("DATABASE_HOSTNAME"),
				Port:     databasePort,
				Username: os.Getenv("DATABASE_USERNAME"),
				Password: os.Getenv("DATABASE_PASSWORD"),
			},
		},
		AI: &AI{
			Provider: aiProvider,
			APIKey:   aiAPIKey,
			Model:    aiModel,
			BaseURL:  strings.TrimSpace(os.Getenv("AI_BASE_URL")),
		},
		Emotion: &Emotion{
			Enabled:   emotionEnabled,
			Model:     emotionModel,
			OnnxFile:  emotionOnnxFile,
			ModelDir:  emotionModelDir,
			Threshold: emotionThreshold,
		},
		TTS: &TTS{
			Enabled:       ttsEnabled,
			Provider:      ttsProvider,
			BaseURL:       ttsBaseURL,
			APIKey:        os.Getenv("TTS_API_KEY"),
			Model:         ttsModel,
			CloneModel:    ttsCloneModel,
			STTModel:      sttModel,
			KokoroBaseURL: ttsKokoroBaseURL,
			KokoroModel:   ttsKokoroModel,
			DefaultVoice:  ttsDefaultVoice,
			VoicesDir:     ttsVoicesDir,
			AutoStart:     ttsAutoStart,
			PythonPath:    ttsPython,
			LogDir:        ttsLogDir,
		},
	}, nil
}
