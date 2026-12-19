package admin

import (
	"errors"
	"net/http"
	"strings"

	"github.com/jurgisjaska/jorogumo/internal/api"
	"github.com/jurgisjaska/jorogumo/internal/commands"
	"github.com/labstack/echo/v5"
)

type (
	toggleCommandPayload struct {
		IsEnabled bool `json:"is_enabled"`
	}

	testCommandMatchPayload struct {
		Input string `json:"input"`
	}
)

func (h *Admin) listCommands(c *echo.Context) error {
	if h.commands == nil {
		return c.JSON(http.StatusOK, api.Success([]commands.CommandConfig{}, api.CreateRequest(c)))
	}
	return c.JSON(http.StatusOK, api.Success(h.commands.List(), api.CreateRequest(c)))
}

func (h *Admin) showCommand(c *echo.Context) error {
	if h.commands == nil {
		return c.JSON(http.StatusNotFound, api.Error("command not found"))
	}
	item, ok := h.commands.Get(strings.TrimSpace(c.Param("id")))
	if !ok {
		return c.JSON(http.StatusNotFound, api.Error("command not found"))
	}
	return c.JSON(http.StatusOK, api.Success(item, api.CreateRequest(c)))
}

func (h *Admin) createCommand(c *echo.Context) error {
	if h.commands == nil {
		return c.JSON(http.StatusServiceUnavailable, api.Error("command registry unavailable"))
	}
	var payload commands.CommandConfig
	if err := c.Bind(&payload); err != nil {
		return c.JSON(http.StatusBadRequest, api.Error("invalid command payload"))
	}
	created, err := h.commands.Create(payload)
	if err != nil {
		return c.JSON(commandErrorStatus(err), api.Error(err.Error()))
	}
	return c.JSON(http.StatusCreated, api.Success(created, api.CreateRequest(c)))
}

func (h *Admin) updateCommand(c *echo.Context) error {
	if h.commands == nil {
		return c.JSON(http.StatusServiceUnavailable, api.Error("command registry unavailable"))
	}
	var payload commands.CommandConfig
	if err := c.Bind(&payload); err != nil {
		return c.JSON(http.StatusBadRequest, api.Error("invalid command payload"))
	}
	updated, err := h.commands.Update(strings.TrimSpace(c.Param("id")), payload)
	if err != nil {
		return c.JSON(commandErrorStatus(err), api.Error(err.Error()))
	}
	return c.JSON(http.StatusOK, api.Success(updated, api.CreateRequest(c)))
}

func (h *Admin) toggleCommand(c *echo.Context) error {
	if h.commands == nil {
		return c.JSON(http.StatusServiceUnavailable, api.Error("command registry unavailable"))
	}
	var payload toggleCommandPayload
	if err := c.Bind(&payload); err != nil {
		return c.JSON(http.StatusBadRequest, api.Error("invalid toggle payload"))
	}
	updated, err := h.commands.SetEnabled(strings.TrimSpace(c.Param("id")), payload.IsEnabled)
	if err != nil {
		return c.JSON(commandErrorStatus(err), api.Error(err.Error()))
	}
	return c.JSON(http.StatusOK, api.Success(updated, api.CreateRequest(c)))
}

func (h *Admin) deleteCommand(c *echo.Context) error {
	if h.commands == nil {
		return c.JSON(http.StatusServiceUnavailable, api.Error("command registry unavailable"))
	}
	deletedName, err := h.commands.Delete(strings.TrimSpace(c.Param("id")))
	if err != nil {
		return c.JSON(commandErrorStatus(err), api.Error(err.Error()))
	}
	return c.JSON(http.StatusOK, api.Success(map[string]string{"deleted": deletedName}, api.CreateRequest(c)))
}

func (h *Admin) testCommandMatch(c *echo.Context) error {
	if h.commands == nil {
		return c.JSON(http.StatusServiceUnavailable, api.Error("command registry unavailable"))
	}
	var payload testCommandMatchPayload
	if err := c.Bind(&payload); err != nil {
		return c.JSON(http.StatusBadRequest, api.Error("invalid test payload"))
	}
	var aliases []string
	if h.state != nil {
		active := h.state.Character()
		aliases = []string{active.Name, active.Slug}
	}
	res := h.commands.TestMatch(payload.Input, aliases)
	return c.JSON(http.StatusOK, api.Success(res, api.CreateRequest(c)))
}

func commandErrorStatus(err error) int {
	switch {
	case errors.Is(err, commands.ErrCommandNotFound):
		return http.StatusNotFound
	case errors.Is(err, commands.ErrCommandAlreadyExists):
		return http.StatusConflict
	case errors.Is(err, commands.ErrCannotDeleteBuiltin), errors.Is(err, commands.ErrInvalidCommandName):
		return http.StatusBadRequest
	default:
		return http.StatusBadRequest
	}
}
