package admin

import (
	"bytes"
	"embed"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"github.com/jurgisjaska/jorogumo/internal/api"
	"github.com/jurgisjaska/jorogumo/internal/assistant"
	"github.com/jurgisjaska/jorogumo/internal/hardware"
	"github.com/jurgisjaska/jorogumo/internal/runtime"
	"github.com/labstack/echo/v5"
)

//go:embed templates/*.html
var templateFS embed.FS

type (
	Admin struct {
		echo      *echo.Echo
		engine    *assistant.Engine
		state     *runtime.State
		hardware  hardware.Controller
		templates *template.Template
	}

	expressionPayload struct {
		Expression string `json:"expression"`
	}
)

func (h *Admin) initialize() *Admin {
	h.templates = template.Must(template.ParseFS(templateFS, "templates/*.html"))

	h.echo.GET("/admin", h.index)
	h.echo.GET("/admin/snapshot", h.snapshot)
	h.echo.POST("/admin/config", h.updateConfig)
	h.echo.POST("/admin/chat", h.chat)
	h.echo.POST("/admin/expression", h.expression)
	h.echo.POST("/admin/heartbeat", h.heartbeat)

	h.echo.GET("/device", h.deviceView)

	return h
}

func (h *Admin) index(c *echo.Context) error {
	return h.render(c, "dashboard.html", h.state.Snapshot())
}

func (h *Admin) deviceView(c *echo.Context) error {
	return h.render(c, "device.html", h.state.Snapshot())
}

func (h *Admin) snapshot(c *echo.Context) error {
	return c.JSON(http.StatusOK, api.Success(h.state.Snapshot(), api.CreateRequest(c)))
}

func (h *Admin) updateConfig(c *echo.Context) error {
	var cfg runtime.CharacterConfig

	if strings.Contains(c.Request().Header.Get(echo.HeaderContentType), echo.MIMEApplicationJSON) {
		if err := c.Bind(&cfg); err != nil {
			return c.JSON(http.StatusBadRequest, api.Error("invalid config payload"))
		}
	} else {
		temp, _ := strconv.ParseFloat(c.FormValue("temperature"), 64)
		cfg = runtime.CharacterConfig{
			Name:         c.FormValue("name"),
			Model:        c.FormValue("model"),
			Temperature:  temp,
			Persona:      c.FormValue("persona"),
			SystemPrompt: c.FormValue("system_prompt"),
			Prompts: map[string]string{
				"greeting": c.FormValue("greeting"),
			},
		}
	}

	updated := h.state.UpdateCharacter(cfg)
	if wantsJSON(c) {
		return c.JSON(http.StatusOK, api.Success(updated, api.CreateRequest(c)))
	}
	return c.Redirect(http.StatusSeeOther, "/admin")
}

func (h *Admin) chat(c *echo.Context) error {
	var req assistant.ChatRequest
	if strings.Contains(c.Request().Header.Get(echo.HeaderContentType), echo.MIMEApplicationJSON) {
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, api.Error("invalid chat payload"))
		}
	} else {
		req = assistant.ChatRequest{
			DeviceID: "admin-dashboard",
			Message:  c.FormValue("message"),
		}
	}

	if strings.TrimSpace(req.Message) == "" {
		return c.JSON(http.StatusBadRequest, api.Error("message is required"))
	}

	resp, err := h.engine.Chat(c.Request().Context(), req)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, api.Error(err.Error()))
	}

	if wantsJSON(c) {
		return c.JSON(http.StatusOK, api.Success(resp, api.CreateRequest(c)))
	}
	return c.Redirect(http.StatusSeeOther, "/admin")
}

func (h *Admin) expression(c *echo.Context) error {
	var payload expressionPayload
	if err := c.Bind(&payload); err != nil || strings.TrimSpace(payload.Expression) == "" {
		return c.JSON(http.StatusBadRequest, api.Error("expression is required"))
	}

	h.state.SetExpression(payload.Expression)
	if h.hardware != nil {
		_ = h.hardware.SetExpression(c.Request().Context(), payload.Expression)
	}

	return c.JSON(http.StatusOK, api.Success(h.state.Character(), api.CreateRequest(c)))
}

func (h *Admin) heartbeat(c *echo.Context) error {
	var hb runtime.DeviceHeartbeat
	if err := c.Bind(&hb); err != nil || strings.TrimSpace(hb.ID) == "" {
		return c.JSON(http.StatusBadRequest, api.Error("device id is required"))
	}

	saved := h.state.UpsertDevice(hb)
	return c.JSON(http.StatusOK, api.Success(saved, api.CreateRequest(c)))
}

func (h *Admin) render(c *echo.Context, name string, data any) error {
	var buf bytes.Buffer
	if err := h.templates.ExecuteTemplate(&buf, name, data); err != nil {
		return err
	}
	return c.HTMLBlob(http.StatusOK, buf.Bytes())
}

func wantsJSON(c *echo.Context) bool {
	return strings.Contains(c.Request().Header.Get(echo.HeaderAccept), echo.MIMEApplicationJSON) ||
		strings.Contains(c.Request().Header.Get(echo.HeaderContentType), echo.MIMEApplicationJSON)
}

// CreateAdmin registers the embedded Go admin dashboard and Android device kiosk UI routes.
func CreateAdmin(e *echo.Echo, engine *assistant.Engine, state *runtime.State, controller hardware.Controller) *Admin {
	return (&Admin{
		echo:     e,
		engine:   engine,
		state:    state,
		hardware: controller,
	}).initialize()
}
