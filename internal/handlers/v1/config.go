package v1

import (
	"net/http"

	"github.com/jurgisjaska/jorogumo/internal/api"
	"github.com/jurgisjaska/jorogumo/internal/characters"
	"github.com/jurgisjaska/jorogumo/internal/runtime"
	"github.com/labstack/echo/v5"
)

type Config struct {
	echo       *echo.Group
	state      *runtime.State
	characters *characters.Service
}

func (h *Config) initialize() *Config {
	h.echo.GET("/config", h.show)
	h.echo.PUT("/config", h.update)
	return h
}

func (h *Config) show(c *echo.Context) error {
	return c.JSON(http.StatusOK, api.Success(h.state.Character(), api.CreateRequest(c)))
}

func (h *Config) update(c *echo.Context) error {
	var payload runtime.CharacterConfig
	if err := c.Bind(&payload); err != nil {
		return c.JSON(http.StatusBadRequest, api.Error("invalid config payload"))
	}

	var updated runtime.CharacterConfig
	if h.characters != nil {
		updated = h.characters.UpdateActive(payload)
	} else {
		updated = h.state.UpdateCharacter(payload)
	}
	return c.JSON(http.StatusOK, api.Success(updated, api.CreateRequest(c)))
}

// SetCharacterService configures a character library service so /v1/config updates persist to MariaDB.
func (h *Config) SetCharacterService(service *characters.Service) *Config {
	h.characters = service
	return h
}

// CreateConfig registers live character & prompt hot-reload endpoints under /v1.
func CreateConfig(g *echo.Group, state *runtime.State) *Config {
	return (&Config{
		echo:  g,
		state: state,
	}).initialize()
}
