package admin

import (
	"net/http"

	"github.com/jurgisjaska/jorogumo/internal/ai"
	"github.com/jurgisjaska/jorogumo/internal/api"
	"github.com/labstack/echo/v5"
)

func (h *Admin) aiStatus(c *echo.Context) error {
	if h.aiRouter == nil {
		return c.JSON(http.StatusOK, api.Success(ai.Status{
			DefaultProvider: ai.ProviderMock,
			DefaultModel:    "local-mock",
			Providers: map[string]ai.ProviderStatus{
				ai.ProviderMock: {
					Name:       ai.ProviderMock,
					Configured: true,
					Available:  true,
					Model:      "local-mock",
				},
			},
		}, api.CreateRequest(c)))
	}
	return c.JSON(http.StatusOK, api.Success(h.aiRouter.Status(c.Request().Context()), api.CreateRequest(c)))
}
