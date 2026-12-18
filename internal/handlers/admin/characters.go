package admin

import (
	"errors"
	"net/http"
	"strings"

	"github.com/jurgisjaska/jorogumo/internal/api"
	"github.com/jurgisjaska/jorogumo/internal/characters"
	"github.com/jurgisjaska/jorogumo/internal/hardware"
	"github.com/jurgisjaska/jorogumo/internal/runtime"
	"github.com/jurgisjaska/jorogumo/internal/tts"
	"github.com/labstack/echo/v5"
)

type (
	activateCharacterPayload struct {
		Greet          bool   `json:"greet"`
		TargetDeviceID string `json:"target_device_id,omitempty"`
	}

	previewCharacterPayload struct {
		Text           string `json:"text,omitempty"`
		TargetDeviceID string `json:"target_device_id,omitempty"`
	}
)

func (h *Admin) listCharacters(c *echo.Context) error {
	return c.JSON(http.StatusOK, api.Success(h.characters.List(), api.CreateRequest(c)))
}

func (h *Admin) showCharacter(c *echo.Context) error {
	item, ok := h.characters.Get(c.Param("id"))
	if !ok {
		return c.JSON(http.StatusNotFound, api.Error("character not found"))
	}
	return c.JSON(http.StatusOK, api.Success(item, api.CreateRequest(c)))
}

func (h *Admin) createCharacter(c *echo.Context) error {
	var payload runtime.CharacterConfig
	if err := c.Bind(&payload); err != nil {
		return c.JSON(http.StatusBadRequest, api.Error("invalid character payload"))
	}

	created, err := h.characters.Create(c.Request().Context(), payload)
	if err != nil {
		return mapCharacterError(c, err)
	}
	return c.JSON(http.StatusCreated, api.Success(created, api.CreateRequest(c)))
}

func (h *Admin) updateCharacter(c *echo.Context) error {
	var payload runtime.CharacterConfig
	if err := c.Bind(&payload); err != nil {
		return c.JSON(http.StatusBadRequest, api.Error("invalid character payload"))
	}

	updated, err := h.characters.Update(c.Param("id"), payload)
	if err != nil {
		return mapCharacterError(c, err)
	}
	return c.JSON(http.StatusOK, api.Success(updated, api.CreateRequest(c)))
}

func (h *Admin) activateCharacter(c *echo.Context) error {
	var payload activateCharacterPayload
	_ = c.Bind(&payload)

	active, err := h.characters.Activate(c.Request().Context(), c.Param("id"), characters.ActivateOptions{
		Greet:          payload.Greet,
		TargetDeviceID: payload.TargetDeviceID,
	})
	if err != nil {
		return mapCharacterError(c, err)
	}
	return c.JSON(http.StatusOK, api.Success(active, api.CreateRequest(c)))
}

func (h *Admin) duplicateCharacter(c *echo.Context) error {
	dup, err := h.characters.Duplicate(c.Param("id"))
	if err != nil {
		return mapCharacterError(c, err)
	}
	return c.JSON(http.StatusCreated, api.Success(dup, api.CreateRequest(c)))
}

func (h *Admin) deleteCharacter(c *echo.Context) error {
	nextActive, err := h.characters.Delete(c.Request().Context(), c.Param("id"))
	if err != nil {
		return mapCharacterError(c, err)
	}
	return c.JSON(http.StatusOK, api.Success(nextActive, api.CreateRequest(c)))
}

func (h *Admin) previewCharacter(c *echo.Context) error {
	item, ok := h.characters.Get(c.Param("id"))
	if !ok {
		return c.JSON(http.StatusNotFound, api.Error("character not found"))
	}

	var payload previewCharacterPayload
	_ = c.Bind(&payload)

	text := strings.TrimSpace(payload.Text)
	if text == "" {
		text = strings.TrimSpace(item.Prompts["greeting"])
	}
	if text == "" {
		text = "Hello! Voice preview for " + item.Name + "."
	}

	expr := item.DefaultExpression
	if expr == "" {
		expr = hardware.ExpressionHappy
	}
	var segments []runtime.SpeechSegment
	if h.engine != nil {
		detectedSegs, finalRes := h.engine.DetectSpeechSegmentsForCharacter(c.Request().Context(), text, item)
		if len(detectedSegs) > 0 {
			segments = detectedSegs
			if finalRes.Expression != "" {
				expr = hardware.NormalizeExpression(finalRes.Expression)
			}
		}
	}

	if h.hardware != nil {
		_ = h.hardware.Speak(c.Request().Context(), text)
	}

	utterance := runtime.SpeechUtterance{
		Text:           text,
		Expression:     expr,
		Segments:       segments,
		Voice:          item.Voice,
		Source:         "character-preview",
		DeviceID:       "admin-dashboard",
		TargetDeviceID: payload.TargetDeviceID,
		Interrupt:      true,
	}
	tts.AttachUtteranceAudio(c.Request().Context(), h.ttsService, &utterance, item.Voice, item.Emotion, "/admin/tts/audio")
	saved := h.state.EnqueueSpeech(utterance)

	return c.JSON(http.StatusOK, api.Success(saved, api.CreateRequest(c)))
}

func mapCharacterError(c *echo.Context, err error) error {
	switch {
	case errors.Is(err, runtime.ErrCharacterNotFound):
		return c.JSON(http.StatusNotFound, api.Error(err.Error()))
	case errors.Is(err, runtime.ErrCharacterNameRequired):
		return c.JSON(http.StatusBadRequest, api.Error(err.Error()))
	case errors.Is(err, runtime.ErrCannotDeleteLastCharacter):
		return c.JSON(http.StatusConflict, api.Error(err.Error()))
	default:
		return c.JSON(http.StatusInternalServerError, api.Error(err.Error()))
	}
}
