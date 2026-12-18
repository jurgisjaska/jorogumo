package main

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/go-playground/validator/v10"
	"github.com/jmoiron/sqlx"
	"github.com/jurgisjaska/jorogumo/internal"
	"github.com/jurgisjaska/jorogumo/internal/ai"
	"github.com/jurgisjaska/jorogumo/internal/api"
	"github.com/jurgisjaska/jorogumo/internal/api/token"
	"github.com/jurgisjaska/jorogumo/internal/assistant"
	"github.com/jurgisjaska/jorogumo/internal/handlers"
	"github.com/jurgisjaska/jorogumo/internal/handlers/admin"
	"github.com/jurgisjaska/jorogumo/internal/handlers/auth"
	"github.com/jurgisjaska/jorogumo/internal/handlers/public"
	v1 "github.com/jurgisjaska/jorogumo/internal/handlers/v1"
	"github.com/jurgisjaska/jorogumo/internal/hardware"
	"github.com/jurgisjaska/jorogumo/internal/runtime"
	"github.com/jurgisjaska/jorogumo/internal/tools"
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

	state := runtime.CreateState(config.AI.Model)
	provider := ai.CreateMockProvider(config.AI.Model)
	toolRegistry := tools.CreateDefaultRegistry()
	hwController := hardware.CreateMockController("brain-virtual", hardware.Capabilities{
		Display:  true,
		AudioIn:  true,
		AudioOut: true,
		Motion:   false,
	})
	engine := assistant.CreateEngine(provider, toolRegistry, hwController, state)

	e := echo.New()
	e.Use(middleware.RequestLogger())
	e.Use(middleware.Recover())
	// @todo tighten CORS origins and headers before exposing beyond local network.
	e.Use(middleware.CORSWithConfig(middleware.CORSConfig{
		AllowOrigins: []string{"*"},
		AllowHeaders: []string{"*"},
	}))
	e.HTTPErrorHandler = api.CustomHTTPErrorHandler
	e.Validator = &api.Validator{Validator: validator.New()}

	// status
	handlers.CreateStatus(e, database)

	// authentication
	auth.CreateAuth(e, database, config)

	// admin dashboard & Android device kiosk UI
	admin.CreateAdmin(e, engine, state, hwController)

	// group of public endpoints that do not require authentication
	pg := e.Group("/public")
	public.CreatePublic(pg, database)

	// v1 JWT-protected API
	g := e.Group("/v1")
	g.Use(echojwt.WithConfig(token.CreateJWTConfig(config.Secret)))

	v1.CreateStatus(g, database)
	v1.CreateAssistant(g, engine, state)
	v1.CreateConfig(g, state)
	v1.CreateDevices(g, state, hwController)

	slog.Info("starting jorogumo server",
		"port", config.Port,
		"admin_url", fmt.Sprintf("http://localhost:%d/admin", config.Port),
		"device_url", fmt.Sprintf("http://localhost:%d/device", config.Port),
	)

	if err := e.Start(fmt.Sprintf(":%d", config.Port)); err != nil {
		e.Logger.Error("server failure", "error", err)
		os.Exit(1)
	}
}
