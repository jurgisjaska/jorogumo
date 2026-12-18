package v1

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-playground/validator/v10"
	"github.com/jurgisjaska/jorogumo/internal/ai"
	"github.com/jurgisjaska/jorogumo/internal/api"
	"github.com/jurgisjaska/jorogumo/internal/assistant"
	"github.com/jurgisjaska/jorogumo/internal/hardware"
	"github.com/jurgisjaska/jorogumo/internal/runtime"
	"github.com/jurgisjaska/jorogumo/internal/tools"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestV1AssistantConfigAndDevices(t *testing.T) {
	e := echo.New()
	e.Validator = &api.Validator{Validator: validator.New()}

	state := runtime.CreateState("local-mock")
	hw := hardware.CreateMockController("test-hw", hardware.Capabilities{Display: true})
	engine := assistant.CreateEngine(ai.CreateMockProvider("local-mock"), tools.CreateDefaultRegistry(), hw, state)

	g := e.Group("/v1")
	CreateAssistant(g, engine, state)
	CreateConfig(g, state)
	CreateDevices(g, state, hw)

	t.Run("update config on the fly", func(t *testing.T) {
		body := bytes.NewBufferString(`{"name":"Rocky","system_prompt":"Speak like Rocky.","temperature":0.5}`)
		req := httptest.NewRequest(http.MethodPut, "/v1/config", body)
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "Rocky", state.Character().Name)
	})

	t.Run("register device heartbeat", func(t *testing.T) {
		body := bytes.NewBufferString(`{"id":"malp-rpi-01","name":"MALP Raspberry Pi","type":"raspberry_pi","capabilities":["motion","audio_out"]}`)
		req := httptest.NewRequest(http.MethodPost, "/v1/devices/heartbeat", body)
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		require.Len(t, state.Snapshot().Devices, 1)
	})

	t.Run("chat with assistant", func(t *testing.T) {
		body := bytes.NewBufferString(`{"device_id":"malp-rpi-01","message":"What time is it?"}`)
		req := httptest.NewRequest(http.MethodPost, "/v1/assistant/chat", body)
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)

		var resp api.Response
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Equal(t, "success", resp.Status)
	})
}
