package v1

import (
	"net/http"

	"github.com/jurgisjaska/jorogumo/internal/api"
	"github.com/jurgisjaska/jorogumo/internal/hardware"
	"github.com/jurgisjaska/jorogumo/internal/runtime"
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

	Devices struct {
		echo     *echo.Group
		state    *runtime.State
		hardware hardware.Controller
	}
)

func (h *Devices) initialize() *Devices {
	h.echo.GET("/devices", h.index)
	h.echo.POST("/devices/heartbeat", h.create)
	h.echo.POST("/devices/expression", h.update)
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

	h.state.SetExpression(payload.Expression)
	if h.hardware != nil {
		_ = h.hardware.SetExpression(c.Request().Context(), payload.Expression)
		if payload.Gesture != "" {
			_ = h.hardware.Move(c.Request().Context(), hardware.MotionCommand{Gesture: payload.Gesture})
		}
	}

	return c.JSON(http.StatusOK, api.Success(h.state.Character(), api.CreateRequest(c)))
}

// CreateDevices registers device registration, heartbeat, and hardware expression endpoints under /v1.
func CreateDevices(g *echo.Group, state *runtime.State, controller hardware.Controller) *Devices {
	return (&Devices{
		echo:     g,
		state:    state,
		hardware: controller,
	}).initialize()
}
