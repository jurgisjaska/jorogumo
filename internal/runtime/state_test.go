package runtime

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStateHotReloadAndTelemetry(t *testing.T) {
	state := CreateState("local-mock")

	updated := state.UpdateCharacter(CharacterConfig{
		Name:         "Rocky",
		SystemPrompt: "Respond like Rocky from Project Hail Mary.",
		Temperature:  0.4,
		Prompts:      map[string]string{"greeting": "Fist my bump!"},
	})

	assert.Equal(t, "Rocky", updated.Name)
	assert.Equal(t, 0.4, updated.Temperature)
	assert.Equal(t, "Fist my bump!", updated.Prompts["greeting"])

	state.UpsertDevice(DeviceHeartbeat{
		ID:           "sgc-android-01",
		Name:         "SGC Android Terminal",
		Type:         "android",
		Capabilities: []string{"display", "audio_in", "audio_out"},
	})

	state.RecordInteraction(InteractionLog{
		DeviceID:   "sgc-android-01",
		UserInput:  "Status report?",
		Response:   "All systems nominal.",
		Expression: "happy",
		LatencyMs:  12,
	})

	snap := state.Snapshot()
	assert.Equal(t, "Rocky", snap.Character.Name)
	require.Len(t, snap.Devices, 1)
	assert.Equal(t, "online", snap.Devices[0].Status)
	require.Len(t, snap.Interactions, 1)
	assert.Equal(t, "Status report?", snap.Interactions[0].UserInput)
}
