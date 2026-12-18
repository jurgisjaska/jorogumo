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
	"github.com/jurgisjaska/jorogumo/internal/characters"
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
	charService := characters.CreateService(state, nil, nil, hw)
	CreateAssistant(g, engine, state)
	CreateConfig(g, state).SetCharacterService(charService)
	CreateCharacters(g, charService)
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
		body := bytes.NewBufferString(`{"id":"rpi-node-01","name":"Raspberry Pi Companion","type":"raspberry_pi","capabilities":["motion","audio_out"]}`)
		req := httptest.NewRequest(http.MethodPost, "/v1/devices/heartbeat", body)
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		require.Len(t, state.Snapshot().Devices, 1)
	})

	t.Run("chat with assistant", func(t *testing.T) {
		body := bytes.NewBufferString(`{"device_id":"rpi-node-01","message":"What time is it?"}`)
		req := httptest.NewRequest(http.MethodPost, "/v1/assistant/chat", body)
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)

		var resp api.Response
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Equal(t, "success", resp.Status)
	})

	t.Run("set device expression validates supported emotions", func(t *testing.T) {
		okReq := httptest.NewRequest(http.MethodPost, "/v1/devices/expression", bytes.NewBufferString(`{"expression":"surprised","gesture":"tilt"}`))
		okReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		okRec := httptest.NewRecorder()
		e.ServeHTTP(okRec, okReq)

		assert.Equal(t, http.StatusOK, okRec.Code)
		assert.Equal(t, hardware.ExpressionSurprised, state.Character().Expression)
		assert.Equal(t, hardware.ExpressionSurprised, hw.State().Expression)

		badReq := httptest.NewRequest(http.MethodPost, "/v1/devices/expression", bytes.NewBufferString(`{"expression":"not-an-emotion"}`))
		badReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		badRec := httptest.NewRecorder()
		e.ServeHTTP(badRec, badReq)

		assert.Equal(t, http.StatusUnprocessableEntity, badRec.Code)
	})

	t.Run("queues and stops device speech", func(t *testing.T) {
		okReq := httptest.NewRequest(http.MethodPost, "/v1/devices/speak", bytes.NewBufferString(`{"text":"Whoa, look at that!","expression":"surprised","target_device_id":"rpi-node-01"}`))
		okReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		okRec := httptest.NewRecorder()
		e.ServeHTTP(okRec, okReq)

		assert.Equal(t, http.StatusOK, okRec.Code)
		assert.Equal(t, "Whoa, look at that!", hw.State().LastUtterance)
		assert.Equal(t, hardware.ExpressionSurprised, state.Character().Expression)
		utterances := state.Snapshot().Speech.Utterances
		require.NotEmpty(t, utterances)
		assert.Equal(t, "rpi-node-01", utterances[len(utterances)-1].TargetDeviceID)

		autoReq := httptest.NewRequest(http.MethodPost, "/v1/devices/speak", bytes.NewBufferString(`{"text":"I am so proud of the team!","expression":"auto"}`))
		autoReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		autoRec := httptest.NewRecorder()
		e.ServeHTTP(autoRec, autoReq)
		assert.Equal(t, http.StatusOK, autoRec.Code)
		assert.Equal(t, hardware.ExpressionProud, state.Character().Expression)

		stopReq := httptest.NewRequest(http.MethodPost, "/v1/devices/speak/stop", nil)
		stopRec := httptest.NewRecorder()
		e.ServeHTTP(stopRec, stopReq)
		assert.Equal(t, http.StatusOK, stopRec.Code)
		assert.GreaterOrEqual(t, state.Snapshot().Speech.StopSeq, uint64(1))
	})

	t.Run("lists and activates characters via v1 library API", func(t *testing.T) {
		listReq := httptest.NewRequest(http.MethodGet, "/v1/characters", nil)
		listRec := httptest.NewRecorder()
		e.ServeHTTP(listRec, listReq)
		assert.Equal(t, http.StatusOK, listRec.Code)
		assert.Contains(t, listRec.Body.String(), "J.A.R.V.I.S.")

		actReq := httptest.NewRequest(http.MethodPost, "/v1/characters/jarvis/activate", bytes.NewBufferString(`{"greet":false}`))
		actReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		actRec := httptest.NewRecorder()
		e.ServeHTTP(actRec, actReq)
		assert.Equal(t, http.StatusOK, actRec.Code)
		assert.Equal(t, "J.A.R.V.I.S.", state.Character().Name)
	})
}
