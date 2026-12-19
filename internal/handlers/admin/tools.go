package admin

import (
	"errors"
	"net/http"
	"strings"

	"github.com/jurgisjaska/jorogumo/internal/api"
	"github.com/jurgisjaska/jorogumo/internal/tools"
	"github.com/labstack/echo/v5"
)

type (
	toggleToolPayload struct {
		IsEnabled bool `json:"is_enabled"`
	}

	testToolPayload struct {
		Arguments map[string]any `json:"arguments,omitempty"`
	}
)

func (h *Admin) listTools(c *echo.Context) error {
	if h.tools == nil {
		return c.JSON(http.StatusOK, api.Success([]tools.ToolConfig{}, api.CreateRequest(c)))
	}
	return c.JSON(http.StatusOK, api.Success(h.tools.List(), api.CreateRequest(c)))
}

func (h *Admin) showTool(c *echo.Context) error {
	if h.tools == nil {
		return c.JSON(http.StatusNotFound, api.Error("tool not found"))
	}
	item, ok := h.tools.Get(strings.TrimSpace(c.Param("id")))
	if !ok {
		return c.JSON(http.StatusNotFound, api.Error("tool not found"))
	}
	return c.JSON(http.StatusOK, api.Success(item, api.CreateRequest(c)))
}

func (h *Admin) createTool(c *echo.Context) error {
	if h.tools == nil {
		return c.JSON(http.StatusServiceUnavailable, api.Error("tool registry unavailable"))
	}
	var payload tools.ToolConfig
	if err := c.Bind(&payload); err != nil {
		return c.JSON(http.StatusBadRequest, api.Error("invalid tool payload"))
	}
	created, err := h.tools.Create(payload)
	if err != nil {
		return c.JSON(toolErrorStatus(err), api.Error(err.Error()))
	}
	return c.JSON(http.StatusCreated, api.Success(created, api.CreateRequest(c)))
}

func (h *Admin) updateTool(c *echo.Context) error {
	if h.tools == nil {
		return c.JSON(http.StatusServiceUnavailable, api.Error("tool registry unavailable"))
	}
	var payload tools.ToolConfig
	if err := c.Bind(&payload); err != nil {
		return c.JSON(http.StatusBadRequest, api.Error("invalid tool payload"))
	}
	updated, err := h.tools.Update(strings.TrimSpace(c.Param("id")), payload)
	if err != nil {
		return c.JSON(toolErrorStatus(err), api.Error(err.Error()))
	}
	return c.JSON(http.StatusOK, api.Success(updated, api.CreateRequest(c)))
}

func (h *Admin) toggleTool(c *echo.Context) error {
	if h.tools == nil {
		return c.JSON(http.StatusServiceUnavailable, api.Error("tool registry unavailable"))
	}
	var payload toggleToolPayload
	if err := c.Bind(&payload); err != nil {
		return c.JSON(http.StatusBadRequest, api.Error("invalid toggle payload"))
	}
	updated, err := h.tools.SetEnabled(strings.TrimSpace(c.Param("id")), payload.IsEnabled)
	if err != nil {
		return c.JSON(toolErrorStatus(err), api.Error(err.Error()))
	}
	return c.JSON(http.StatusOK, api.Success(updated, api.CreateRequest(c)))
}

func (h *Admin) deleteTool(c *echo.Context) error {
	if h.tools == nil {
		return c.JSON(http.StatusServiceUnavailable, api.Error("tool registry unavailable"))
	}
	deletedName, err := h.tools.Delete(strings.TrimSpace(c.Param("id")))
	if err != nil {
		return c.JSON(toolErrorStatus(err), api.Error(err.Error()))
	}
	return c.JSON(http.StatusOK, api.Success(map[string]string{"deleted": deletedName}, api.CreateRequest(c)))
}

func (h *Admin) testTool(c *echo.Context) error {
	if h.tools == nil {
		return c.JSON(http.StatusServiceUnavailable, api.Error("tool registry unavailable"))
	}
	var payload testToolPayload
	_ = c.Bind(&payload)

	res, err := h.tools.TestExecute(c.Request().Context(), strings.TrimSpace(c.Param("id")), payload.Arguments)
	if err != nil {
		return c.JSON(toolErrorStatus(err), api.Error(err.Error()))
	}
	return c.JSON(http.StatusOK, api.Success(res, api.CreateRequest(c)))
}

func toolErrorStatus(err error) int {
	switch {
	case errors.Is(err, tools.ErrToolNotFound):
		return http.StatusNotFound
	case errors.Is(err, tools.ErrToolAlreadyExists):
		return http.StatusConflict
	case errors.Is(err, tools.ErrCannotDeleteBuiltin), errors.Is(err, tools.ErrInvalidToolName):
		return http.StatusBadRequest
	default:
		return http.StatusBadRequest
	}
}
