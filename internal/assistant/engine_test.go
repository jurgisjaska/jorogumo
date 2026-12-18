package assistant

import (
	"context"
	"testing"

	"github.com/jurgisjaska/jorogumo/internal/ai"
	"github.com/jurgisjaska/jorogumo/internal/emotion"
	"github.com/jurgisjaska/jorogumo/internal/hardware"
	"github.com/jurgisjaska/jorogumo/internal/runtime"
	"github.com/jurgisjaska/jorogumo/internal/tools"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubProvider struct {
	reply string
}

func (p stubProvider) Name() string { return "stub" }

func (p stubProvider) Generate(_ context.Context, req ai.Request) (ai.Response, error) {
	return ai.Response{
		Content:  p.reply,
		Provider: p.Name(),
		Model:    req.Model,
	}, nil
}

func TestEngineChatAndToolExecution(t *testing.T) {
	state := runtime.CreateState("local-mock")
	hw := hardware.CreateMockController("android-kiosk", hardware.Capabilities{Display: true, AudioOut: true})
	engine := CreateEngine(
		ai.CreateMockProvider("local-mock"),
		tools.CreateDefaultRegistry(),
		hw,
		state,
	)

	t.Run("plain chat records telemetry, enqueues speech, and updates expression", func(t *testing.T) {
		resp, err := engine.Chat(context.Background(), ChatRequest{
			DeviceID:       "admin-dashboard",
			TargetDeviceID: "android-01",
			Message:        "Hello Jorogumo?",
		})
		require.NoError(t, err)
		assert.Equal(t, "Rocky", resp.Character)
		assert.Equal(t, "curious", resp.Expression)
		assert.Equal(t, "Hello Jorogumo?", resp.Reply)
		assert.NotContains(t, resp.Reply, "Heard:")
		assert.NotContains(t, resp.Reply, "Active prompt length")
		assert.Equal(t, "curious", hw.State().Expression)
		assert.Equal(t, resp.Reply, hw.State().LastUtterance)

		snap := state.Snapshot()
		require.Len(t, snap.Speech.Utterances, 1)
		assert.Equal(t, resp.Reply, snap.Speech.Utterances[0].Text)
		assert.Equal(t, "curious", snap.Speech.Utterances[0].Expression)
		assert.Equal(t, "assistant", snap.Speech.Utterances[0].Source)
		assert.Equal(t, "android-01", snap.Speech.Utterances[0].TargetDeviceID)
		assert.Equal(t, "Hello Jorogumo?", snap.Speech.Utterances[0].Heard)
		assert.Greater(t, snap.Speech.Utterances[0].PromptChars, 0)
		assert.Equal(t, "mock", snap.Speech.Utterances[0].Provider)
		require.Len(t, snap.Interactions, 1)
		assert.Greater(t, snap.Interactions[0].PromptChars, 0)
		assert.Equal(t, "mock", snap.Interactions[0].Provider)
	})

	t.Run("tool invocation executes host tool and feeds result back", func(t *testing.T) {
		resp, err := engine.Chat(context.Background(), ChatRequest{
			DeviceID: "rpi-01",
			Message:  "What time is it right now?",
		})
		require.NoError(t, err)
		assert.Equal(t, []string{"current_time"}, resp.ToolsUsed)
		assert.Contains(t, resp.Reply, "utc=")
		assert.Equal(t, "happy", resp.Expression)
	})

	t.Run("respects disabled voice config without enqueueing speech", func(t *testing.T) {
		state.UpdateCharacter(runtime.CharacterConfig{
			Voice: &runtime.VoiceConfig{Enabled: false},
		})
		beforeID := state.Snapshot().Speech.LatestID

		_, err := engine.Chat(context.Background(), ChatRequest{
			DeviceID: "admin-dashboard",
			Message:  "Quiet check",
		})
		require.NoError(t, err)
		assert.Equal(t, beforeID, state.Snapshot().Speech.LatestID)
	})

	t.Run("auto-detects per-sentence emotions from reply when provider omits expression", func(t *testing.T) {
		state.UpdateCharacter(runtime.CharacterConfig{
			Voice: &runtime.VoiceConfig{Enabled: true},
		})
		plainProvider := stubProvider{reply: "I am so sorry that happened. Haha wait, never mind! I'm really proud of what we accomplished today!"}
		autoEngine := CreateEngine(plainProvider, tools.CreateDefaultRegistry(), hw, state)
		autoEngine.SetEmotionDetector(emotion.CreateHeuristicDetector())

		resp, err := autoEngine.Chat(context.Background(), ChatRequest{
			DeviceID: "admin-dashboard",
			Message:  "How did we do",
		})
		require.NoError(t, err)
		assert.Equal(t, hardware.ExpressionProud, resp.Expression)
		assert.Equal(t, hardware.ExpressionSad, hw.State().Expression)

		snap := state.Snapshot()
		require.NotEmpty(t, snap.Speech.Utterances)
		last := snap.Speech.Utterances[len(snap.Speech.Utterances)-1]
		require.Len(t, last.Segments, 3)
		assert.Equal(t, hardware.ExpressionSad, last.Segments[0].Expression)
		assert.Equal(t, hardware.ExpressionLaughing, last.Segments[1].Expression)
		assert.Equal(t, hardware.ExpressionProud, last.Segments[2].Expression)
		assert.Equal(t, hardware.ExpressionProud, last.Expression)
	})

	t.Run("shapes detected emotions per active character profile (TARS remaps love to playful)", func(t *testing.T) {
		_, err := state.ActivateCharacter("tars")
		require.NoError(t, err)

		loveProvider := stubProvider{reply: "I love this mission. Standard telemetry check."}
		tarsEngine := CreateEngine(loveProvider, tools.CreateDefaultRegistry(), hw, state)
		tarsEngine.SetEmotionDetector(emotion.CreateHeuristicDetector())

		resp, err := tarsEngine.Chat(context.Background(), ChatRequest{
			DeviceID: "admin-dashboard",
			Message:  "How do you feel about the mission",
		})
		require.NoError(t, err)
		assert.Equal(t, "TARS", resp.Character)
		// Second sentence is neutral, so TARS settles into his default "skeptical" baseline.
		assert.Equal(t, hardware.ExpressionSkeptical, resp.Expression)

		snap := state.Snapshot()
		require.NotEmpty(t, snap.Speech.Utterances)
		last := snap.Speech.Utterances[len(snap.Speech.Utterances)-1]
		require.Len(t, last.Segments, 2)
		assert.Equal(t, hardware.ExpressionPlayful, last.Segments[0].Expression)
		assert.Equal(t, hardware.ExpressionSkeptical, last.Segments[1].Expression)
	})
}

func TestEngineDevCommands(t *testing.T) {
	state := runtime.CreateState("local-mock")
	hw := hardware.CreateMockController("android-kiosk", hardware.Capabilities{Display: true, AudioOut: true})
	engine := CreateEngine(
		ai.CreateMockProvider("local-mock"),
		tools.CreateDefaultRegistry(),
		hw,
		state,
	)

	t.Run("changes active character via 'change to X' including punctuation and STT fuzzy spelling", func(t *testing.T) {
		var activatedIDs []string
		engine.SetCharacterActivator(func(_ context.Context, idOrSlug string) (runtime.CharacterConfig, error) {
			activatedIDs = append(activatedIDs, idOrSlug)
			return state.ActivateCharacter(idOrSlug)
		})

		cases := []struct {
			input        string
			expectedName string
			replyContain string
		}{
			{input: "change to tars", expectedName: "TARS", replyContain: "TARS online"},
			{input: "Change to Jarvis!", expectedName: "J.A.R.V.I.S.", replyContain: "Good day, sir"},
			{input: "please switch to rockie", expectedName: "Rocky", replyContain: "Amaze!"},
		}

		for _, tc := range cases {
			resp, err := engine.Chat(context.Background(), ChatRequest{
				DeviceID: "android-kiosk",
				Message:  tc.input,
			})
			require.NoError(t, err)
			assert.Equal(t, tc.expectedName, resp.Character)
			assert.Equal(t, tc.expectedName, state.Character().Name)
			assert.Equal(t, "command", resp.Provider)
			assert.Equal(t, []string{"dev_change_character"}, resp.ToolsUsed)
			assert.Contains(t, resp.Reply, tc.replyContain)
		}
		assert.Len(t, activatedIDs, len(cases))
	})

	t.Run("lists available characters when 'change to X' does not match", func(t *testing.T) {
		before := state.Character().Name
		resp, err := engine.Chat(context.Background(), ChatRequest{
			DeviceID: "android-kiosk",
			Message:  "change to unknownbot",
		})
		require.NoError(t, err)
		assert.Equal(t, before, state.Character().Name)
		assert.Equal(t, "command", resp.Provider)
		assert.Contains(t, resp.Reply, "Rocky")
		assert.Contains(t, resp.Reply, "TARS")
		assert.Contains(t, resp.Reply, "J.A.R.V.I.S.")
	})

	t.Run("plays character-specific demo paragraph on 'talk demo'", func(t *testing.T) {
		_, err := state.ActivateCharacter("rocky")
		require.NoError(t, err)

		rockyResp, err := engine.Chat(context.Background(), ChatRequest{
			DeviceID: "android-kiosk",
			Message:  "talk demo",
		})
		require.NoError(t, err)
		assert.Equal(t, "Rocky", rockyResp.Character)
		assert.Equal(t, "command", rockyResp.Provider)
		assert.Equal(t, []string{"dev_talk_demo"}, rockyResp.ToolsUsed)
		assert.Contains(t, rockyResp.Reply, "Amaze!")
		assert.Greater(t, len(rockyResp.Reply), 120)

		snap := state.Snapshot()
		require.NotEmpty(t, snap.Speech.Utterances)
		last := snap.Speech.Utterances[len(snap.Speech.Utterances)-1]
		assert.Equal(t, rockyResp.Reply, last.Text)
		assert.Greater(t, len(last.Segments), 2)

		_, err = state.ActivateCharacter("tars")
		require.NoError(t, err)
		tarsResp, err := engine.Chat(context.Background(), ChatRequest{
			DeviceID: "android-kiosk",
			Message:  "Please talk demo!",
		})
		require.NoError(t, err)
		assert.Equal(t, "TARS", tarsResp.Character)
		assert.Contains(t, tarsResp.Reply, "seventy-five percent")

		_, err = state.ActivateCharacter("jarvis")
		require.NoError(t, err)
		jarvisResp, err := engine.Chat(context.Background(), ChatRequest{
			DeviceID: "android-kiosk",
			Message:  "talk demo",
		})
		require.NoError(t, err)
		assert.Equal(t, "J.A.R.V.I.S.", jarvisResp.Character)
		assert.Contains(t, jarvisResp.Reply, "Good day, sir")
	})
}
