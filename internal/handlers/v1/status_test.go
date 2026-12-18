package v1

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/jurgisjaska/jorogumo/internal/api"
	"github.com/jurgisjaska/jorogumo/internal/api/token"
	"github.com/jurgisjaska/jorogumo/internal/database/user"
	echojwt "github.com/labstack/echo-jwt/v5"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestV1StatusHandler(t *testing.T) {
	const secret = "test-secret"

	e := echo.New()
	e.HTTPErrorHandler = api.CustomHTTPErrorHandler

	g := e.Group("/v1")
	g.Use(echojwt.WithConfig(token.CreateJWTConfig(secret)))
	CreateStatus(g, nil)

	t.Run("unauthorized without JWT", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/status", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)

		var resp api.Response
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Equal(t, "error", resp.Status)
		assert.NotEmpty(t, resp.Message)
	})

	t.Run("authorized with valid JWT", func(t *testing.T) {
		id := uuid.New()
		signed, err := token.CreateToken(&user.User{Id: &id, Email: "user@example.com"}, secret)
		require.NoError(t, err)

		req := httptest.NewRequest(http.MethodGet, "/v1/status", nil)
		req.Header.Set("Authorization", "Bearer "+signed)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)

		var resp api.Response
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Equal(t, "success", resp.Status)
		assert.Equal(t, "OK", resp.Data)
	})
}
