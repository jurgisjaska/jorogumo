package token

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/jurgisjaska/jorogumo/internal/database/user"
	echojwt "github.com/labstack/echo-jwt/v5"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateTokenAndMiddleware(t *testing.T) {
	const secret = "test-secret-key"

	userID := uuid.New()
	firstName := "Jane"
	lastName := "Doe"
	u := &user.User{
		Id:        &userID,
		Email:     "jane@example.com",
		FirstName: &firstName,
		LastName:  &lastName,
	}

	signed, err := CreateToken(u, secret)
	require.NoError(t, err)
	require.NotEmpty(t, signed)

	e := echo.New()
	g := e.Group("/v1")
	g.Use(echojwt.WithConfig(CreateJWTConfig(secret)))

	var gotClaims *Claims
	g.GET("/me", func(c *echo.Context) error {
		gotClaims = FromContext(c)
		return c.NoContent(http.StatusOK)
	})

	t.Run("missing token returns 401", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("valid token authenticates and populates claims", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
		req.Header.Set("Authorization", "Bearer "+signed)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		require.NotNil(t, gotClaims)
		require.NotNil(t, gotClaims.Id)
		assert.Equal(t, userID, *gotClaims.Id)
		require.NotNil(t, gotClaims.Email)
		assert.Equal(t, "jane@example.com", *gotClaims.Email)
		assert.Equal(t, "Jane Doe", gotClaims.Name)
	})
}

func TestCreateTokenWithNilNames(t *testing.T) {
	userID := uuid.New()
	u := &user.User{
		Id:    &userID,
		Email: "noname@example.com",
	}

	signed, err := CreateToken(u, "secret")
	require.NoError(t, err)
	assert.NotEmpty(t, signed)
}

func TestFromContextMissingUser(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	assert.Nil(t, FromContext(c))
}
