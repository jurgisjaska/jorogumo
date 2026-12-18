package token

import (
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jurgisjaska/jorogumo/internal/database/user"
	echojwt "github.com/labstack/echo-jwt/v5"
	"github.com/labstack/echo/v5"
)

// expire is a constant representing the number of hours for token expiration.
const expire = 72

// Claims represents the claims contained in a JWT token.
type Claims struct {
	Id    *uuid.UUID `json:"id"`
	Email *string    `json:"email"`
	Name  string     `json:"name"`
	jwt.RegisteredClaims
}

// CreateToken creates a JWT token string for a given user.
func CreateToken(u *user.User, key string) (string, error) {
	expire := jwt.NewNumericDate(time.Now().Add(time.Hour * expire))

	var firstName, lastName string
	if u.FirstName != nil {
		firstName = *u.FirstName
	}
	if u.LastName != nil {
		lastName = *u.LastName
	}

	claim := &Claims{
		Id:        u.Id,
		Email:     &u.Email,
		Name:      strings.TrimSpace(firstName + " " + lastName),
		ExpiresAt: expire,
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claim)
	return token.SignedString([]byte(key))
}

// CreateJWTConfig creates a JWT token configuration for an Echo framework.
// The configuration includes a function to create new claims and the signing key.
func CreateJWTConfig(key string) echojwt.Config {
	return echojwt.Config{
		NewClaimsFunc: func(c *echo.Context) jwt.Claims {
			return new(Claims)
		},
		SigningKey: []byte(key),
	}
}

// FromContext extracts and returns the Claims from a JWT token in the echo.Context.
func FromContext(c *echo.Context) *Claims {
	t, ok := c.Get("user").(*jwt.Token)
	if !ok || t == nil {
		return nil
	}

	claims, _ := t.Claims.(*Claims)
	return claims
}
