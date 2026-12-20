package tools

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"testing"
	"time"

	dbtool "github.com/jurgisjaska/jorogumo/internal/database/tool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

type stubToolRepo struct {
	items  map[uint64]dbtool.Tool
	nextID uint64
}

func newStubToolRepo() *stubToolRepo {
	return &stubToolRepo{items: make(map[uint64]dbtool.Tool)}
}

func (r *stubToolRepo) Find(id uint64) (*dbtool.Tool, error) {
	t, ok := r.items[id]
	if !ok {
		return nil, ErrToolNotFound
	}
	return &t, nil
}

func (r *stubToolRepo) FindByName(name string) (*dbtool.Tool, error) {
	for _, t := range r.items {
		if t.Name == name {
			cp := t
			return &cp, nil
		}
	}
	return nil, ErrToolNotFound
}

func (r *stubToolRepo) FindAll() (dbtool.Tools, error) {
	out := make(dbtool.Tools, 0, len(r.items))
	for _, t := range r.items {
		out = append(out, t)
	}
	return out, nil
}

func (r *stubToolRepo) Create(entity *dbtool.Tool) error {
	if entity.ID == 0 {
		r.nextID++
		entity.ID = r.nextID
	} else if entity.ID > r.nextID {
		r.nextID = entity.ID
	}
	r.items[entity.ID] = *entity
	return nil
}

func (r *stubToolRepo) Update(entity *dbtool.Tool) error {
	r.items[entity.ID] = *entity
	return nil
}

func (r *stubToolRepo) RecordExecution(id uint64, calledAt time.Time, errMsg string) error {
	if t, ok := r.items[id]; ok {
		t.CallCount++
		t.LastCalledAt = &calledAt
		if errMsg != "" {
			t.LastError = &errMsg
		} else {
			t.LastError = nil
		}
		r.items[id] = t
	}
	return nil
}

func (r *stubToolRepo) Delete(id uint64) error {
	delete(r.items, id)
	return nil
}

func TestDefaultRegistry(t *testing.T) {
	reg := CreateDefaultRegistry()

	defs := reg.Definitions()
	require.Len(t, defs, 4)
	assert.Equal(t, "brain_uptime", defs[0].Name)
	assert.Equal(t, "current_time", defs[1].Name)
	assert.Equal(t, "disk_usage", defs[2].Name)
	assert.Equal(t, "host_info", defs[3].Name)

	timeOut, err := reg.Execute(context.Background(), "current_time", nil)
	require.NoError(t, err)
	assert.Contains(t, timeOut, "utc=")

	hostOut, err := reg.Execute(context.Background(), "host_info", nil)
	require.NoError(t, err)
	assert.Contains(t, hostOut, "os=")

	uptimeOut, err := reg.Execute(context.Background(), "brain_uptime", nil)
	require.NoError(t, err)
	assert.Contains(t, uptimeOut, "uptime=")

	diskOut, err := reg.Execute(context.Background(), "disk_usage", nil)
	require.NoError(t, err)
	assert.Contains(t, diskOut, "free_gb=")

	_, err = reg.Execute(context.Background(), "missing_tool", nil)
	assert.Error(t, err)
}

func TestRegistryManagementCustomToolsAndPersistence(t *testing.T) {
	repo := newStubToolRepo()
	reg := CreateDefaultRegistry().SetRepository(repo)
	require.NoError(t, reg.Bootstrap())

	// All 4 built-ins seeded into repo.
	persisted, err := repo.FindAll()
	require.NoError(t, err)
	assert.Len(t, persisted, 4)

	// Disabling a built-in hides it from AI Definitions and blocks LLM Execute, while TestExecute still works.
	updated, err := reg.SetEnabled("host_info", false)
	require.NoError(t, err)
	assert.False(t, updated.IsEnabled)
	assert.Len(t, reg.Definitions(), 3)

	_, err = reg.Execute(context.Background(), "host_info", nil)
	assert.ErrorIs(t, err, ErrToolDisabled)

	testRes, err := reg.TestExecute(context.Background(), "host_info", nil)
	require.NoError(t, err)
	assert.True(t, testRes.Success)
	assert.Contains(t, testRes.Output, "os=")

	// Cannot delete built-in tools.
	_, err = reg.Delete("host_info")
	assert.ErrorIs(t, err, ErrCannotDeleteBuiltin)

	// Create custom HTTP webhook tool with parameter + header interpolation.
	var gotURL, gotAuth, gotBody string
	reg.SetHTTPClient(&http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			gotURL = r.URL.String()
			gotAuth = r.Header.Get("Authorization")
			raw, _ := io.ReadAll(r.Body)
			gotBody = string(raw)
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(bytes.NewReader([]byte(`{"ok":true}`))),
			}, nil
		}),
	})

	created, err := reg.Create(ToolConfig{
		Name:             "office_lights",
		DisplayName:      "Office Lights",
		Description:      "Turns office lights on or off.",
		Kind:             KindHTTP,
		IsEnabled:        true,
		HTTPMethod:       http.MethodPost,
		HTTPURL:          "http://home.local/api/lights?room={{room}}",
		HTTPBodyTemplate: `{"state":"{{state}}"}`,
		TimeoutSeconds:   8,
		Parameters: []ToolParameter{
			{Name: "room", Type: "string", Description: "Room name", Required: true, DefaultValue: "office"},
			{Name: "state", Type: "string", Description: "on or off", Required: true},
		},
		Headers: []ToolHeader{
			{Name: "Authorization", Value: "Bearer secret-token"},
		},
	})
	require.NoError(t, err)
	assert.Equal(t, "office_lights", created.Name)

	// Custom tool appears in AI Definitions with JSON schema parameters.
	var foundDef bool
	for _, d := range reg.Definitions() {
		if d.Name == "office_lights" {
			foundDef = true
			require.NotNil(t, d.Parameters)
			assert.Equal(t, "object", d.Parameters["type"])
		}
	}
	assert.True(t, foundDef)

	out, err := reg.Execute(context.Background(), "office_lights", map[string]any{"room": "lab desk", "state": "on"})
	require.NoError(t, err)
	assert.Equal(t, `{"ok":true}`, out)
	assert.Equal(t, "http://home.local/api/lights?room=lab+desk", gotURL)
	assert.Equal(t, "Bearer secret-token", gotAuth)
	assert.Equal(t, `{"state":"on"}`, gotBody)

	// Create custom shell command tool with safe quoting.
	cmdTool, err := reg.Create(ToolConfig{
		Name:            "echo_note",
		DisplayName:     "Echo Note",
		Description:     "Echoes a note safely.",
		Kind:            KindCommand,
		IsEnabled:       true,
		CommandTemplate: "printf '%s' {{msg}}",
		Parameters: []ToolParameter{
			{Name: "msg", Type: "string", Required: true},
		},
	})
	require.NoError(t, err)
	cmdOut, err := reg.Execute(context.Background(), cmdTool.Name, map[string]any{"msg": "amaze; echo nope"})
	require.NoError(t, err)
	assert.Equal(t, "amaze; echo nope", cmdOut)

	// Restart simulation: fresh registry hydrates disabled built-in + both custom tools from repo.
	restarted := CreateDefaultRegistry().SetRepository(repo)
	require.NoError(t, restarted.Bootstrap())
	reloadedHost, ok := restarted.Get("host_info")
	require.True(t, ok)
	assert.False(t, reloadedHost.IsEnabled)
	assert.Equal(t, uint64(1), reloadedHost.CallCount)

	reloadedHTTP, ok := restarted.Get("office_lights")
	require.True(t, ok)
	assert.Len(t, reloadedHTTP.Parameters, 2)
	assert.Len(t, reloadedHTTP.Headers, 1)

	// Deleting custom tool succeeds.
	deletedName, err := restarted.Delete(cmdTool.ID)
	require.NoError(t, err)
	assert.Equal(t, "echo_note", deletedName)
	_, ok = restarted.Get("echo_note")
	assert.False(t, ok)
}
