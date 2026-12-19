package ai

import (
	"context"
	"fmt"
	"strings"
)

// Config holds top-level AI provider settings loaded from environment configuration.
type Config struct {
	Provider string
	APIKey   string
	Model    string
	BaseURL  string
}

// Router dispatches generation requests to the selected provider (per-character override or default)
// and exposes unified provider status and model discovery for the Admin API.
type Router struct {
	defaultProvider string
	defaultModel    string
	mock            *MockProvider
	gemini          *GeminiProvider
}

// NormalizeProvider canonicalizes user or environment provider identifiers.
func NormalizeProvider(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", ProviderDefault:
		return ProviderDefault
	case ProviderGemini, "google", "google-ai", "google_ai", "aistudio", "ai-studio":
		return ProviderGemini
	case ProviderMock, "local", "local-mock":
		return ProviderMock
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

// CreateRouter constructs an AI Router preloaded with Mock and Gemini providers.
func CreateRouter(cfg Config) *Router {
	defaultProv := NormalizeProvider(cfg.Provider)
	if defaultProv == ProviderDefault {
		if strings.TrimSpace(cfg.APIKey) != "" {
			defaultProv = ProviderGemini
		} else {
			defaultProv = ProviderMock
		}
	}

	defaultModel := strings.TrimSpace(cfg.Model)
	if defaultProv == ProviderGemini {
		if defaultModel == "" || strings.EqualFold(defaultModel, "local-mock") {
			defaultModel = DefaultGeminiModel
		}
	} else if defaultModel == "" {
		defaultModel = "local-mock"
	}

	geminiModel := DefaultGeminiModel
	if defaultProv == ProviderGemini && defaultModel != "" {
		geminiModel = defaultModel
	}

	return &Router{
		defaultProvider: defaultProv,
		defaultModel:    defaultModel,
		mock:            CreateMockProvider("local-mock"),
		gemini: CreateGeminiProvider(GeminiConfig{
			APIKey:  cfg.APIKey,
			Model:   geminiModel,
			BaseURL: cfg.BaseURL,
		}),
	}
}

// Name returns the active default provider identifier.
func (r *Router) Name() string {
	return r.defaultProvider
}

// DefaultProvider returns the canonical default provider name configured on the Brain.
func (r *Router) DefaultProvider() string {
	return r.defaultProvider
}

// DefaultModel returns the default model ID configured on the Brain.
func (r *Router) DefaultModel() string {
	return r.defaultModel
}

// Gemini returns the underlying GeminiProvider (useful for testing or custom HTTP transport injection).
func (r *Router) Gemini() *GeminiProvider {
	return r.gemini
}

// Generate dispatches the request to the provider specified in req.Provider, falling back to the Brain default.
func (r *Router) Generate(ctx context.Context, req Request) (Response, error) {
	target := NormalizeProvider(req.Provider)
	if target == ProviderDefault {
		target = r.defaultProvider
	}

	switch target {
	case ProviderGemini:
		return r.gemini.Generate(ctx, req)
	case ProviderMock:
		return r.mock.Generate(ctx, req)
	default:
		return Response{}, fmt.Errorf("unsupported AI provider: %q", target)
	}
}

// Status returns live health, configuration, and model lists for all registered providers.
func (r *Router) Status(ctx context.Context) Status {
	geminiStatus := r.gemini.Status(ctx)
	mockStatus := ProviderStatus{
		Name:       ProviderMock,
		Configured: true,
		Available:  true,
		Model:      "local-mock",
		Models: []ModelInfo{
			{
				ID:          "local-mock",
				DisplayName: "Local Mock",
				Description: "Deterministic local responder for offline testing",
				Provider:    ProviderMock,
			},
		},
	}

	return Status{
		DefaultProvider: r.defaultProvider,
		DefaultModel:    r.defaultModel,
		Providers: map[string]ProviderStatus{
			ProviderGemini: geminiStatus,
			ProviderMock:   mockStatus,
		},
	}
}
