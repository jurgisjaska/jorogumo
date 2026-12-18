package v1

import (
	"net/http"

	"github.com/jurgisjaska/jorogumo/internal/api"
	"github.com/jurgisjaska/jorogumo/internal/assistant"
	"github.com/jurgisjaska/jorogumo/internal/runtime"
	"github.com/labstack/echo/v5"
)

type Assistant struct {
	echo   *echo.Group
	engine *assistant.Engine
	state  *runtime.State
}

func (h *Assistant) initialize() *Assistant {
	h.echo.POST("/assistant/chat", h.create)
	h.echo.GET("/assistant/state", h.index)
	return h
}

func (h *Assistant) index(c *echo.Context) error {
	return c.JSON(http.StatusOK, api.Success(h.state.Snapshot(), api.CreateRequest(c)))
}

func (h *Assistant) create(c *echo.Context) error {
	var payload assistant.ChatRequest
	if err := c.Bind(&payload); err != nil {
		return c.JSON(http.StatusBadRequest, api.Error("invalid chat payload"))
	}
	if err := c.Validate(&payload); err != nil {
		return c.JSON(http.StatusUnprocessableEntity, api.Errors("validation failed", err.Error()))
	}

	resp, err := h.engine.Chat(c.Request().Context(), payload)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, api.Error(err.Error()))
	}

	return c.JSON(http.StatusOK, api.Success(resp, api.CreateRequest(c)))
}

// CreateAssistant registers assistant chat and telemetry endpoints under /v1.
func CreateAssistant(g *echo.Group, engine *assistant.Engine, state *runtime.State) *Assistant {
	return (&Assistant{
		echo:   g,
		engine: engine,
		state:  state,
	}).initialize()
}
