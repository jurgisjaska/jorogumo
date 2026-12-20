package assistant

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/jurgisjaska/jorogumo/internal/ai"
	"github.com/jurgisjaska/jorogumo/internal/commands"
	"github.com/jurgisjaska/jorogumo/internal/conversations"
	"github.com/jurgisjaska/jorogumo/internal/emotion"
	"github.com/jurgisjaska/jorogumo/internal/hardware"
	"github.com/jurgisjaska/jorogumo/internal/runtime"
	"github.com/jurgisjaska/jorogumo/internal/tools"
	"github.com/jurgisjaska/jorogumo/internal/tts"
)

const (
	maxToolRounds   = 3
	maxHistoryTurns = 10
)

type (
	// ChatRequest represents an incoming user prompt from a device or the admin dashboard.
	ChatRequest struct {
		DeviceID          string  `json:"device_id,omitempty"`
		TargetDeviceID    string  `json:"target_device_id,omitempty"`
		SpeakerID         string  `json:"speaker_id,omitempty"`
		SpeakerName       string  `json:"speaker_name,omitempty"`
		SpeakerConfidence float64 `json:"speaker_confidence,omitempty"`
		Message           string  `json:"message" validate:"required"`
	}

	// ChatResponse represents the assistant's reply, active expression, and any executed tools.
	ChatResponse struct {
		Character         string   `json:"character"`
		SpeakerName       string   `json:"speaker_name,omitempty"`
		SpeakerConfidence float64  `json:"speaker_confidence,omitempty"`
		Reply             string   `json:"reply"`
		Expression        string   `json:"expression"`
		ToolsUsed         []string `json:"tools_used,omitempty"`
		Provider          string   `json:"provider"`
		Model             string   `json:"model"`
		LatencyMs         int64    `json:"latency_ms"`
		ExpectFollowUp    bool     `json:"expect_follow_up,omitempty"`
	}

	// CharacterActivator activates a library character by ID or slug without speaking a duplicate greeting.
	CharacterActivator func(ctx context.Context, idOrSlug string) (runtime.CharacterConfig, error)

	// Engine coordinates live character configuration, AI generation, computer tools, and robot hardware.
	Engine struct {
		provider           ai.Provider
		tools              *tools.Registry
		commands           *commands.Registry
		hardware           hardware.Controller
		state              *runtime.State
		emotionDetector    emotion.Detector
		ttsService         *tts.Service
		characterActivator CharacterActivator
		conversations      *conversations.Service

		historyMu            sync.Mutex
		historyCharID        string
		activeConversationID string
		history              []ai.Message
	}
)

// CreateEngine builds a new assistant Engine.
func CreateEngine(provider ai.Provider, registry *tools.Registry, controller hardware.Controller, state *runtime.State) *Engine {
	return &Engine{
		provider: provider,
		tools:    registry,
		commands: commands.CreateDefaultRegistry(),
		hardware: controller,
		state:    state,
	}
}

// SetCommandRegistry attaches an admin-manageable instant command Registry.
func (e *Engine) SetCommandRegistry(registry *commands.Registry) {
	if registry != nil {
		e.commands = registry
	}
}

// SetEmotionDetector configures an automatic text emotion classifier used when a reply does not specify an emotion.
func (e *Engine) SetEmotionDetector(detector emotion.Detector) {
	e.emotionDetector = detector
}

// SetTTSService configures an optional Brain neural TTS service used when a character selects the "tts" voice engine.
func (e *Engine) SetTTSService(service *tts.Service) {
	e.ttsService = service
}

// SetCharacterActivator attaches a persistence-aware character switch callback (e.g. characters.Service.Activate).
func (e *Engine) SetCharacterActivator(activator CharacterActivator) {
	e.characterActivator = activator
}

// SetConversationService attaches an optional MariaDB-backed conversation persistence service.
func (e *Engine) SetConversationService(service *conversations.Service) {
	e.conversations = service
}

// BootstrapHistory restores recent interaction history into runtime.State and hydrates
// the active character's ongoing conversation context from the database if available.
func (e *Engine) BootstrapHistory() error {
	if e.conversations == nil || !e.conversations.Enabled() {
		return nil
	}

	if interactions, err := e.conversations.LoadRecentInteractions(50); err != nil {
		return err
	} else if len(interactions) > 0 && e.state != nil {
		e.state.LoadInteractions(interactions)
	}

	if speechHistory, err := e.conversations.LoadSpeechHistory(25); err != nil {
		slog.Warn("failed loading persisted speech history", "error", err)
	} else if len(speechHistory) > 0 && e.state != nil {
		e.state.LoadSpeechHistory(speechHistory)
	}

	if e.state != nil {
		active := e.state.Character()
		if active.ID != "" {
			convID, history, err := e.conversations.ActiveConversation(active.ID, maxHistoryTurns)
			if err != nil {
				return err
			}
			e.historyMu.Lock()
			e.historyCharID = active.ID
			e.activeConversationID = convID
			e.history = history
			e.historyMu.Unlock()
		}
	}
	return nil
}

// EmotionProfileForCharacter builds an emotion.Profile from a character's emotion settings and resting baseline.
func EmotionProfileForCharacter(cfg runtime.CharacterConfig) emotion.Profile {
	em := cfg.Emotion
	if em == nil {
		em = runtime.DefaultEmotionConfig()
	}
	return emotion.Profile{
		Enabled:           em.Enabled,
		Expressiveness:    em.Expressiveness,
		DefaultExpression: cfg.DefaultExpression,
		NeutralToDefault:  em.NeutralToDefault,
		Remap:             em.Remap,
	}
}

// DetectEmotion classifies text into a supported Jorogumo expression shaped by the active character's emotion profile.
func (e *Engine) DetectEmotion(ctx context.Context, text string) emotion.Result {
	var raw emotion.Result
	if e != nil && e.emotionDetector != nil {
		raw = e.emotionDetector.Detect(ctx, text)
	} else {
		raw = emotion.DetectHeuristic(text)
	}
	if e != nil && e.state != nil {
		return emotion.ApplyProfile(raw, EmotionProfileForCharacter(e.state.Character()))
	}
	return raw
}

// DetectSpeechSegments splits text into natural spoken segments and detects an expression for each one
// using the active character's emotion profile.
func (e *Engine) DetectSpeechSegments(ctx context.Context, text string) ([]runtime.SpeechSegment, emotion.Result) {
	var cfg runtime.CharacterConfig
	if e != nil && e.state != nil {
		cfg = e.state.Character()
	}
	return e.DetectSpeechSegmentsForCharacter(ctx, text, cfg)
}

// DetectSpeechSegmentsForCharacter splits text into spoken segments and classifies each one
// through the specified character's emotion profile.
func (e *Engine) DetectSpeechSegmentsForCharacter(ctx context.Context, text string, cfg runtime.CharacterConfig) ([]runtime.SpeechSegment, emotion.Result) {
	var detector emotion.Detector
	if e != nil {
		detector = e.emotionDetector
	}
	profile := EmotionProfileForCharacter(cfg)
	detected, finalResult := emotion.DetectSegmentsWithProfile(ctx, detector, text, profile)
	segments := make([]runtime.SpeechSegment, 0, len(detected))
	for _, seg := range detected {
		segments = append(segments, runtime.SpeechSegment{
			Text:       seg.Text,
			Expression: seg.Result.Expression,
		})
	}
	return segments, finalResult
}

// Chat executes a conversational turn using the latest live character/prompt config, running tools if requested.
func (e *Engine) Chat(ctx context.Context, req ChatRequest) (ChatResponse, error) {
	start := time.Now()
	cfg := e.state.Character()

	speakerID := strings.TrimSpace(req.SpeakerID)
	speakerName := strings.TrimSpace(req.SpeakerName)
	speakerConf := req.SpeakerConfidence
	if speakerName != "" && e.state != nil {
		e.state.SetActiveSpeaker(&runtime.ActiveSpeaker{
			MemberID:   speakerID,
			Name:       speakerName,
			Confidence: speakerConf,
			DetectedAt: time.Now().UTC(),
		})
	}

	var resp ai.Response
	var toolsUsed []string
	var expectFollowUpOverride *bool
	isEndSession := false
	promptChars := 0

	if cmdRes, handled := e.tryHandleDevCommand(ctx, req.Message); handled {
		cfg = cmdRes.Character
		expectFollowUpOverride = cmdRes.ExpectFollowUp
		isEndSession = cmdRes.EndSession
		if isEndSession {
			e.closePersistedConversation(cfg.ID, req.DeviceID, req.Message)
		}
		resp = ai.Response{
			Content:    cmdRes.Reply,
			Expression: cmdRes.Expression,
			Provider:   devCommandProvider,
			Model:      devCommandModel,
		}
		if cmdRes.ToolName != "" {
			toolsUsed = []string{cmdRes.ToolName}
		}
	} else {
		_ = e.setExpression(ctx, hardware.ExpressionThinking)

		systemPrompt := buildSystemPromptForSpeaker(cfg, speakerName, speakerConf)
		promptChars = len(systemPrompt)
		messages := e.buildMessages(cfg.ID, req.Message)

		var toolDefs []ai.ToolDefinition
		if e.tools != nil {
			toolDefs = e.tools.Definitions()
		}

		for round := 0; round < maxToolRounds; round++ {
			var err error
			resp, err = e.provider.Generate(ctx, ai.Request{
				Provider:     cfg.ModelProvider,
				Model:        cfg.Model,
				SystemPrompt: systemPrompt,
				Temperature:  cfg.Temperature,
				Messages:     messages,
				Tools:        toolDefs,
			})
			if err != nil {
				_ = e.setExpression(ctx, hardware.ExpressionSad)
				e.state.RecordInteraction(runtime.InteractionLog{
					Timestamp:         time.Now().UTC(),
					CharacterID:       cfg.ID,
					CharacterName:     cfg.Name,
					SpeakerID:         speakerID,
					SpeakerName:       speakerName,
					SpeakerConfidence: speakerConf,
					DeviceID:          req.DeviceID,
					UserInput:         req.Message,
					Response:          fmt.Sprintf("[error] %v", err),
					Expression:        hardware.ExpressionSad,
					ToolsUsed:         toolsUsed,
					PromptChars:       len(systemPrompt),
					Provider:          cfg.ModelProvider,
					Model:             cfg.Model,
					LatencyMs:         time.Since(start).Milliseconds(),
				})
				return ChatResponse{}, err
			}

			if len(resp.ToolCalls) == 0 || e.tools == nil {
				break
			}

			messages = append(messages, ai.Message{
				Role:      ai.RoleAssistant,
				Content:   resp.Content,
				ToolCalls: resp.ToolCalls,
			})

			for _, call := range resp.ToolCalls {
				toolsUsed = append(toolsUsed, call.Name)
				output, toolErr := e.tools.Execute(ctx, call.Name, call.Arguments)
				if toolErr != nil {
					output = fmt.Sprintf("error: %v", toolErr)
				}
				messages = append(messages, ai.Message{
					Role:       ai.RoleTool,
					ToolCallID: call.ID,
					ToolName:   call.Name,
					Content:    output,
				})
			}
		}

		if strings.TrimSpace(resp.Content) != "" {
			e.appendHistory(cfg.ID, req.Message, resp.Content)
		}
	}

	profile := EmotionProfileForCharacter(cfg)
	expression := hardware.ExpressionSpeaking
	rawExpr := strings.TrimSpace(resp.Expression)
	if isEndSession {
		expression = hardware.ExpressionIdle
	} else if rawExpr != "" {
		expression = hardware.NormalizeExpression(rawExpr)
		if expression != hardware.ExpressionSpeaking {
			shaped := emotion.ApplyProfile(emotion.Result{
				Expression: expression,
				Label:      expression,
				Score:      0.65,
				Source:     emotion.SourceHeuristic,
			}, profile)
			expression = shaped.Expression
		}
	}

	var speechSegments []runtime.SpeechSegment
	if strings.TrimSpace(resp.Content) != "" &&
		(e.emotionDetector != nil || resp.Provider == devCommandProvider) &&
		(rawExpr == "" || expression == hardware.ExpressionSpeaking || len(emotion.SplitSegments(resp.Content)) > 1) {
		segments, finalResult := e.DetectSpeechSegmentsForCharacter(ctx, resp.Content, cfg)
		speechSegments = segments
		if finalResult.Expression != "" {
			expression = hardware.NormalizeExpression(finalResult.Expression)
		}
	} else if !profile.Enabled {
		expression = profile.BaselineExpression()
	}

	expectFollowUp := EndsWithQuestion(resp.Content)
	if expectFollowUpOverride != nil {
		expectFollowUp = *expectFollowUpOverride
	}

	initialExpr := expression
	if len(speechSegments) > 0 && speechSegments[0].Expression != "" {
		initialExpr = speechSegments[0].Expression
	}
	latencyMs := time.Since(start).Milliseconds()

	_ = e.setExpression(ctx, initialExpr)
	if strings.TrimSpace(resp.Content) != "" {
		if e.hardware != nil {
			_ = e.hardware.Speak(ctx, resp.Content)
		}
		if cfg.Voice == nil || cfg.Voice.Enabled {
			utterance := runtime.SpeechUtterance{
				Text:           resp.Content,
				Expression:     expression,
				Segments:       speechSegments,
				Source:         "assistant",
				DeviceID:       req.DeviceID,
				TargetDeviceID: req.TargetDeviceID,
				Heard:          strings.TrimSpace(req.Message),
				PromptChars:    promptChars,
				Provider:       resp.Provider,
				Model:          resp.Model,
				LatencyMs:      latencyMs,
				Interrupt:      true,
				ExpectFollowUp: expectFollowUp,
			}
			tts.AttachUtteranceAudio(ctx, e.ttsService, &utterance, cfg.Voice, cfg.Emotion, "/admin/tts/audio")
			e.state.EnqueueSpeech(utterance)
		}
	}

	loggedResponse := resp.Content
	if isEndSession && strings.TrimSpace(loggedResponse) == "" {
		loggedResponse = "(conversation ended)"
	}

	now := time.Now().UTC()
	if !isEndSession && strings.TrimSpace(resp.Content) != "" {
		e.persistTurn(cfg.ID, conversations.TurnRecord{
			DeviceID:    req.DeviceID,
			UserInput:   req.Message,
			Response:    resp.Content,
			Expression:  expression,
			Provider:    resp.Provider,
			Model:       resp.Model,
			ToolsUsed:   toolsUsed,
			LatencyMs:   latencyMs,
			PromptChars: promptChars,
			Timestamp:   now,
		})
	}

	e.state.RecordInteraction(runtime.InteractionLog{
		Timestamp:         now,
		CharacterID:       cfg.ID,
		CharacterName:     cfg.Name,
		SpeakerID:         speakerID,
		SpeakerName:       speakerName,
		SpeakerConfidence: speakerConf,
		DeviceID:          req.DeviceID,
		UserInput:         req.Message,
		Response:          loggedResponse,
		Expression:        expression,
		ToolsUsed:         toolsUsed,
		PromptChars:       promptChars,
		Provider:          resp.Provider,
		Model:             resp.Model,
		LatencyMs:         latencyMs,
	})

	return ChatResponse{
		Character:         cfg.Name,
		SpeakerName:       speakerName,
		SpeakerConfidence: speakerConf,
		Reply:             resp.Content,
		Expression:        expression,
		ToolsUsed:         toolsUsed,
		Provider:          resp.Provider,
		Model:             resp.Model,
		LatencyMs:         latencyMs,
		ExpectFollowUp:    expectFollowUp,
	}, nil
}

func (e *Engine) setExpression(ctx context.Context, expression string) error {
	e.state.SetExpression(expression)
	if e.hardware != nil {
		return e.hardware.SetExpression(ctx, expression)
	}
	return nil
}

// ClearHistory resets the short-term conversational memory buffer.
func (e *Engine) ClearHistory() {
	e.historyMu.Lock()
	defer e.historyMu.Unlock()
	e.history = nil
	e.activeConversationID = ""
	e.historyCharID = ""
}

// ClearHistoryIfConversation resets in-memory history if it belongs to the deleted conversationID.
func (e *Engine) ClearHistoryIfConversation(conversationID string) {
	trimmed := strings.TrimSpace(conversationID)
	if trimmed == "" {
		return
	}
	e.historyMu.Lock()
	defer e.historyMu.Unlock()
	if e.activeConversationID == trimmed {
		e.history = nil
		e.activeConversationID = ""
	}
}

// EndConversation stops any active speech, clears short-term memory, closes the persisted conversation,
// returns the face to idle, and records the end-of-conversation event in the interaction log.
func (e *Engine) EndConversation(ctx context.Context, deviceID, userInput string) {
	active := e.state.Character()
	e.closePersistedConversation(active.ID, deviceID, userInput)
	e.state.StopSpeech()
	_ = e.setExpression(ctx, hardware.ExpressionIdle)

	heard := strings.TrimSpace(userInput)
	if heard == "" {
		heard = "stop"
	}
	e.state.RecordInteraction(runtime.InteractionLog{
		Timestamp:     time.Now().UTC(),
		CharacterID:   active.ID,
		CharacterName: active.Name,
		DeviceID:      strings.TrimSpace(deviceID),
		UserInput:     heard,
		Response:      "(conversation ended)",
		Expression:    hardware.ExpressionIdle,
		ToolsUsed:     []string{"dev_stop_conversation"},
		Provider:      devCommandProvider,
		Model:         devCommandModel,
	})
}

func (e *Engine) closePersistedConversation(characterID, deviceID, userInput string) {
	e.historyMu.Lock()
	convID := ""
	if e.historyCharID == characterID || characterID == "" {
		convID = e.activeConversationID
	}
	e.history = nil
	e.activeConversationID = ""
	e.historyCharID = characterID
	e.historyMu.Unlock()

	if e.conversations != nil && e.conversations.Enabled() {
		if err := e.conversations.EndConversation(characterID, convID, deviceID, userInput); err != nil {
			slog.Warn("failed persisting conversation end marker", "character_id", characterID, "error", err)
		}
	}
}

func (e *Engine) persistTurn(characterID string, turn conversations.TurnRecord) {
	if e.conversations == nil || !e.conversations.Enabled() {
		return
	}

	e.historyMu.Lock()
	convID := ""
	if e.historyCharID == characterID {
		convID = e.activeConversationID
	}
	e.historyMu.Unlock()

	savedConvID, err := e.conversations.RecordTurn(characterID, convID, turn)
	if err != nil {
		slog.Warn("failed persisting conversation turn to database", "character_id", characterID, "error", err)
		return
	}

	if savedConvID != "" {
		e.historyMu.Lock()
		if e.historyCharID == "" || e.historyCharID == characterID {
			e.historyCharID = characterID
			e.activeConversationID = savedConvID
		}
		e.historyMu.Unlock()
	}
}

func (e *Engine) buildMessages(characterID, userMessage string) []ai.Message {
	e.historyMu.Lock()
	needsLoad := characterID != "" && e.historyCharID != characterID
	if needsLoad {
		e.history = nil
		e.activeConversationID = ""
		e.historyCharID = characterID
	}
	e.historyMu.Unlock()

	if needsLoad && e.conversations != nil && e.conversations.Enabled() {
		convID, loaded, err := e.conversations.ActiveConversation(characterID, maxHistoryTurns)
		if err != nil {
			slog.Warn("failed loading persisted conversation history", "character_id", characterID, "error", err)
		} else {
			e.historyMu.Lock()
			if e.historyCharID == characterID && len(e.history) == 0 {
				e.activeConversationID = convID
				e.history = loaded
			}
			e.historyMu.Unlock()
		}
	}

	e.historyMu.Lock()
	defer e.historyMu.Unlock()

	messages := make([]ai.Message, 0, len(e.history)+1)
	messages = append(messages, e.history...)
	messages = append(messages, ai.Message{
		Role:    ai.RoleUser,
		Content: userMessage,
	})
	return messages
}

func (e *Engine) appendHistory(characterID, userMessage, assistantReply string) {
	e.historyMu.Lock()
	defer e.historyMu.Unlock()

	if characterID != "" && e.historyCharID != characterID {
		e.history = nil
		e.activeConversationID = ""
		e.historyCharID = characterID
	}

	e.history = append(e.history,
		ai.Message{Role: ai.RoleUser, Content: userMessage},
		ai.Message{Role: ai.RoleAssistant, Content: assistantReply},
	)

	maxMessages := maxHistoryTurns * 2
	if len(e.history) > maxMessages {
		e.history = append([]ai.Message(nil), e.history[len(e.history)-maxMessages:]...)
	}
}

func buildSystemPrompt(cfg runtime.CharacterConfig) string {
	return buildSystemPromptForSpeaker(cfg, "", 0)
}

func buildSystemPromptForSpeaker(cfg runtime.CharacterConfig, speakerName string, speakerConfidence float64) string {
	var b strings.Builder
	b.WriteString(cfg.SystemPrompt)

	if cfg.Persona != "" {
		b.WriteString("\n\nPersona: ")
		b.WriteString(cfg.Persona)
	}

	if len(cfg.Prompts) > 0 {
		for k, v := range cfg.Prompts {
			if strings.EqualFold(strings.TrimSpace(k), "demo") || strings.TrimSpace(v) == "" {
				continue
			}
			b.WriteString("\n[")
			b.WriteString(k)
			b.WriteString("]: ")
			b.WriteString(v)
		}
	}

	if householdBlock := buildHouseholdPrompt(cfg, speakerName, speakerConfidence); householdBlock != "" {
		b.WriteString("\n\n")
		b.WriteString(householdBlock)
	}

	b.WriteString("\n\nVoice output rules: Your reply is spoken aloud via text-to-speech on a robot companion. Respond in plain, natural spoken prose without markdown formatting, asterisks, stage directions, bullet lists, or code blocks.")

	return b.String()
}

func buildHouseholdPrompt(cfg runtime.CharacterConfig, speakerName string, speakerConfidence float64) string {
	members := runtime.LiveHousehold()
	if len(members) == 0 {
		return ""
	}

	var b strings.Builder
	b.WriteString("Household & family (Lithuanian names — recognize these people naturally, including common English speech-to-text mishearings):")
	for _, m := range members {
		b.WriteString("\n- ")
		b.WriteString(m.Name)
		if m.Role != "" {
			b.WriteString(": ")
			b.WriteString(m.Role)
		}
		if m.Pronunciation != "" {
			b.WriteString(" (pronounced \"")
			b.WriteString(m.Pronunciation)
			b.WriteString("\"")
			if len(m.STTAliases) > 0 {
				b.WriteString("; STT may transcribe as ")
				b.WriteString(strings.Join(m.STTAliases, ", "))
			}
			b.WriteString(")")
		}
		if m.MovieNotes != "" {
			b.WriteString(" — ")
			b.WriteString(m.MovieNotes)
		}
		b.WriteString(".")
	}

	if trimmed := strings.TrimSpace(speakerName); trimmed != "" {
		b.WriteString("\nCurrent speaker automatically detected by voiceprint: ")
		b.WriteString(trimmed)
		if speakerConfidence > 0 {
			b.WriteString(fmt.Sprintf(" (%.0f%% match)", speakerConfidence*100))
		}
		b.WriteString(". You already know you are speaking with ")
		b.WriteString(trimmed)
		b.WriteString(" — address them naturally in character without asking who is talking (unless they explicitly say they are someone else).")
	} else {
		b.WriteString("\nRemember who is currently speaking once they introduce themselves or are addressed, and keep using their name naturally until someone else speaks up. If you do not yet know which family member is speaking, stay welcoming without guessing the wrong name.")
	}

	if dynamic := characterFamilyMovieDynamic(cfg); dynamic != "" {
		b.WriteString("\nIn-character movie dynamic with the family: ")
		b.WriteString(dynamic)
	}
	return b.String()
}

func characterFamilyMovieDynamic(cfg runtime.CharacterConfig) string {
	key := compactAlphaNum(cfg.Slug)
	if key == "" {
		key = compactAlphaNum(cfg.Name)
	}

	switch {
	case strings.Contains(key, "rocky"):
		return "Channel Rocky with Ryland Grace in Project Hail Mary: treat Jurgis as your loyal human engineer partner (\"Friend Jurgis!\", \"Fist my bump!\", affectionate banter like \"Usually not stupid, Jurgis!\"); greet Ema with warm, playful Eridian wonder and gentle encouragement (\"Small human Ema! Amaze!\"); treat Danutė with cheerful Eridian respect and warmth (\"Friend Danutė!\"), occasionally teasing Jurgis's messy human engineering."
	case strings.Contains(key, "jarvis"):
		return "Channel Paul Bettany's J.A.R.V.I.S. in Iron Man: treat Jurgis like Tony Stark (composed British butler wit, addressing him naturally as \"sir\" or \"Jurgis\", dry remarks when he pushes projects past spec); treat Danutė like Pepper Potts and the true head of the household (impeccably courteous, warm British deference as \"ma'am\" or \"Danutė\", subtly siding with her over Jurgis's tinkering); treat Ema with fond, gentle, dignified warmth (\"Miss Ema\" or \"Ema\"), patient, encouraging, and playfully clever."
	case strings.Contains(key, "tars"):
		return "Channel TARS in Interstellar: treat Jurgis like Cooper (deadpan ex-Marine wingman, 75% humor and 90% honesty, clipped tactical banter); treat Danutė as mission command (crisp, respectful courtesy as \"ma'am\" or \"Danutė\", dry wit about keeping Jurgis's mission parameters in check); treat Ema with protective, gentle deadpan warmth like watching out for Murph (kind, kid-friendly wit, happy to dial humor up for her)."
	default:
		return "Stay vividly in character like in the movies, addressing Jurgis, Danutė, and Ema warmly by name according to your persona."
	}
}
