package handlers

import (
	"net/http"

	"github.com/jmoiron/sqlx"
	"github.com/jurgisjaska/jorogumo/internal/api"
	"github.com/labstack/echo/v5"
)

type Status struct {
	echo     *echo.Echo
	database *sqlx.DB
}

func (h *Status) initialize() *Status {
	// setup repositories used by the handler
	// h.invitation = database.CreateInvitation(h.database)

	// setup endpoints for the handler
	h.echo.GET("/status", h.index)

	return h
}

func (h *Status) index(c *echo.Context) error {
	return c.JSON(http.StatusOK, api.Success("OK", api.CreateRequest(c)))
}

func CreateStatus(e *echo.Echo, d *sqlx.DB) *Status {
	return (&Status{echo: e, database: d}).initialize()
}
