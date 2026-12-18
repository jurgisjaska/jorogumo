package ai

import "context"

const (
	RoleSystem    = "system"
	RoleUser      = "user"
	RoleAssistant = "assistant"
	RoleTool      = "tool"
)

type (
	// Message represents a single conversational turn sent to or received from an AI provider.
	Message struct {
		Role       string     `json:"role"`
		Content    string     `json:"content"`
		ToolCallID string     `json:"tool_call_id,omitempty"`
		ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	}

	// ToolCall represents a structured computer-interaction tool invocation requested by the model.
	ToolCall struct {
		ID        string         `json:"id"`
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments,omitempty"`
	}

	// ToolDefinition describes an available tool that the AI provider may invoke.
	ToolDefinition struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}

	// Request captures the full prompt, conversation history, model settings, and tools for generation.
	Request struct {
		Model        string           `json:"model"`
		SystemPrompt string           `json:"system_prompt"`
		Temperature  float64          `json:"temperature"`
		Messages     []Message        `json:"messages"`
		Tools        []ToolDefinition `json:"tools,omitempty"`
	}

	// Response holds the assistant output, suggested expression/mood, and optional tool calls.
	Response struct {
		Content    string     `json:"content"`
		Expression string     `json:"expression,omitempty"`
		ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
		Provider   string     `json:"provider"`
		Model      string     `json:"model"`
	}

	// Provider defines the interface implemented by LLM adapters (Gemini, OpenAI, Anthropic, Ollama, Mock).
	Provider interface {
		Name() string
		Generate(ctx context.Context, req Request) (Response, error)
	}
)
