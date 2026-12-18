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

	expression := detectExpression(lower)

	return Response{
		Content:    strings.TrimSpace(last.Content),
		Expression: expression,
		Provider:   p.Name(),
		Model:      model,
	}, nil
}

func detectExpression(lower string) string {
	switch {
	case containsAny(lower, "love", "heart", "adore", "thank"):
		return "love"
	case containsAny(lower, "angry", "mad", "furious", "annoy", "hate"):
		return "angry"
	case containsAny(lower, "scared", "afraid", "spooky", "terrify", "creepy", "ghost", "fear"):
		return "scared"
	case containsAny(lower, "sad", "sorry", "cry", "miss you", "unhappy"):
		return "sad"
	case containsAny(lower, "surpris", "whoa", "wow", "omg", "shock"):
		return "surprised"
	case containsAny(lower, "confus", "huh", "don't understand", "what do you mean"):
		return "confused"
	case containsAny(lower, "skeptic", "doubt", "suspicious", "really?", "sure about that"):
		return "skeptical"
	case containsAny(lower, "bored", "boring", "meh", "whatever", "dull"):
		return "bored"
	case containsAny(lower, "sleep", "tired", "goodnight", "nap", "yawn"):
		return "sleepy"
	case containsAny(lower, "haha", "hehe", "lol", "lmao", "funny", "hilarious", "joke"):
		return "laughing"
	case containsAny(lower, "excited", "amaze", "woohoo", "can't wait", "thrilled", "epic"):
		return "excited"
	case containsAny(lower, "playful", "wink", "cheeky", "tease", "silly", "prank"):
		return "playful"
	case containsAny(lower, "proud", "nailed it", "accomplished", "victory", "champion"):
		return "proud"
	case containsAny(lower, "shy", "blush", "embarrass", "aww", "flatter"):
		return "shy"
	case containsAny(lower, "happy", "great", "awesome", "yay", "good job", "glad"):
		return "happy"
	case containsAny(lower, "listen", "hear me"):
		return "listening"
	case strings.Contains(lower, "?"):
		return "curious"
	default:
		return "speaking"
	}
}

func containsAny(s string, keywords ...string) bool {
	for _, kw := range keywords {
		if strings.Contains(s, kw) {
			return true
		}
	}
	return false
}

func hasTool(tools []ToolDefinition, name string) bool {
	for _, t := range tools {
		if t.Name == name {
			return true
		}
	}
	return false
}
