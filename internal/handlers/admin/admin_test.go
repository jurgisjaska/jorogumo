package admin

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jurgisjaska/jorogumo/internal/ai"
	"github.com/jurgisjaska/jorogumo/internal/assistant"
	"github.com/jurgisjaska/jorogumo/internal/hardware"
	"github.com/jurgisjaska/jorogumo/internal/runtime"
	"github.com/jurgisjaska/jorogumo/internal/tools"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
)

func TestAdminDashboardAndDeviceRoutes(t *testing.T) {
	e := echo.New()
	state := runtime.CreateState("local-mock")
	hw := hardware.CreateMockController("mock", hardware.Capabilities{Display: true})
	engine := assistant.CreateEngine(ai.CreateMockProvider("local-mock"), tools.CreateDefaultRegistry(), hw, state)

	CreateAdmin(e, engine, state, hw)

	t.Run("renders admin dashboard HTML", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), "Jorogumo Control Deck")
	})

	t.Run("renders device face UI HTML", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/device", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), "eye-cluster")
	})

	t.Run("updates character config on the fly via JSON", func(t *testing.T) {
		body := bytes.NewBufferString(`{"name":"Jorogumo Mk II","system_prompt":"Be concise and friendly.","temperature":0.6}`)
		req := httptest.NewRequest(http.MethodPost, "/admin/config", body)
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		req.Header.Set(echo.HeaderAccept, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "Jorogumo Mk II", state.Character().Name)
	})
}
