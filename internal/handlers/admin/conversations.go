package admin

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/jurgisjaska/jorogumo/internal/api"
	"github.com/jurgisjaska/jorogumo/internal/conversations"
	"github.com/labstack/echo/v5"
)

func (h *Admin) listConversations(c *echo.Context) error {
	if h.conversations == nil || !h.conversations.Enabled() {
		return c.JSON(http.StatusOK, api.Success([]conversations.Summary{}, api.CreateRequest(c)))
	}

	characterID := strings.TrimSpace(c.QueryParam("character_id"))
	limit, _ := strconv.Atoi(strings.TrimSpace(c.QueryParam("limit")))
	if limit <= 0 {
		limit = 50
	}

	items, err := h.conversations.List(characterID, limit)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, api.Error(err.Error()))
	}
	return c.JSON(http.StatusOK, api.Success(items, api.CreateRequest(c)))
}

func (h *Admin) showConversation(c *echo.Context) error {
	if h.conversations == nil || !h.conversations.Enabled() {
		return c.JSON(http.StatusNotFound, api.Error("conversation not found"))
	}

	detail, err := h.conversations.Get(strings.TrimSpace(c.Param("id")))
	if err != nil {
		switch {
		case errors.Is(err, conversations.ErrInvalidConversationID):
			return c.JSON(http.StatusBadRequest, api.Error(err.Error()))
		case errors.Is(err, conversations.ErrConversationNotFound):
			return c.JSON(http.StatusNotFound, api.Error(err.Error()))
		default:
			return c.JSON(http.StatusInternalServerError, api.Error(err.Error()))
		}
	}
	return c.JSON(http.StatusOK, api.Success(detail, api.CreateRequest(c)))
}

func (h *Admin) deleteConversation(c *echo.Context) error {
	if h.conversations == nil || !h.conversations.Enabled() {
		return c.JSON(http.StatusNotFound, api.Error("conversation not found"))
	}

	id := strings.TrimSpace(c.Param("id"))
	if err := h.conversations.Delete(id); err != nil {
		switch {
		case errors.Is(err, conversations.ErrInvalidConversationID):
			return c.JSON(http.StatusBadRequest, api.Error(err.Error()))
		case errors.Is(err, conversations.ErrConversationNotFound):
			return c.JSON(http.StatusNotFound, api.Error(err.Error()))
		default:
			return c.JSON(http.StatusInternalServerError, api.Error(err.Error()))
		}
	}
	if h.engine != nil {
		h.engine.ClearHistoryIfConversation(id)
	}
	return c.JSON(http.StatusOK, api.Success(map[string]string{"deleted": id}, api.CreateRequest(c)))
}
