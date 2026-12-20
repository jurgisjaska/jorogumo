package assistant

import (
	"context"
	"testing"
	"time"

	"github.com/jurgisjaska/jorogumo/internal/ai"
	"github.com/jurgisjaska/jorogumo/internal/conversations"
	"github.com/jurgisjaska/jorogumo/internal/database/conversation"
	"github.com/jurgisjaska/jorogumo/internal/database/message"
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

type toolCallProvider struct {
	call         ai.ToolCall
	onToolOutput func(string)
}

func (p *toolCallProvider) Name() string { return "stub-tools" }

func (p *toolCallProvider) Generate(_ context.Context, req ai.Request) (ai.Response, error) {
	if len(req.Messages) > 0 && req.Messages[len(req.Messages)-1].Role == ai.RoleTool {
		out := req.Messages[len(req.Messages)-1].Content
		if p.onToolOutput != nil {
			p.onToolOutput(out)
		}
		return ai.Response{
			Content:    "Loaded info: " + out,
			Expression: hardware.ExpressionHappy,
			Provider:   p.Name(),
			Model:      req.Model,
		}, nil
	}
	return ai.Response{
		Expression: hardware.ExpressionThinking,
		ToolCalls:  []ai.ToolCall{p.call},
		Provider:   p.Name(),
		Model:      req.Model,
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

	t.Run("tool invocation executes character_info tool with arguments", func(t *testing.T) {
		charState := runtime.CreateState("gemini-2.5-flash")
		charReg := tools.CreateDefaultRegistry()
		charReg.Register(tools.CreateCharacterInfoTool(charState))

		var toolOutput string
		charProvider := &toolCallProvider{
			call: ai.ToolCall{
				ID:        "call-char-1",
				Name:      "character_info",
				Arguments: map[string]any{"character": "jarvis"},
			},
			onToolOutput: func(out string) {
				toolOutput = out
			},
		}
		charEngine := CreateEngine(charProvider, charReg, hw, charState)

		resp, err := charEngine.Chat(context.Background(), ChatRequest{
			DeviceID: "admin-dashboard",
			Message:  "Tell me about Jarvis.",
		})
		require.NoError(t, err)
		assert.Equal(t, []string{"character_info"}, resp.ToolsUsed)
		assert.Contains(t, toolOutput, "name=J.A.R.V.I.S.")
		assert.Contains(t, toolOutput, "slug=jarvis")
		assert.Contains(t, resp.Reply, "J.A.R.V.I.S.")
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

	t.Run("preserves multi-turn conversation history per character and resets on character switch", func(t *testing.T) {
		var capturedTurns [][]ai.Message
		recordingProvider := &captureProvider{
			reply: "Got it!",
			onGenerate: func(req ai.Request) {
				cp := append([]ai.Message(nil), req.Messages...)
				capturedTurns = append(capturedTurns, cp)
			},
		}
		histState := runtime.CreateState("gemini-2.5-flash")
		histEngine := CreateEngine(recordingProvider, tools.CreateDefaultRegistry(), hw, histState)

		_, err := histEngine.Chat(context.Background(), ChatRequest{Message: "My name is Jurgis"})
		require.NoError(t, err)
		_, err = histEngine.Chat(context.Background(), ChatRequest{Message: "What is my name?"})
		require.NoError(t, err)

		require.Len(t, capturedTurns, 2)
		require.Len(t, capturedTurns[0], 1)
		require.Len(t, capturedTurns[1], 3)
		assert.Equal(t, "My name is Jurgis", capturedTurns[1][0].Content)
		assert.Equal(t, "Got it!", capturedTurns[1][1].Content)
		assert.Equal(t, "What is my name?", capturedTurns[1][2].Content)

		// Switching character starts a clean conversation thread.
		_, err = histState.ActivateCharacter("tars")
		require.NoError(t, err)
		_, err = histEngine.Chat(context.Background(), ChatRequest{Message: "Status report"})
		require.NoError(t, err)

		require.Len(t, capturedTurns, 3)
		require.Len(t, capturedTurns[2], 1)
		assert.Equal(t, "Status report", capturedTurns[2][0].Content)
	})
}

type captureProvider struct {
	reply      string
	onGenerate func(req ai.Request)
}

func (p *captureProvider) Name() string { return "capture" }

func (p *captureProvider) Generate(_ context.Context, req ai.Request) (ai.Response, error) {
	if p.onGenerate != nil {
		p.onGenerate(req)
	}
	return ai.Response{
		Content:  p.reply,
		Provider: p.Name(),
		Model:    req.Model,
	}, nil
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
			{input: "switch to Taurus", expectedName: "TARS", replyContain: "TARS online"},
			{input: "Hey Taurus, switch to Rocky please", expectedName: "Rocky", replyContain: "Amaze!"},
			{input: "Hey Rocky, switch back to Torres now", expectedName: "TARS", replyContain: "TARS online"},
			{input: "switch voice to jarvus please", expectedName: "J.A.R.V.I.S.", replyContain: "Good day, sir"},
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
		assert.Equal(t, 0, last.PromptChars, "instant commands should not report LLM prompt_chars")
		assert.Greater(t, len(last.Segments), 2)

		// Updating the character's demo setting updates play_demo immediately without being leaked to LLM system prompts.
		customDemo := "Custom Rocky demo line from character settings."
		_, err = state.UpdateLibraryCharacter("rocky", runtime.CharacterConfig{
			Prompts: map[string]string{"demo": customDemo},
		})
		require.NoError(t, err)
		customResp, err := engine.Chat(context.Background(), ChatRequest{
			DeviceID: "android-kiosk",
			Message:  "play demo",
		})
		require.NoError(t, err)
		assert.Equal(t, customDemo, customResp.Reply)
		assert.NotContains(t, buildSystemPrompt(state.Character()), customDemo)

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

	t.Run("detects question endings for follow-up listening and ends conversation on 'stop'", func(t *testing.T) {
		assert.True(t, EndsWithQuestion("What are we building today, question?"))
		assert.True(t, EndsWithQuestion(`Did you say "ready?"`))
		assert.False(t, EndsWithQuestion("All systems nominal."))

		var seenTurns [][]ai.Message
		qProvider := &captureProvider{
			reply: "Would you like me to check the system?",
			onGenerate: func(req ai.Request) {
				seenTurns = append(seenTurns, append([]ai.Message(nil), req.Messages...))
			},
		}
		convState := runtime.CreateState("gemini-3.5-flash-lite")
		convEngine := CreateEngine(qProvider, tools.CreateDefaultRegistry(), hw, convState)

		first, err := convEngine.Chat(context.Background(), ChatRequest{
			DeviceID: "android-kiosk",
			Message:  "Hello Rocky",
		})
		require.NoError(t, err)
		assert.True(t, first.ExpectFollowUp)

		snap := convState.Snapshot()
		require.NotEmpty(t, snap.Speech.Utterances)
		lastUtt := snap.Speech.Utterances[len(snap.Speech.Utterances)-1]
		assert.True(t, lastUtt.ExpectFollowUp)
		beforeSpeechID := snap.Speech.LatestID

		stopResp, err := convEngine.Chat(context.Background(), ChatRequest{
			DeviceID: "android-kiosk",
			Message:  "Stop.",
		})
		require.NoError(t, err)
		assert.Equal(t, "command", stopResp.Provider)
		assert.Equal(t, []string{"dev_stop_conversation"}, stopResp.ToolsUsed)
		assert.Empty(t, stopResp.Reply)
		assert.Equal(t, hardware.ExpressionIdle, stopResp.Expression)
		assert.False(t, stopResp.ExpectFollowUp)
		assert.Equal(t, beforeSpeechID, convState.Snapshot().Speech.LatestID)

		// History was cleared by "stop", so the next turn starts fresh.
		_, err = convEngine.Chat(context.Background(), ChatRequest{
			DeviceID: "android-kiosk",
			Message:  "New topic",
		})
		require.NoError(t, err)
		require.Len(t, seenTurns, 2)
		assert.Len(t, seenTurns[1], 1)
		assert.Equal(t, "New topic", seenTurns[1][0].Content)
	})

	t.Run("persists conversation turns and restores context + interactions after restart", func(t *testing.T) {
		convRepo := &memConvRepo{items: make(map[uint64]conversation.Conversation)}
		msgRepo := &memMsgRepo{items: make(map[uint64]message.Messages)}
		convSvc := conversations.CreateService(convRepo, msgRepo)

		state1 := runtime.CreateState("gemini-3.5-flash-lite")
		eng1 := CreateEngine(stubProvider{reply: "Nice to meet you, Jurgis!"}, tools.CreateDefaultRegistry(), hw, state1)
		eng1.SetConversationService(convSvc)

		_, err := eng1.Chat(context.Background(), ChatRequest{
			DeviceID: "android-kiosk-1",
			Message:  "Remember my name is Jurgis",
		})
		require.NoError(t, err)

		// Simulate full Brain restart with fresh runtime.State and fresh Engine.
		var restartedMessages []ai.Message
		state2 := runtime.CreateState("gemini-3.5-flash-lite")
		eng2 := CreateEngine(&captureProvider{
			reply: "Your name is Jurgis!",
			onGenerate: func(req ai.Request) {
				restartedMessages = append([]ai.Message(nil), req.Messages...)
			},
		}, tools.CreateDefaultRegistry(), hw, state2)
		eng2.SetConversationService(convSvc)
		require.NoError(t, eng2.BootstrapHistory())

		// Admin Assistant Log is hydrated immediately on startup.
		require.Len(t, state2.Snapshot().Interactions, 1)
		assert.Equal(t, "Remember my name is Jurgis", state2.Snapshot().Interactions[0].UserInput)
		assert.Equal(t, runtime.StarterRockyID, state2.Snapshot().Interactions[0].CharacterID)
		assert.Equal(t, "Rocky", state2.Snapshot().Interactions[0].CharacterName)

		// Next turn receives the persisted history from before the restart.
		_, err = eng2.Chat(context.Background(), ChatRequest{
			DeviceID: "android-kiosk-1",
			Message:  "What is my name?",
		})
		require.NoError(t, err)
		require.Len(t, restartedMessages, 3)
		assert.Equal(t, "Remember my name is Jurgis", restartedMessages[0].Content)
		assert.Equal(t, "Nice to meet you, Jurgis!", restartedMessages[1].Content)
		assert.Equal(t, "What is my name?", restartedMessages[2].Content)
	})

	t.Run("preserves responding character name in assistant logs across switches and restarts", func(t *testing.T) {
		convRepo := &memConvRepo{items: make(map[uint64]conversation.Conversation)}
		msgRepo := &memMsgRepo{items: make(map[uint64]message.Messages)}
		convSvc := conversations.CreateService(convRepo, msgRepo)

		state1 := runtime.CreateState("gemini-3.5-flash-lite")
		_, err := state1.ActivateCharacter("jarvis")
		require.NoError(t, err)

		eng1 := CreateEngine(stubProvider{reply: "At your service, sir."}, tools.CreateDefaultRegistry(), hw, state1)
		eng1.SetConversationService(convSvc)

		_, err = eng1.Chat(context.Background(), ChatRequest{
			DeviceID: "android-kiosk-1",
			Message:  "Good morning Jarvis",
		})
		require.NoError(t, err)

		// Switch active character back to Rocky.
		_, err = state1.ActivateCharacter("rocky")
		require.NoError(t, err)

		// Live Assistant Log must still attribute the earlier reply to J.A.R.V.I.S.
		liveLogs := state1.Snapshot().Interactions
		require.Len(t, liveLogs, 1)
		assert.Equal(t, runtime.StarterJarvisID, liveLogs[0].CharacterID)
		assert.Equal(t, "J.A.R.V.I.S.", liveLogs[0].CharacterName)

		// Simulated restart where Rocky is active by default still hydrates J.A.R.V.I.S. on that log entry.
		state2 := runtime.CreateState("gemini-3.5-flash-lite")
		eng2 := CreateEngine(stubProvider{reply: "Amaze!"}, tools.CreateDefaultRegistry(), hw, state2)
		eng2.SetConversationService(convSvc)
		require.NoError(t, eng2.BootstrapHistory())

		restartedLogs := state2.Snapshot().Interactions
		require.Len(t, restartedLogs, 1)
		assert.Equal(t, "Rocky", state2.Character().Name)
		assert.Equal(t, runtime.StarterJarvisID, restartedLogs[0].CharacterID)
		assert.Equal(t, "J.A.R.V.I.S.", restartedLogs[0].CharacterName)
	})

	t.Run("injects Lithuanian family context and movie dynamics into system prompt per character", func(t *testing.T) {
		st := runtime.CreateState("local-mock")

		rockyPrompt := buildSystemPrompt(st.Character())
		assert.Contains(t, rockyPrompt, "Jurgis")
		assert.Contains(t, rockyPrompt, "Danutė")
		assert.Contains(t, rockyPrompt, "Ema")
		assert.Contains(t, rockyPrompt, "Project Hail Mary")
		assert.Contains(t, rockyPrompt, "Small human Ema")

		jarvis, err := st.ActivateCharacter("jarvis")
		require.NoError(t, err)
		jarvisPrompt := buildSystemPrompt(jarvis)
		assert.Contains(t, jarvisPrompt, "Jurgis")
		assert.Contains(t, jarvisPrompt, "Danutė")
		assert.Contains(t, jarvisPrompt, "Miss Ema")
		assert.Contains(t, jarvisPrompt, "Pepper Potts")

		tars, err := st.ActivateCharacter("tars")
		require.NoError(t, err)
		tarsPrompt := buildSystemPrompt(tars)
		assert.Contains(t, tarsPrompt, "Jurgis")
		assert.Contains(t, tarsPrompt, "Danutė")
		assert.Contains(t, tarsPrompt, "Ema")
		assert.Contains(t, tarsPrompt, "Interstellar")
	})
}

type memConvRepo struct {
	items  map[uint64]conversation.Conversation
	order  []uint64
	nextID uint64
}

func (r *memConvRepo) Find(id uint64) (*conversation.Conversation, error) {
	c, ok := r.items[id]
	if !ok || c.DeletedAt != nil {
		return nil, conversations.ErrConversationNotFound
	}
	return &c, nil
}

func (r *memConvRepo) FindLatestByCharacterID(characterID uint64) (*conversation.Conversation, error) {
	for i := len(r.order) - 1; i >= 0; i-- {
		c := r.items[r.order[i]]
		if c.DeletedAt == nil && c.CharacterID == characterID {
			return &c, nil
		}
	}
	return nil, nil
}

func (r *memConvRepo) FindMany(limit int) (conversation.Conversations, error) {
	out := make(conversation.Conversations, 0, len(r.order))
	for i := len(r.order) - 1; i >= 0; i-- {
		c := r.items[r.order[i]]
		if c.DeletedAt == nil {
			out = append(out, c)
			if limit > 0 && len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

func (r *memConvRepo) FindManyByCharacterID(characterID uint64, limit int) (conversation.Conversations, error) {
	all, _ := r.FindMany(0)
	out := make(conversation.Conversations, 0, len(all))
	for _, c := range all {
		if c.CharacterID == characterID {
			out = append(out, c)
			if limit > 0 && len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

func (r *memConvRepo) Create(entity *conversation.Conversation) error {
	if entity.ID == 0 {
		r.nextID++
		entity.ID = r.nextID
	} else if entity.ID > r.nextID {
		r.nextID = entity.ID
	}
	r.items[entity.ID] = *entity
	r.order = append(r.order, entity.ID)
	return nil
}

func (r *memConvRepo) Update(entity *conversation.Conversation) error {
	r.items[entity.ID] = *entity
	return nil
}

func (r *memConvRepo) Touch(id uint64) error {
	if c, ok := r.items[id]; ok {
		now := time.Now().UTC()
		c.UpdatedAt = &now
		r.items[id] = c
	}
	return nil
}

func (r *memConvRepo) End(id uint64, endedAt time.Time, deviceLabel, userInput string) error {
	if c, ok := r.items[id]; ok {
		c.EndedAt = &endedAt
		if userInput != "" {
			c.EndedByInput = &userInput
		}
		if deviceLabel != "" {
			c.EndedDeviceLabel = &deviceLabel
		}
		c.UpdatedAt = &endedAt
		r.items[id] = c
	}
	return nil
}

func (r *memConvRepo) Delete(id uint64) error {
	if c, ok := r.items[id]; ok {
		now := time.Now().UTC()
		c.DeletedAt = &now
		r.items[id] = c
	}
	return nil
}

type memMsgRepo struct {
	items  map[uint64]message.Messages
	nextID uint64
}

func (r *memMsgRepo) Find(id uint64) (*message.Message, error) {
	return nil, conversations.ErrConversationNotFound
}

func (r *memMsgRepo) FindManyByConversationID(conversationID uint64, limit int) (message.Messages, error) {
	list := append(message.Messages(nil), r.items[conversationID]...)
	if limit > 0 && len(list) > limit {
		list = list[:limit]
	}
	return list, nil
}

func (r *memMsgRepo) FindRecentByConversationID(conversationID uint64, limit int) (message.Messages, error) {
	list := append(message.Messages(nil), r.items[conversationID]...)
	if limit > 0 && len(list) > limit {
		list = list[len(list)-limit:]
	}
	return list, nil
}

func (r *memMsgRepo) Create(entity *message.Message) error {
	if entity.ID == 0 {
		r.nextID++
		entity.ID = r.nextID
	} else if entity.ID > r.nextID {
		r.nextID = entity.ID
	}
	r.items[entity.ConversationID] = append(r.items[entity.ConversationID], *entity)
	return nil
}

func (r *memMsgRepo) Update(entity *message.Message) error {
	return nil
}
