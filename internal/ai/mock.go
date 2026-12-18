package ai

import (
	"context"
	"fmt"
	"strings"
)

// MockProvider is a deterministic local AI provider for development and tests without external API keys.
type MockProvider struct {
	model string
}

// CreateMockProvider creates a new MockProvider instance.
func CreateMockProvider(model string) *MockProvider {
	if model == "" {
		model = "local-mock"
	}
	return &MockProvider{model: model}
}

// Name returns the provider identifier.
func (p *MockProvider) Name() string {
	return "mock"
}

// Generate returns a character-styled mock response and optionally triggers built-in tools on keyword matches.
func (p *MockProvider) Generate(_ context.Context, req Request) (Response, error) {
	model := req.Model
	if model == "" {
		model = p.model
	}

	if len(req.Messages) == 0 {
		return Response{
			Content:    "Amaze! Systems online and ready to help, question?",
			Expression: "happy",
			Provider:   p.Name(),
			Model:      model,
		}, nil
	}

	last := req.Messages[len(req.Messages)-1]
	if last.Role == RoleTool {
		return Response{
			Content:    fmt.Sprintf("Tool result received: %s", last.Content),
			Expression: "happy",
			Provider:   p.Name(),
			Model:      model,
		}, nil
	}

	lower := strings.ToLower(last.Content)
	if strings.Contains(lower, "time") && hasTool(req.Tools, "current_time") {
		return Response{
			Expression: "thinking",
			ToolCalls: []ToolCall{
				{
					ID:   "mock-call-time",
					Name: "current_time",
				},
			},
			Provider: p.Name(),
			Model:    model,
		}, nil
	}

	if (strings.Contains(lower, "system") || strings.Contains(lower, "host")) && hasTool(req.Tools, "host_info") {
		return Response{
			Expression: "thinking",
			ToolCalls: []ToolCall{
				{
					ID:   "mock-call-host",
					Name: "host_info",
				},
			},
			Provider: p.Name(),
			Model:    model,
		}, nil
	}

	expression := "speaking"
	if strings.Contains(lower, "?") {
		expression = "curious"
	}

	return Response{
		Content:    fmt.Sprintf("Heard: %q. Active prompt length: %d chars.", last.Content, len(req.SystemPrompt)),
		Expression: expression,
		Provider:   p.Name(),
		Model:      model,
	}, nil
}

func hasTool(tools []ToolDefinition, name string) bool {
	for _, t := range tools {
		if t.Name == name {
			return true
		}
	}
	return false
}
