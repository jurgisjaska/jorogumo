package auth

import (
	"fmt"

	"github.com/jmoiron/sqlx"
	"github.com/jurgisjaska/jorogumo/internal"
	"github.com/jurgisjaska/jorogumo/internal/database/user"
	"github.com/labstack/echo/v5"
	"golang.org/x/crypto/bcrypt"
)

type (
	Auth struct {
		echo           *echo.Echo
		database       *sqlx.DB
		configuration  *internal.Config
		userRepository *user.Repository
	}
)

func (h *Auth) initialize() *Auth {
	h.userRepository = user.CreateUser(h.database)

	// h.echo.PUT("/auth/signin", h.signin)
	// h.echo.POST("/auth/signup", h.signup)

	// h.echo.POST("/auth/forgot-password", h.forgot)
	// h.echo.POST("/auth/reset-password", h.reset)

	return h
}

// hashPassword creates a new password hash using bcrypt.
func (h *Auth) hashPassword(password string, salt string) (string, error) {
	p := fmt.Sprintf("%s%s%s", password, salt, h.configuration.Secret)

	if len(p) > 71 {
		p = p[:71]
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(p), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}

	return string(hashedPassword), nil
}

// CreateAuth creates a new instance of the Auth handler and initializes it.
func CreateAuth(e *echo.Echo, d *sqlx.DB, c *internal.Config) *Auth {
	return (&Auth{
		echo:          e,
		database:      d,
		configuration: c,
	}).initialize()
}
