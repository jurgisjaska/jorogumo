package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/go-playground/validator/v10"
	"github.com/jmoiron/sqlx"
	"github.com/jurgisjaska/jorogumo/internal"
	"github.com/jurgisjaska/jorogumo/internal/ai"
	"github.com/jurgisjaska/jorogumo/internal/api"
	"github.com/jurgisjaska/jorogumo/internal/api/token"
	"github.com/jurgisjaska/jorogumo/internal/assistant"
	"github.com/jurgisjaska/jorogumo/internal/characters"
	"github.com/jurgisjaska/jorogumo/internal/database/character"
	"github.com/jurgisjaska/jorogumo/internal/database/prompt"
	"github.com/jurgisjaska/jorogumo/internal/emotion"
	"github.com/jurgisjaska/jorogumo/internal/handlers"
	"github.com/jurgisjaska/jorogumo/internal/handlers/admin"
	"github.com/jurgisjaska/jorogumo/internal/handlers/auth"
	"github.com/jurgisjaska/jorogumo/internal/handlers/public"
	v1 "github.com/jurgisjaska/jorogumo/internal/handlers/v1"
	"github.com/jurgisjaska/jorogumo/internal/hardware"
	"github.com/jurgisjaska/jorogumo/internal/runtime"
	"github.com/jurgisjaska/jorogumo/internal/tools"
	"github.com/jurgisjaska/jorogumo/internal/tts"
	echojwt "github.com/labstack/echo-jwt/v5"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

func main() {
	config, err := internal.CreateConfig()
	if err != nil {
		slog.Error("configuration failure", "error", err)
		os.Exit(1)
	}

	var database *sqlx.DB
	if config.Database.Connection.Hostname != "" {
		db, dbErr := internal.ConnectDatabase(config.Database)
		if dbErr != nil {
			slog.Warn("database unavailable; running with in-memory runtime state", "error", dbErr)
		} else {
			database = db
			defer func() { _ = database.Close() }()
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	state := runtime.CreateState(config.AI.Model)
	stopStateClose := context.AfterFunc(ctx, state.Close)
	defer stopStateClose()

	emotionDetector := emotion.CreateHugotDetector(emotion.Config{
		Enabled:   config.Emotion.Enabled,
		Model:     config.Emotion.Model,
		OnnxFile:  config.Emotion.OnnxFile,
		ModelDir:  config.Emotion.ModelDir,
		Threshold: config.Emotion.Threshold,
	})
	defer func() { _ = emotionDetector.Close() }()
	emotionDetector.StartAsync(ctx)

	provider := ai.CreateMockProvider(config.AI.Model)
	toolRegistry := tools.CreateDefaultRegistry()
	hwController := hardware.CreateMockController("brain-virtual", hardware.Capabilities{
		Display:  true,
		AudioIn:  true,
		AudioOut: true,
		Motion:   false,
	})

	ttsManager := tts.CreateManager(tts.ManagerConfig{
		Enabled:    config.TTS.Enabled,
		AutoStart:  config.TTS.AutoStart,
		Provider:   config.TTS.Provider,
		BaseURL:    config.TTS.BaseURL,
		PythonPath: config.TTS.PythonPath,
		LogDir:     config.TTS.LogDir,
		VoicesDir:  config.TTS.VoicesDir,
	})
	defer ttsManager.Stop()
	if err := ttsManager.Start(ctx); err != nil {
		slog.Warn("local mlx-audio startup failed; continuing with on-device TTS fallback", "error", err)
	}

	ttsService := tts.CreateService(tts.Config{
		Enabled:       config.TTS.Enabled,
		Provider:      config.TTS.Provider,
		BaseURL:       config.TTS.BaseURL,
		APIKey:        config.TTS.APIKey,
		Model:         config.TTS.Model,
		CloneModel:    config.TTS.CloneModel,
		STTModel:      config.TTS.STTModel,
		KokoroBaseURL: config.TTS.KokoroBaseURL,
		KokoroModel:   config.TTS.KokoroModel,
		DefaultVoice:  config.TTS.DefaultVoice,
		VoicesDir:     config.TTS.VoicesDir,
	}).SetManager(ttsManager)

	var charRepo character.CharacterRepository
	var promptRepo prompt.PromptRepository
	if database != nil {
		charRepo = character.CreateCharacter(database)
		promptRepo = prompt.CreatePrompt(database)
	}
	charService := characters.CreateService(state, charRepo, promptRepo, hwController).
		SetTTSService(ttsService).
		SetEmotionDetector(emotionDetector)
	if err := charService.Bootstrap(); err != nil {
		slog.Warn("character library database bootstrap failed; using in-memory starter roster", "error", err)
	}

	engine := assistant.CreateEngine(provider, toolRegistry, hwController, state)
	engine.SetEmotionDetector(emotionDetector)
	engine.SetTTSService(ttsService)
	engine.SetCharacterActivator(func(ctx context.Context, idOrSlug string) (runtime.CharacterConfig, error) {
		return charService.Activate(ctx, idOrSlug, characters.ActivateOptions{Greet: false})
	})

	e := echo.New()
	e.Use(middleware.RequestLogger())
	e.Use(middleware.Recover())
	// @todo tighten CORS origins and headers before exposing beyond local network.
	e.Use(middleware.CORSWithConfig(middleware.CORSConfig{
		AllowOrigins: []string{"*"},
		AllowMethods: []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions},
		AllowHeaders: []string{"*"},
	}))
	e.HTTPErrorHandler = api.CustomHTTPErrorHandler
	e.Validator = &api.Validator{Validator: validator.New()}

	// status
	handlers.CreateStatus(e, database)

	// authentication
	auth.CreateAuth(e, database, config)

	// admin dashboard & Android device kiosk UI
	admin.CreateAdmin(e, engine, state, hwController).
		SetCharacterService(charService).
		SetTTSService(ttsService)

	// group of public endpoints that do not require authentication
	pg := e.Group("/public")
	public.CreatePublic(pg, database)

	// v1 JWT-protected API
	g := e.Group("/v1")
	g.Use(echojwt.WithConfig(token.CreateJWTConfig(config.Secret)))

	v1.CreateStatus(g, database)
	v1.CreateAssistant(g, engine, state)
	v1.CreateConfig(g, state).SetCharacterService(charService)
	v1.CreateCharacters(g, charService)
	v1.CreateDevices(g, state, hwController).
		SetEmotionDetector(emotionDetector).
		SetTTSService(ttsService)

	slog.Info("starting jorogumo server",
		"port", config.Port,
		"api_url", fmt.Sprintf("http://localhost:%d/status", config.Port),
		"device_url", fmt.Sprintf("http://localhost:%d/device", config.Port),
	)

	sc := echo.StartConfig{
		Address: fmt.Sprintf(":%d", config.Port),
		BeforeServeFunc: func(s *http.Server) error {
			s.RegisterOnShutdown(state.Close)
			return nil
		},
	}
	if err := sc.Start(ctx, e); err != nil && !errors.Is(err, http.ErrServerClosed) {
		e.Logger.Error("server failure", "error", err)
		os.Exit(1)
	}
}
