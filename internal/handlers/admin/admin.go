package admin

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jurgisjaska/jorogumo/internal/ai"
	"github.com/jurgisjaska/jorogumo/internal/api"
	"github.com/jurgisjaska/jorogumo/internal/assistant"
	"github.com/jurgisjaska/jorogumo/internal/characters"
	"github.com/jurgisjaska/jorogumo/internal/commands"
	"github.com/jurgisjaska/jorogumo/internal/conversations"
	"github.com/jurgisjaska/jorogumo/internal/emotion"
	"github.com/jurgisjaska/jorogumo/internal/hardware"
	"github.com/jurgisjaska/jorogumo/internal/household"
	"github.com/jurgisjaska/jorogumo/internal/runtime"
	"github.com/jurgisjaska/jorogumo/internal/tools"
	"github.com/jurgisjaska/jorogumo/internal/tts"
	"github.com/labstack/echo/v5"
)

//go:embed templates/device.html templates/face.html
var templateFS embed.FS

const sseHeartbeatInterval = 20 * time.Second

type (
	Admin struct {
		echo          *echo.Echo
		engine        *assistant.Engine
		state         *runtime.State
		characters    *characters.Service
		conversations *conversations.Service
		hardware      hardware.Controller
		ttsService    *tts.Service
		aiRouter      *ai.Router
		tools         *tools.Registry
		commands      *commands.Registry
		household     *household.Service
		templates     *template.Template
	}

	expressionPayload struct {
		Expression string `json:"expression"`
		Speaking   *bool  `json:"speaking,omitempty"`
	}

	expressionsCatalog struct {
		Emotions []hardware.ExpressionInfo `json:"emotions"`
		States   []hardware.ExpressionInfo `json:"states"`
		All      []hardware.ExpressionInfo `json:"all"`
	}

	speakPayload struct {
		Text           string               `json:"text"`
		Expression     string               `json:"expression,omitempty"`
		TargetDeviceID string               `json:"target_device_id,omitempty"`
		Interrupt      *bool                `json:"interrupt,omitempty"`
		Voice          *runtime.VoiceConfig `json:"voice,omitempty"`
	}

	viewData struct {
		runtime.Snapshot
		Kiosk                 bool
		InitialInteractionKey string
	}
)

func (h *Admin) initialize() *Admin {
	h.templates = template.Must(template.ParseFS(templateFS, "templates/device.html", "templates/face.html"))

	// Admin JSON & SSE API endpoints consumed by the Vue 3 SPA (clients/admin)
	h.echo.GET("/admin/snapshot", h.snapshot)
	h.echo.GET("/admin/expressions", h.expressions)
	h.echo.GET("/admin/events", h.events)
	h.echo.POST("/admin/config", h.updateConfig)
	h.echo.GET("/admin/characters", h.listCharacters)
	h.echo.GET("/admin/characters/:id", h.showCharacter)
	h.echo.POST("/admin/characters", h.createCharacter)
	h.echo.PUT("/admin/characters/:id", h.updateCharacter)
	h.echo.DELETE("/admin/characters/:id", h.deleteCharacter)
	h.echo.POST("/admin/characters/:id/activate", h.activateCharacter)
	h.echo.POST("/admin/characters/:id/duplicate", h.duplicateCharacter)
	h.echo.POST("/admin/characters/:id/preview", h.previewCharacter)
	h.echo.GET("/admin/ai/status", h.aiStatus)
	h.echo.GET("/admin/tts/status", h.ttsStatus)
	h.echo.GET("/admin/tts/audio/:id", h.ttsAudio)
	h.echo.POST("/admin/tts/preview", h.ttsPreview)
	h.echo.GET("/admin/tts/samples", h.ttsListSamples)
	h.echo.POST("/admin/tts/samples", h.ttsUploadSample)
	h.echo.GET("/admin/tts/samples/:name", h.ttsServeSample)
	h.echo.DELETE("/admin/tts/samples/:name", h.ttsDeleteSample)
	h.echo.POST("/admin/stt/transcribe", h.sttTranscribe)
	h.echo.POST("/admin/chat", h.chat)
	h.echo.POST("/admin/conversation/end", h.endConversation)
	h.echo.GET("/admin/conversations", h.listConversations)
	h.echo.GET("/admin/conversations/:id", h.showConversation)
	h.echo.DELETE("/admin/conversations/:id", h.deleteConversation)
	h.echo.GET("/admin/tools", h.listTools)
	h.echo.GET("/admin/tools/:id", h.showTool)
	h.echo.POST("/admin/tools", h.createTool)
	h.echo.PUT("/admin/tools/:id", h.updateTool)
	h.echo.POST("/admin/tools/:id/toggle", h.toggleTool)
	h.echo.DELETE("/admin/tools/:id", h.deleteTool)
	h.echo.POST("/admin/tools/:id/test", h.testTool)
	h.echo.GET("/admin/commands", h.listCommands)
	h.echo.GET("/admin/commands/:id", h.showCommand)
	h.echo.POST("/admin/commands", h.createCommand)
	h.echo.PUT("/admin/commands/:id", h.updateCommand)
	h.echo.POST("/admin/commands/:id/toggle", h.toggleCommand)
	h.echo.DELETE("/admin/commands/:id", h.deleteCommand)
	h.echo.POST("/admin/commands/test-match", h.testCommandMatch)
	h.echo.GET("/admin/household", h.getHousehold)
	h.echo.POST("/admin/household", h.createHouseholdMember)
	h.echo.PUT("/admin/household/:id", h.updateHouseholdMember)
	h.echo.DELETE("/admin/household/:id", h.deleteHouseholdMember)
	h.echo.POST("/admin/household/:id/samples", h.uploadHouseholdSample)
	h.echo.GET("/admin/household/:id/samples/:sampleId", h.serveHouseholdSample)
	h.echo.DELETE("/admin/household/:id/samples/:sampleId", h.deleteHouseholdSample)
	h.echo.POST("/admin/household/:id/test-pronunciation", h.testHouseholdPronunciation)
	h.echo.POST("/admin/household/identify", h.identifyHouseholdSpeaker)
	h.echo.POST("/admin/speak", h.speak)
	h.echo.POST("/admin/speak/stop", h.stopSpeech)
	h.echo.POST("/admin/expression", h.expression)
	h.echo.POST("/admin/heartbeat", h.heartbeat)

	// Device face display UI (used by the Android kiosk WebView and browser device view)
	h.echo.GET("/device", h.deviceView)

	return h
}

func interactionLogKey(entry runtime.InteractionLog) string {
	ts := ""
	if !entry.Timestamp.IsZero() {
		ts = entry.Timestamp.Format(time.RFC3339Nano)
	}
	return ts + "|" + entry.UserInput + "|" + entry.Response
}

func (h *Admin) deviceView(c *echo.Context) error {
	kiosk := strings.TrimSpace(c.QueryParam("kiosk"))
	snap := h.state.Snapshot()
	initialInteractionKey := ""
	if len(snap.Interactions) > 0 {
		initialInteractionKey = interactionLogKey(snap.Interactions[len(snap.Interactions)-1])
	}
	data := viewData{
		Snapshot:              snap,
		Kiosk:                 kiosk == "1" || strings.EqualFold(kiosk, "true"),
		InitialInteractionKey: initialInteractionKey,
	}
	return h.render(c, "device.html", data)
}

func (h *Admin) snapshot(c *echo.Context) error {
	deviceID := strings.TrimSpace(c.QueryParam("device_id"))
	return c.JSON(http.StatusOK, api.Success(h.state.SnapshotForDevice(deviceID), api.CreateRequest(c)))
}

func (h *Admin) expressions(c *echo.Context) error {
	catalog := expressionsCatalog{
		Emotions: hardware.ExpressionsByCategory(hardware.ExpressionCategoryEmotion),
		States:   hardware.ExpressionsByCategory(hardware.ExpressionCategoryState),
		All:      hardware.SupportedExpressions(),
	}
	return c.JSON(http.StatusOK, api.Success(catalog, api.CreateRequest(c)))
}

func (h *Admin) events(c *echo.Context) error {
	deviceID := strings.TrimSpace(c.QueryParam("device_id"))
	res := c.Response()
	res.Header().Set(echo.HeaderContentType, "text/event-stream")
	res.Header().Set(echo.HeaderCacheControl, "no-cache")
	res.Header().Set("Connection", "keep-alive")
	res.Header().Set("X-Accel-Buffering", "no")
	res.WriteHeader(http.StatusOK)

	rc := http.NewResponseController(res)
	writeSnapshot := func() error {
		payload, err := json.Marshal(h.state.SnapshotForDevice(deviceID))
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintf(res, "event: snapshot\ndata: %s\n\n", payload); err != nil {
			return err
		}
		return rc.Flush()
	}

	notifyCh, unsubscribe := h.state.Subscribe()
	defer unsubscribe()

	if err := writeSnapshot(); err != nil {
		return nil
	}

	ticker := time.NewTicker(sseHeartbeatInterval)
	defer ticker.Stop()

	ctx := c.Request().Context()
	done := h.state.Done()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-done:
			return nil
		case <-notifyCh:
			if err := writeSnapshot(); err != nil {
				return nil
			}
		case <-ticker.C:
			if _, err := fmt.Fprint(res, ": keepalive\n\n"); err != nil {
				return nil
			}
			if err := rc.Flush(); err != nil {
				return nil
			}
		}
	}
}

func (h *Admin) updateConfig(c *echo.Context) error {
	var cfg runtime.CharacterConfig
	if err := c.Bind(&cfg); err != nil {
		return c.JSON(http.StatusBadRequest, api.Error("invalid config payload"))
	}

	updated := h.characters.UpdateActive(cfg)
	return c.JSON(http.StatusOK, api.Success(updated, api.CreateRequest(c)))
}

func (h *Admin) speak(c *echo.Context) error {
	var payload speakPayload
	if err := c.Bind(&payload); err != nil {
		return c.JSON(http.StatusBadRequest, api.Error("invalid speak payload"))
	}

	text := strings.TrimSpace(payload.Text)
	if text == "" {
		return c.JSON(http.StatusBadRequest, api.Error("text is required"))
	}

	exprInput := strings.TrimSpace(payload.Expression)
	restingExpr := h.state.Character().Expression
	var segments []runtime.SpeechSegment
	if strings.EqualFold(exprInput, "auto") {
		var finalResult emotion.Result
		segments, finalResult = h.engine.DetectSpeechSegments(c.Request().Context(), text)
		restingExpr = hardware.NormalizeExpression(finalResult.Expression)
		liveExpr := restingExpr
		if len(segments) > 0 && segments[0].Expression != "" {
			liveExpr = segments[0].Expression
		}
		h.state.SetExpression(liveExpr)
		if h.hardware != nil {
			_ = h.hardware.SetExpression(c.Request().Context(), liveExpr)
		}
	} else if exprInput != "" {
		if !hardware.IsSupportedExpression(exprInput) {
			return c.JSON(http.StatusBadRequest, api.Error("unsupported expression"))
		}
		restingExpr = hardware.NormalizeExpression(exprInput)
		h.state.SetExpression(restingExpr)
		if h.hardware != nil {
			_ = h.hardware.SetExpression(c.Request().Context(), restingExpr)
		}
	} else if restingExpr == hardware.ExpressionSpeaking || restingExpr == hardware.ExpressionThinking {
		restingExpr = hardware.ExpressionIdle
	}

	interrupt := true
	if payload.Interrupt != nil {
		interrupt = *payload.Interrupt
	}

	if h.hardware != nil {
		_ = h.hardware.Speak(c.Request().Context(), text)
	}

	activeChar := h.state.Character()
	utterance := runtime.SpeechUtterance{
		Text:           text,
		Expression:     restingExpr,
		Segments:       segments,
		Voice:          payload.Voice,
		Source:         "admin",
		DeviceID:       "admin-dashboard",
		TargetDeviceID: payload.TargetDeviceID,
		Interrupt:      interrupt,
	}
	tts.AttachUtteranceAudio(c.Request().Context(), h.ttsService, &utterance, activeChar.Voice, activeChar.Emotion, "/admin/tts/audio")
	saved := h.state.EnqueueSpeech(utterance)

	return c.JSON(http.StatusOK, api.Success(saved, api.CreateRequest(c)))
}

func (h *Admin) stopSpeech(c *echo.Context) error {
	stopSeq := h.state.StopSpeech()
	return c.JSON(http.StatusOK, api.Success(map[string]uint64{"stop_seq": stopSeq}, api.CreateRequest(c)))
}

func (h *Admin) chat(c *echo.Context) error {
	var req assistant.ChatRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, api.Error("invalid chat payload"))
	}

	if strings.TrimSpace(req.Message) == "" {
		return c.JSON(http.StatusBadRequest, api.Error("message is required"))
	}
	if strings.TrimSpace(req.DeviceID) == "" {
		req.DeviceID = "admin-dashboard"
	}

	resp, err := h.engine.Chat(c.Request().Context(), req)
	if err != nil {
		slog.Error("assistant chat failed", "device_id", req.DeviceID, "error", err)
		return c.JSON(http.StatusInternalServerError, api.Error(err.Error()))
	}

	return c.JSON(http.StatusOK, api.Success(resp, api.CreateRequest(c)))
}

func (h *Admin) endConversation(c *echo.Context) error {
	var payload struct {
		DeviceID string `json:"device_id,omitempty"`
		Message  string `json:"message,omitempty"`
	}
	_ = c.Bind(&payload)
	if strings.TrimSpace(payload.DeviceID) == "" {
		payload.DeviceID = "admin-dashboard"
	}
	if h.engine != nil {
		h.engine.EndConversation(c.Request().Context(), payload.DeviceID, payload.Message)
	} else {
		h.state.StopSpeech()
		h.state.SetExpression(hardware.ExpressionIdle)
	}
	return c.JSON(http.StatusOK, api.Success(map[string]bool{"ended": true}, api.CreateRequest(c)))
}

func (h *Admin) expression(c *echo.Context) error {
	var payload expressionPayload
	if err := c.Bind(&payload); err != nil {
		return c.JSON(http.StatusBadRequest, api.Error("expression is required"))
	}
	exprInput := strings.TrimSpace(payload.Expression)
	if exprInput == "" && payload.Speaking == nil {
		return c.JSON(http.StatusBadRequest, api.Error("expression is required"))
	}
	if exprInput != "" && !hardware.IsSupportedExpression(exprInput) {
		return c.JSON(http.StatusBadRequest, api.Error("unsupported expression"))
	}

	if payload.Speaking != nil {
		expr := ""
		if exprInput != "" {
			expr = hardware.NormalizeExpression(exprInput)
		}
		h.state.SetExpressionState(expr, *payload.Speaking)
		if expr != "" && h.hardware != nil {
			_ = h.hardware.SetExpression(c.Request().Context(), expr)
		}
		return c.JSON(http.StatusOK, api.Success(h.state.Character(), api.CreateRequest(c)))
	}

	expr := hardware.NormalizeExpression(exprInput)
	h.state.SetExpression(expr)
	if h.hardware != nil {
		_ = h.hardware.SetExpression(c.Request().Context(), expr)
	}

	return c.JSON(http.StatusOK, api.Success(h.state.Character(), api.CreateRequest(c)))
}

func (h *Admin) heartbeat(c *echo.Context) error {
	var hb runtime.DeviceHeartbeat
	if err := c.Bind(&hb); err != nil || strings.TrimSpace(hb.ID) == "" {
		return c.JSON(http.StatusBadRequest, api.Error("device id is required"))
	}

	saved := h.state.UpsertDevice(hb)
	return c.JSON(http.StatusOK, api.Success(saved, api.CreateRequest(c)))
}

func (h *Admin) render(c *echo.Context, name string, data any) error {
	var buf bytes.Buffer
	if err := h.templates.ExecuteTemplate(&buf, name, data); err != nil {
		return err
	}
	return c.HTMLBlob(http.StatusOK, buf.Bytes())
}

// SetCharacterService configures a custom (e.g. MariaDB-backed) character library service.
func (h *Admin) SetCharacterService(service *characters.Service) *Admin {
	if service != nil {
		h.characters = service
	}
	return h
}

// SetTTSService configures a Brain neural TTS service for speech synthesis and audio streaming.
func (h *Admin) SetTTSService(service *tts.Service) *Admin {
	h.ttsService = service
	return h
}

// SetAIRouter attaches the Brain's AI provider router so the Admin UI can inspect provider health and models.
func (h *Admin) SetAIRouter(router *ai.Router) *Admin {
	h.aiRouter = router
	return h
}

// SetConversationService attaches a MariaDB-backed conversation history service for admin browsing.
func (h *Admin) SetConversationService(service *conversations.Service) *Admin {
	h.conversations = service
	return h
}

// SetToolRegistry attaches the live assistant tool Registry for admin management and test execution.
func (h *Admin) SetToolRegistry(registry *tools.Registry) *Admin {
	h.tools = registry
	return h
}

// SetCommandRegistry attaches the live instant voice command Registry for admin management.
func (h *Admin) SetCommandRegistry(registry *commands.Registry) *Admin {
	h.commands = registry
	return h
}

// SetHouseholdService attaches the household profile and speaker-identification Service.
func (h *Admin) SetHouseholdService(service *household.Service) *Admin {
	h.household = service
	return h
}

// CreateAdmin registers the admin JSON/SSE API endpoints and the Android/browser device face UI route.
func CreateAdmin(e *echo.Echo, engine *assistant.Engine, state *runtime.State, controller hardware.Controller) *Admin {
	return (&Admin{
		echo:       e,
		engine:     engine,
		state:      state,
		characters: characters.CreateService(state, nil, nil, controller),
		hardware:   controller,
	}).initialize()
}
