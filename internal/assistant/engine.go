package assistant

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jurgisjaska/jorogumo/internal/ai"
	"github.com/jurgisjaska/jorogumo/internal/emotion"
	"github.com/jurgisjaska/jorogumo/internal/hardware"
	"github.com/jurgisjaska/jorogumo/internal/runtime"
	"github.com/jurgisjaska/jorogumo/internal/tools"
	"github.com/jurgisjaska/jorogumo/internal/tts"
)

const maxToolRounds = 3

type (
	// ChatRequest represents an incoming user prompt from a device or the admin dashboard.
	ChatRequest struct {
		DeviceID       string `json:"device_id,omitempty"`
		TargetDeviceID string `json:"target_device_id,omitempty"`
		Message        string `json:"message" validate:"required"`
	}

	// ChatResponse represents the assistant's reply, active expression, and any executed tools.
	ChatResponse struct {
		Character  string   `json:"character"`
		Reply      string   `json:"reply"`
		Expression string   `json:"expression"`
		ToolsUsed  []string `json:"tools_used,omitempty"`
		Provider   string   `json:"provider"`
		Model      string   `json:"model"`
		LatencyMs  int64    `json:"latency_ms"`
	}

	// CharacterActivator activates a library character by ID or slug without speaking a duplicate greeting.
	CharacterActivator func(ctx context.Context, idOrSlug string) (runtime.CharacterConfig, error)

	// Engine coordinates live character configuration, AI generation, computer tools, and robot hardware.
	Engine struct {
		provider           ai.Provider
		tools              *tools.Registry
		hardware           hardware.Controller
		state              *runtime.State
		emotionDetector    emotion.Detector
		ttsService         *tts.Service
		characterActivator CharacterActivator
	}
)

// CreateEngine builds a new assistant Engine.
func CreateEngine(provider ai.Provider, registry *tools.Registry, controller hardware.Controller, state *runtime.State) *Engine {
	return &Engine{
		provider: provider,
		tools:    registry,
		hardware: controller,
		state:    state,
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

	_ = e.setExpression(ctx, hardware.ExpressionThinking)

	systemPrompt := buildSystemPrompt(cfg)
	messages := []ai.Message{
		{Role: ai.RoleUser, Content: req.Message},
	}

	var toolDefs []ai.ToolDefinition
	if e.tools != nil {
		toolDefs = e.tools.Definitions()
	}

	var resp ai.Response
	var toolsUsed []string

	if cmdRes, handled := e.tryHandleDevCommand(ctx, req.Message); handled {
		cfg = cmdRes.Character
		systemPrompt = buildSystemPrompt(cfg)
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
		for round := 0; round < maxToolRounds; round++ {
			var err error
			resp, err = e.provider.Generate(ctx, ai.Request{
				Model:        cfg.Model,
				SystemPrompt: systemPrompt,
				Temperature:  cfg.Temperature,
				Messages:     messages,
				Tools:        toolDefs,
			})
			if err != nil {
				_ = e.setExpression(ctx, hardware.ExpressionIdle)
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
					Content:    output,
				})
			}
		}
	}

	profile := EmotionProfileForCharacter(cfg)
	expression := hardware.ExpressionSpeaking
	rawExpr := strings.TrimSpace(resp.Expression)
	if rawExpr != "" {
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
				PromptChars:    len(systemPrompt),
				Provider:       resp.Provider,
				Model:          resp.Model,
				LatencyMs:      latencyMs,
				Interrupt:      true,
			}
			tts.AttachUtteranceAudio(ctx, e.ttsService, &utterance, cfg.Voice, cfg.Emotion, "/admin/tts/audio")
			e.state.EnqueueSpeech(utterance)
		}
	}

	e.state.RecordInteraction(runtime.InteractionLog{
		Timestamp:   time.Now().UTC(),
		DeviceID:    req.DeviceID,
		UserInput:   req.Message,
		Response:    resp.Content,
		Expression:  expression,
		ToolsUsed:   toolsUsed,
		PromptChars: len(systemPrompt),
		Provider:    resp.Provider,
		Model:       resp.Model,
		LatencyMs:   latencyMs,
	})

	return ChatResponse{
		Character:  cfg.Name,
		Reply:      resp.Content,
		Expression: expression,
		ToolsUsed:  toolsUsed,
		Provider:   resp.Provider,
		Model:      resp.Model,
		LatencyMs:  latencyMs,
	}, nil
}

func (e *Engine) setExpression(ctx context.Context, expression string) error {
	e.state.SetExpression(expression)
	if e.hardware != nil {
		return e.hardware.SetExpression(ctx, expression)
	}
	return nil
}

func buildSystemPrompt(cfg runtime.CharacterConfig) string {
	var b strings.Builder
	b.WriteString(cfg.SystemPrompt)

	if cfg.Persona != "" {
		b.WriteString("\n\nPersona: ")
		b.WriteString(cfg.Persona)
	}

	if len(cfg.Prompts) > 0 {
		for k, v := range cfg.Prompts {
			if strings.TrimSpace(v) == "" {
				continue
			}
			b.WriteString("\n[")
			b.WriteString(k)
			b.WriteString("]: ")
			b.WriteString(v)
		}
	}

	return b.String()
}
