package v1

import (
	"errors"
	"net/http"

	"github.com/jurgisjaska/jorogumo/internal/api"
	"github.com/jurgisjaska/jorogumo/internal/characters"
	"github.com/jurgisjaska/jorogumo/internal/runtime"
	"github.com/labstack/echo/v5"
)

type (
	activateRequest struct {
		Greet          bool   `json:"greet"`
		TargetDeviceID string `json:"target_device_id,omitempty"`
	}

	// Characters exposes RESTful CRUD and activation endpoints for the character library under /v1.
	Characters struct {
		echo    *echo.Group
		service *characters.Service
	}
)

func (h *Characters) initialize() *Characters {
	h.echo.GET("/characters", h.index)
	h.echo.GET("/characters/:id", h.show)
	h.echo.POST("/characters", h.create)
	h.echo.PUT("/characters/:id", h.update)
	h.echo.DELETE("/characters/:id", h.destroy)
	h.echo.POST("/characters/:id/activate", h.activate)
	h.echo.POST("/characters/:id/duplicate", h.duplicate)
	return h
}

func (h *Characters) index(c *echo.Context) error {
	return c.JSON(http.StatusOK, api.Success(h.service.List(), api.CreateRequest(c)))
}

func (h *Characters) show(c *echo.Context) error {
	item, ok := h.service.Get(c.Param("id"))
	if !ok {
		return c.JSON(http.StatusNotFound, api.Error("character not found"))
	}
	return c.JSON(http.StatusOK, api.Success(item, api.CreateRequest(c)))
}

func (h *Characters) create(c *echo.Context) error {
	var payload runtime.CharacterConfig
	if err := c.Bind(&payload); err != nil {
		return c.JSON(http.StatusBadRequest, api.Error("invalid character payload"))
	}

	created, err := h.service.Create(c.Request().Context(), payload)
	if err != nil {
		return mapCharacterError(c, err)
	}
	return c.JSON(http.StatusCreated, api.Success(created, api.CreateRequest(c)))
}

func (h *Characters) update(c *echo.Context) error {
	var payload runtime.CharacterConfig
	if err := c.Bind(&payload); err != nil {
		return c.JSON(http.StatusBadRequest, api.Error("invalid character payload"))
	}

	updated, err := h.service.Update(c.Param("id"), payload)
	if err != nil {
		return mapCharacterError(c, err)
	}
	return c.JSON(http.StatusOK, api.Success(updated, api.CreateRequest(c)))
}

func (h *Characters) destroy(c *echo.Context) error {
	nextActive, err := h.service.Delete(c.Request().Context(), c.Param("id"))
	if err != nil {
		return mapCharacterError(c, err)
	}
	return c.JSON(http.StatusOK, api.Success(nextActive, api.CreateRequest(c)))
}

func (h *Characters) activate(c *echo.Context) error {
	var payload activateRequest
	_ = c.Bind(&payload)

	active, err := h.service.Activate(c.Request().Context(), c.Param("id"), characters.ActivateOptions{
		Greet:          payload.Greet,
		TargetDeviceID: payload.TargetDeviceID,
	})
	if err != nil {
		return mapCharacterError(c, err)
	}
	return c.JSON(http.StatusOK, api.Success(active, api.CreateRequest(c)))
}

func (h *Characters) duplicate(c *echo.Context) error {
	dup, err := h.service.Duplicate(c.Param("id"))
	if err != nil {
		return mapCharacterError(c, err)
	}
	return c.JSON(http.StatusCreated, api.Success(dup, api.CreateRequest(c)))
}

func mapCharacterError(c *echo.Context, err error) error {
	switch {
	case errors.Is(err, runtime.ErrCharacterNotFound):
		return c.JSON(http.StatusNotFound, api.Error(err.Error()))
	case errors.Is(err, runtime.ErrCharacterNameRequired):
		return c.JSON(http.StatusUnprocessableEntity, api.Error(err.Error()))
	case errors.Is(err, runtime.ErrCannotDeleteLastCharacter):
		return c.JSON(http.StatusConflict, api.Error(err.Error()))
	default:
		return c.JSON(http.StatusInternalServerError, api.Error(err.Error()))
	}
}

// CreateCharacters registers character library endpoints under /v1.
func CreateCharacters(g *echo.Group, service *characters.Service) *Characters {
	return (&Characters{
		echo:    g,
		service: service,
	}).initialize()
}
