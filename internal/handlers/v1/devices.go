package v1

import (
	"net/http"
	"strings"

	"github.com/jurgisjaska/jorogumo/internal/api"
	"github.com/jurgisjaska/jorogumo/internal/assistant"
	"github.com/jurgisjaska/jorogumo/internal/emotion"
	"github.com/jurgisjaska/jorogumo/internal/hardware"
	"github.com/jurgisjaska/jorogumo/internal/runtime"
	"github.com/jurgisjaska/jorogumo/internal/tts"
	"github.com/labstack/echo/v5"
)

type (
	deviceHeartbeatRequest struct {
		ID           string   `json:"id" validate:"required"`
		Name         string   `json:"name" validate:"required"`
		Type         string   `json:"type" validate:"required,oneof=android raspberry_pi desktop"`
		Status       string   `json:"status,omitempty"`
		Capabilities []string `json:"capabilities,omitempty"`
	}

	expressionRequest struct {
		Expression string `json:"expression" validate:"required"`
		Gesture    string `json:"gesture,omitempty"`
	}

	speakRequest struct {
		Text           string `json:"text" validate:"required"`
		Expression     string `json:"expression,omitempty"`
		TargetDeviceID string `json:"target_device_id,omitempty"`
		Interrupt      *bool  `json:"interrupt,omitempty"`
	}

	Devices struct {
		echo            *echo.Group
		state           *runtime.State
		hardware        hardware.Controller
		emotionDetector emotion.Detector
		ttsService      *tts.Service
	}
)

func (h *Devices) initialize() *Devices {
	h.echo.GET("/devices", h.index)
	h.echo.POST("/devices/heartbeat", h.create)
	h.echo.POST("/devices/expression", h.update)
	h.echo.POST("/devices/speak", h.speak)
	h.echo.POST("/devices/speak/stop", h.stopSpeech)
	return h
}

func (h *Devices) index(c *echo.Context) error {
	snap := h.state.Snapshot()
	return c.JSON(http.StatusOK, api.Success(snap.Devices, api.CreateRequest(c)))
}

func (h *Devices) create(c *echo.Context) error {
	var payload deviceHeartbeatRequest
	if err := c.Bind(&payload); err != nil {
		return c.JSON(http.StatusBadRequest, api.Error("invalid device payload"))
	}
	if err := c.Validate(&payload); err != nil {
		return c.JSON(http.StatusUnprocessableEntity, api.Errors("validation failed", err.Error()))
	}

	hb := h.state.UpsertDevice(runtime.DeviceHeartbeat{
		ID:           payload.ID,
		Name:         payload.Name,
		Type:         payload.Type,
		Status:       payload.Status,
		Capabilities: payload.Capabilities,
	})

	return c.JSON(http.StatusOK, api.Success(hb, api.CreateRequest(c)))
}

func (h *Devices) update(c *echo.Context) error {
	var payload expressionRequest
	if err := c.Bind(&payload); err != nil {
		return c.JSON(http.StatusBadRequest, api.Error("invalid expression payload"))
	}
	if err := c.Validate(&payload); err != nil {
		return c.JSON(http.StatusUnprocessableEntity, api.Errors("validation failed", err.Error()))
	}
	if !hardware.IsSupportedExpression(payload.Expression) {
		return c.JSON(http.StatusUnprocessableEntity, api.Error("unsupported expression"))
	}

	expr := hardware.NormalizeExpression(payload.Expression)
	h.state.SetExpression(expr)
	if h.hardware != nil {
		_ = h.hardware.SetExpression(c.Request().Context(), expr)
		if payload.Gesture != "" {
			_ = h.hardware.Move(c.Request().Context(), hardware.MotionCommand{Gesture: payload.Gesture})
		}
	}

	return c.JSON(http.StatusOK, api.Success(h.state.Character(), api.CreateRequest(c)))
}

func (h *Devices) speak(c *echo.Context) error {
	var payload speakRequest
	if err := c.Bind(&payload); err != nil {
		return c.JSON(http.StatusBadRequest, api.Error("invalid speak payload"))
	}
	if err := c.Validate(&payload); err != nil {
		return c.JSON(http.StatusUnprocessableEntity, api.Errors("validation failed", err.Error()))
	}

	text := strings.TrimSpace(payload.Text)
	if text == "" {
		return c.JSON(http.StatusUnprocessableEntity, api.Error("text is required"))
	}

	activeChar := h.state.Character()
	exprInput := strings.TrimSpace(payload.Expression)
	restingExpr := activeChar.Expression
	var segments []runtime.SpeechSegment
	if strings.EqualFold(exprInput, "auto") {
		profile := assistant.EmotionProfileForCharacter(activeChar)
		detected, finalResult := emotion.DetectSegmentsWithProfile(c.Request().Context(), h.emotionDetector, text, profile)
		segments = make([]runtime.SpeechSegment, 0, len(detected))
		for _, seg := range detected {
			segments = append(segments, runtime.SpeechSegment{
				Text:       seg.Text,
				Expression: seg.Result.Expression,
			})
		}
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
			return c.JSON(http.StatusUnprocessableEntity, api.Error("unsupported expression"))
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

	utterance := runtime.SpeechUtterance{
		Text:           text,
		Expression:     restingExpr,
		Segments:       segments,
		Source:         "v1",
		TargetDeviceID: payload.TargetDeviceID,
		Interrupt:      interrupt,
	}
	tts.AttachUtteranceAudio(c.Request().Context(), h.ttsService, &utterance, activeChar.Voice, activeChar.Emotion, "/admin/tts/audio")
	saved := h.state.EnqueueSpeech(utterance)

	return c.JSON(http.StatusOK, api.Success(saved, api.CreateRequest(c)))
}

func (h *Devices) stopSpeech(c *echo.Context) error {
	stopSeq := h.state.StopSpeech()
	return c.JSON(http.StatusOK, api.Success(map[string]uint64{"stop_seq": stopSeq}, api.CreateRequest(c)))
}

// SetEmotionDetector configures automatic emotion detection when speak requests pass expression="auto".
func (h *Devices) SetEmotionDetector(detector emotion.Detector) *Devices {
	h.emotionDetector = detector
	return h
}

// SetTTSService attaches a Brain neural TTS service for /v1/devices/speak audio synthesis.
func (h *Devices) SetTTSService(service *tts.Service) *Devices {
	h.ttsService = service
	return h
}

// CreateDevices registers device registration, heartbeat, and hardware expression endpoints under /v1.
func CreateDevices(g *echo.Group, state *runtime.State, controller hardware.Controller) *Devices {
	return (&Devices{
		echo:     g,
		state:    state,
		hardware: controller,
	}).initialize()
}
