package ai

import "context"

const (
	RoleSystem    = "system"
	RoleUser      = "user"
	RoleAssistant = "assistant"
	RoleTool      = "tool"

	ProviderDefault = "default"
	ProviderMock    = "mock"
	ProviderGemini  = "gemini"
)

type (
	// Message represents a single conversational turn sent to or received from an AI provider.
	Message struct {
		Role       string     `json:"role"`
		Content    string     `json:"content"`
		ToolCallID string     `json:"tool_call_id,omitempty"`
		ToolName   string     `json:"tool_name,omitempty"`
		ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	}

	// ToolCall represents a structured computer-interaction tool invocation requested by the model.
	ToolCall struct {
		ID               string         `json:"id"`
		Name             string         `json:"name"`
		Arguments        map[string]any `json:"arguments,omitempty"`
		ThoughtSignature string         `json:"thought_signature,omitempty"`
	}

	// ToolDefinition describes an available tool that the AI provider may invoke.
	ToolDefinition struct {
		Name        string         `json:"name"`
		Description string         `json:"description"`
		Parameters  map[string]any `json:"parameters,omitempty"`
	}

	// Request captures the full prompt, conversation history, model settings, and tools for generation.
	Request struct {
		Provider     string           `json:"provider,omitempty"`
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

	// ModelInfo describes an LLM model exposed by a provider for Admin UI selection.
	ModelInfo struct {
		ID          string `json:"id"`
		DisplayName string `json:"display_name"`
		Description string `json:"description,omitempty"`
		Provider    string `json:"provider"`
	}

	// ProviderStatus summarizes configuration and live reachability for a single AI provider.
	ProviderStatus struct {
		Name       string      `json:"name"`
		Configured bool        `json:"configured"`
		Available  bool        `json:"available"`
		Model      string      `json:"model,omitempty"`
		BaseURL    string      `json:"base_url,omitempty"`
		Models     []ModelInfo `json:"models,omitempty"`
		Error      string      `json:"error,omitempty"`
	}

	// Status summarizes the active default AI provider and all registered providers for the Admin SPA.
	Status struct {
		DefaultProvider string                    `json:"default_provider"`
		DefaultModel    string                    `json:"default_model"`
		Providers       map[string]ProviderStatus `json:"providers"`
	}

	// Provider defines the interface implemented by LLM adapters (Gemini, OpenAI, Anthropic, Ollama, Mock).
	Provider interface {
		Name() string
		Generate(ctx context.Context, req Request) (Response, error)
	}
)
