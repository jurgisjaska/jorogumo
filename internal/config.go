package internal

import (
	"errors"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

const (
	defaultPort       = 8101
	defaultAIProvider = "mock"
	defaultAIModel    = "local-mock"
)

type (
	// Config represents the configuration for the application.
	// It contains environment variables, database, mail, and AI provider configuration.
	Config struct {
		ServiceName string
		Secret      string
		Port        int
		Database    *Database
		Mail        *Mail
		AI          *AI
	}

	// Database represents the database configuration.
	// It holds the database name and connection configuration.
	Database struct {
		Name       string
		Connection *Connection
	}

	// Mail represents the SMTP mail client configuration.
	// It holds the connection information and the sender email address.
	Mail struct {
		Sender     string
		Connection *Connection
	}

	// AI represents the AI provider configuration used by the character engine.
	AI struct {
		Provider string
		APIKey   string
		Model    string
		BaseURL  string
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
	mailPort, _ := strconv.Atoi(os.Getenv("MAIL_PORT"))

	serviceName := os.Getenv("SERVICE_NAME")
	if serviceName == "" {
		serviceName = "jorogumo"
	}

	aiProvider := os.Getenv("AI_PROVIDER")
	if aiProvider == "" {
		aiProvider = defaultAIProvider
	}

	aiModel := os.Getenv("AI_MODEL")
	if aiModel == "" {
		aiModel = defaultAIModel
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
		Mail: &Mail{
			Sender: os.Getenv("MAIL_SENDER"),
			Connection: &Connection{
				Hostname: os.Getenv("MAIL_HOSTNAME"),
				Port:     mailPort,
				Username: os.Getenv("MAIL_USERNAME"),
				Password: os.Getenv("MAIL_PASSWORD"),
			},
		},
		AI: &AI{
			Provider: aiProvider,
			APIKey:   os.Getenv("AI_API_KEY"),
			Model:    aiModel,
			BaseURL:  os.Getenv("AI_BASE_URL"),
		},
	}, nil
}
