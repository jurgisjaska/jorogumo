package tools

import (
	"context"
	"testing"

	"github.com/jurgisjaska/jorogumo/internal/hardware"
	"github.com/jurgisjaska/jorogumo/internal/runtime"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCharacterInfoTool(t *testing.T) {
	state := runtime.CreateState("gemini-2.5-flash")
	state.SetExpressionState(hardware.ExpressionExcited, true)

	tool := CreateCharacterInfoTool(state)

	t.Run("default and active queries return concise active character info and roster", func(t *testing.T) {
		tests := []struct {
			name string
			args map[string]any
		}{
			{name: "nil args", args: nil},
			{name: "empty args", args: map[string]any{}},
			{name: "empty string", args: map[string]any{"character": "   "}},
			{name: "active keyword", args: map[string]any{"character": "active"}},
			{name: "current keyword", args: map[string]any{"character": "current"}},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				out, err := tool.Execute(context.Background(), tt.args)
				require.NoError(t, err)

				assert.Contains(t, out, "active: Rocky (slug=rocky, expression=excited, model=gemini-2.5-flash)")
				assert.Contains(t, out, "Eridian engineer")
				assert.Contains(t, out, "available: Rocky (active), TARS, J.A.R.V.I.S.")
				// Ensure internal/noisy fields are NOT leaked to the LLM.
				assert.NotContains(t, out, "tts_voice")
				assert.NotContains(t, out, "fx_preset")
				assert.NotContains(t, out, "prompt_keys")
			})
		}
	})

	t.Run("all query lists every character concisely", func(t *testing.T) {
		for _, q := range []string{"all", "list", "*"} {
			out, err := tool.Execute(context.Background(), map[string]any{"character": q})
			require.NoError(t, err)

			assert.Contains(t, out, "- Rocky [active] (slug=rocky):")
			assert.Contains(t, out, "- TARS (slug=tars):")
			assert.Contains(t, out, "- J.A.R.V.I.S. (slug=jarvis):")
			assert.NotContains(t, out, "{")
		}
	})

	t.Run("specific character lookup by slug, formatted name, normalized name, ID, and fallback arg keys", func(t *testing.T) {
		tests := []struct {
			name     string
			args     map[string]any
			wantSlug string
			wantName string
		}{
			{name: "by slug", args: map[string]any{"character": "tars"}, wantSlug: "tars", wantName: "TARS"},
			{name: "by normalized name without dots", args: map[string]any{"character": "jarvis"}, wantSlug: "jarvis", wantName: "J.A.R.V.I.S."},
			{name: "by formatted name", args: map[string]any{"character": "J.A.R.V.I.S."}, wantSlug: "jarvis", wantName: "J.A.R.V.I.S."},
			{name: "by ID", args: map[string]any{"character": runtime.StarterTARSID}, wantSlug: "tars", wantName: "TARS"},
			{name: "by prefix", args: map[string]any{"character": "jarv"}, wantSlug: "jarvis", wantName: "J.A.R.V.I.S."},
			{name: "by fallback input key", args: map[string]any{"input": "tars"}, wantSlug: "tars", wantName: "TARS"},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				out, err := tool.Execute(context.Background(), tt.args)
				require.NoError(t, err)

				assert.Contains(t, out, "name="+tt.wantName)
				assert.Contains(t, out, "slug="+tt.wantSlug)
				assert.Contains(t, out, "active=false")
				assert.Contains(t, out, "persona=")
				assert.Contains(t, out, "greeting=")
			})
		}
	})

	t.Run("reflects live active character switch and custom characters", func(t *testing.T) {
		_, err := state.CreateCharacter(runtime.CharacterConfig{
			Name:    "GLaDOS",
			Persona: "Passive-aggressive enrichment center AI.",
		})
		require.NoError(t, err)

		_, err = state.ActivateCharacter("tars")
		require.NoError(t, err)

		out, err := tool.Execute(context.Background(), nil)
		require.NoError(t, err)
		assert.Contains(t, out, "active: TARS")
		assert.Contains(t, out, "GLaDOS")

		gladosOut, err := tool.Execute(context.Background(), map[string]any{"character": "glados"})
		require.NoError(t, err)
		assert.Contains(t, gladosOut, "name=GLaDOS")
		assert.Contains(t, gladosOut, "persona=Passive-aggressive enrichment center AI.")
	})

	t.Run("unknown character returns informative error", func(t *testing.T) {
		_, err := tool.Execute(context.Background(), map[string]any{"character": "hal9000"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), `character "hal9000" not found`)
		assert.Contains(t, err.Error(), "Rocky")
	})

	t.Run("nil state returns error", func(t *testing.T) {
		nilTool := CreateCharacterInfoTool(nil)
		_, err := nilTool.Execute(context.Background(), nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unavailable")
	})
}

func TestCharacterInfoToolRegistryAndPersistence(t *testing.T) {
	state := runtime.CreateState("gemini-2.5-flash")
	repo := newStubToolRepo()

	reg := CreateDefaultRegistry()
	reg.Register(CreateCharacterInfoTool(state))
	reg.SetRepository(repo)
	require.NoError(t, reg.Bootstrap())

	// Built-in metadata and optional parameter are exposed in AI Definitions.
	var found bool
	for _, def := range reg.Definitions() {
		if def.Name == "character_info" {
			found = true
			require.NotNil(t, def.Parameters)
			assert.Equal(t, "object", def.Parameters["type"])
			props, ok := def.Parameters["properties"].(map[string]any)
			require.True(t, ok)
			_, hasCharParam := props["character"]
			assert.True(t, hasCharParam)
			_, hasRequired := def.Parameters["required"]
			assert.False(t, hasRequired)
		}
	}
	assert.True(t, found)

	// Updating built-in metadata preserves code-defined parameters.
	updated, err := reg.Update("character_info", ToolConfig{
		DisplayName:    "Character Inspector",
		Description:    "Inspects active and library characters.",
		Category:       "character",
		IsEnabled:      true,
		TimeoutSeconds: 5,
	})
	require.NoError(t, err)
	assert.Equal(t, "Character Inspector", updated.DisplayName)
	require.Len(t, updated.Parameters, 1)
	assert.Equal(t, "character", updated.Parameters[0].Name)

	// Simulate restart with a persisted DB row missing tool_parameters: Bootstrap restores code-defined params.
	persisted, err := repo.FindByName("character_info")
	require.NoError(t, err)
	persisted.Parameters = nil
	require.NoError(t, repo.Update(persisted))

	restarted := CreateDefaultRegistry()
	restarted.Register(CreateCharacterInfoTool(state))
	restarted.SetRepository(repo)
	require.NoError(t, restarted.Bootstrap())

	cfg, ok := restarted.Get("character_info")
	require.True(t, ok)
	assert.Equal(t, "Character Inspector", cfg.DisplayName)
	require.Len(t, cfg.Parameters, 1)
	assert.Equal(t, "character", cfg.Parameters[0].Name)

	res, err := restarted.TestExecute(context.Background(), "character_info", map[string]any{"character": "jarvis"})
	require.NoError(t, err)
	assert.True(t, res.Success)
	assert.Contains(t, res.Output, "name=J.A.R.V.I.S.")
}
