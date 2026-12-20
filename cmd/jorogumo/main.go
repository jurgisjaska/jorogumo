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
	"github.com/jurgisjaska/jorogumo/internal/commands"
	"github.com/jurgisjaska/jorogumo/internal/conversations"
	"github.com/jurgisjaska/jorogumo/internal/database/character"
	dbcmd "github.com/jurgisjaska/jorogumo/internal/database/command"
	"github.com/jurgisjaska/jorogumo/internal/database/conversation"
	dbhousehold "github.com/jurgisjaska/jorogumo/internal/database/household"
	"github.com/jurgisjaska/jorogumo/internal/database/message"
	"github.com/jurgisjaska/jorogumo/internal/database/prompt"
	"github.com/jurgisjaska/jorogumo/internal/database/speech"
	dbtool "github.com/jurgisjaska/jorogumo/internal/database/tool"
	"github.com/jurgisjaska/jorogumo/internal/emotion"
	"github.com/jurgisjaska/jorogumo/internal/handlers"
	"github.com/jurgisjaska/jorogumo/internal/handlers/admin"
	"github.com/jurgisjaska/jorogumo/internal/handlers/auth"
	"github.com/jurgisjaska/jorogumo/internal/handlers/public"
	v1 "github.com/jurgisjaska/jorogumo/internal/handlers/v1"
	"github.com/jurgisjaska/jorogumo/internal/hardware"
	"github.com/jurgisjaska/jorogumo/internal/household"
	"github.com/jurgisjaska/jorogumo/internal/runtime"
	"github.com/jurgisjaska/jorogumo/internal/speaker"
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

	aiRouter := ai.CreateRouter(ai.Config{
		Provider: config.AI.Provider,
		APIKey:   config.AI.APIKey,
		Model:    config.AI.Model,
		BaseURL:  config.AI.BaseURL,
	})
	if aiRouter.DefaultProvider() == ai.ProviderGemini && !aiRouter.Gemini().Configured() {
		slog.Warn("AI_PROVIDER is set to gemini, but AI_API_KEY / GEMINI_API_KEY is empty; chats will fail until a key is added to .env")
	}
	toolRegistry := tools.CreateDefaultRegistry()
	toolRegistry.Register(tools.CreateCharacterInfoTool(state))
	commandRegistry := commands.CreateDefaultRegistry()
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

	speakerService := speaker.CreateService(speaker.Config{
		Enabled:    config.TTS.Enabled,
		PythonPath: config.TTS.PythonPath,
		ModelID:    config.TTS.CloneModel,
	})
	defer speakerService.Stop()
	speakerService.StartAsync(ctx)

	var charRepo character.CharacterRepository
	var promptRepo prompt.PromptRepository
	var convRepo conversation.ConversationRepository
	var msgRepo message.MessageRepository
	var speechRepo speech.SpeechRepository
	var toolRepo dbtool.ToolRepository
	var commandRepo dbcmd.CommandRepository
	var householdRepo dbhousehold.HouseholdRepository
	if database != nil {
		charRepo = character.CreateCharacter(database)
		promptRepo = prompt.CreatePrompt(database)
		convRepo = conversation.CreateConversation(database)
		msgRepo = message.CreateMessage(database)
		speechRepo = speech.CreateSpeech(database)
		toolRepo = dbtool.CreateTool(database)
		commandRepo = dbcmd.CreateCommand(database)
		householdRepo = dbhousehold.CreateHousehold(database)
	}
	householdService := household.CreateService(state, speakerService, "", "").
		SetRepository(householdRepo)
	if err := householdService.Bootstrap(); err != nil {
		slog.Warn("household profile database bootstrap failed; using fallback family roster", "error", err)
	}
	if toolRepo != nil {
		toolRegistry.SetRepository(toolRepo)
		if err := toolRegistry.Bootstrap(); err != nil {
			slog.Warn("tool registry database bootstrap failed; using in-memory built-in tools", "error", err)
		}
	}
	if commandRepo != nil {
		commandRegistry.SetRepository(commandRepo)
		if err := commandRegistry.Bootstrap(); err != nil {
			slog.Warn("command registry database bootstrap failed; using in-memory built-in commands", "error", err)
		}
	}
	charService := characters.CreateService(state, charRepo, promptRepo, hwController).
		SetTTSService(ttsService).
		SetEmotionDetector(emotionDetector)
	if err := charService.Bootstrap(); err != nil {
		slog.Warn("character library database bootstrap failed; using in-memory starter roster", "error", err)
	}
	go tts.WarmupCharacter(ctx, ttsService, state.Character().Voice)

	convService := conversations.CreateService(convRepo, msgRepo).
		SetSpeechRepository(speechRepo)

	engine := assistant.CreateEngine(aiRouter, toolRegistry, hwController, state)
	engine.SetCommandRegistry(commandRegistry)
	engine.SetEmotionDetector(emotionDetector)
	engine.SetTTSService(ttsService)
	engine.SetConversationService(convService)
	engine.SetCharacterActivator(func(ctx context.Context, idOrSlug string) (runtime.CharacterConfig, error) {
		return charService.Activate(ctx, idOrSlug, characters.ActivateOptions{Greet: false})
	})
	if err := engine.BootstrapHistory(); err != nil {
		slog.Warn("conversation history database bootstrap failed; starting with empty history", "error", err)
	}
	if speechRepo != nil {
		state.SetSpeechPersistence(func(characterID string, utterance runtime.SpeechUtterance) {
			if err := convService.RecordSpeech(characterID, utterance); err != nil {
				slog.Warn("failed persisting speech utterance to database", "error", err)
			}
		})
	}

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
		SetTTSService(ttsService).
		SetAIRouter(aiRouter).
		SetConversationService(convService).
		SetToolRegistry(toolRegistry).
		SetCommandRegistry(commandRegistry).
		SetHouseholdService(householdService)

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
		"ai_provider", aiRouter.DefaultProvider(),
		"ai_model", aiRouter.DefaultModel(),
		"gemini_configured", aiRouter.Gemini().Configured(),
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
