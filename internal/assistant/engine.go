package assistant

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jurgisjaska/jorogumo/internal/ai"
	"github.com/jurgisjaska/jorogumo/internal/hardware"
	"github.com/jurgisjaska/jorogumo/internal/runtime"
	"github.com/jurgisjaska/jorogumo/internal/tools"
)

const maxToolRounds = 3

type (
	// ChatRequest represents an incoming user prompt from a device or the admin dashboard.
	ChatRequest struct {
		DeviceID string `json:"device_id,omitempty"`
		Message  string `json:"message" validate:"required"`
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

	// Engine coordinates live character configuration, AI generation, computer tools, and robot hardware.
	Engine struct {
		provider ai.Provider
		tools    *tools.Registry
		hardware hardware.Controller
		state    *runtime.State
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

	expression := resp.Expression
	if expression == "" {
		expression = hardware.ExpressionSpeaking
	}
	_ = e.setExpression(ctx, expression)
	if e.hardware != nil && resp.Content != "" {
		_ = e.hardware.Speak(ctx, resp.Content)
	}

	latencyMs := time.Since(start).Milliseconds()
	e.state.RecordInteraction(runtime.InteractionLog{
		Timestamp:  time.Now().UTC(),
		DeviceID:   req.DeviceID,
		UserInput:  req.Message,
		Response:   resp.Content,
		Expression: expression,
		ToolsUsed:  toolsUsed,
		LatencyMs:  latencyMs,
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
