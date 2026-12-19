package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func jsonResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(bytes.NewBufferString(body)),
	}
}

func TestGeminiProviderGenerateAndTools(t *testing.T) {
	t.Run("errors cleanly when API key is missing", func(t *testing.T) {
		p := CreateGeminiProvider(GeminiConfig{})
		_, err := p.Generate(context.Background(), Request{
			Messages: []Message{{Role: RoleUser, Content: "Hello"}},
		})
		assert.ErrorIs(t, err, ErrGeminiAPIKeyMissing)
	})

	t.Run("sends system instruction, skips thought parts, and resolves legacy local-mock model", func(t *testing.T) {
		var capturedPath string
		var capturedKey string
		var capturedPayload geminiGenerateRequest

		p := CreateGeminiProvider(GeminiConfig{
			APIKey:  "test-api-key",
			Model:   "gemini-2.5-flash",
			BaseURL: "https://gemini.test/v1beta",
			HTTPClient: &http.Client{
				Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					capturedPath = r.URL.Path
					capturedKey = r.Header.Get("x-goog-api-key")
					raw, err := io.ReadAll(r.Body)
					require.NoError(t, err)
					require.NoError(t, json.Unmarshal(raw, &capturedPayload))
					return jsonResponse(http.StatusOK, `{
						"candidates": [{
							"content": {
								"role": "model",
								"parts": [
									{"text": "internal chain of thought", "thought": true},
									{"text": "Amaze! Systems online, friend!"}
								]
							},
							"finishReason": "STOP"
						}]
					}`), nil
				}),
			},
		})

		resp, err := p.Generate(context.Background(), Request{
			Model:        "local-mock",
			SystemPrompt: "You are Rocky.",
			Temperature:  0.75,
			Messages: []Message{
				{Role: RoleUser, Content: "Status report?"},
			},
		})
		require.NoError(t, err)
		assert.Equal(t, "/v1beta/models/gemini-2.5-flash:generateContent", capturedPath)
		assert.Equal(t, "test-api-key", capturedKey)
		require.NotNil(t, capturedPayload.SystemInstruction)
		assert.Equal(t, "You are Rocky.", capturedPayload.SystemInstruction.Parts[0].Text)
		require.NotNil(t, capturedPayload.GenerationConfig)
		require.NotNil(t, capturedPayload.GenerationConfig.Temperature)
		assert.InDelta(t, 0.75, *capturedPayload.GenerationConfig.Temperature, 0.001)
		assert.Equal(t, "Amaze! Systems online, friend!", resp.Content)
		assert.Equal(t, ProviderGemini, resp.Provider)
		assert.Equal(t, "gemini-2.5-flash", resp.Model)
	})

	t.Run("handles function calling roundtrip and preserves thoughtSignature", func(t *testing.T) {
		var turn int
		var secondReq geminiGenerateRequest

		p := CreateGeminiProvider(GeminiConfig{
			APIKey:  "test-api-key",
			Model:   "gemini-2.5-flash",
			BaseURL: "https://gemini.test/v1beta",
			HTTPClient: &http.Client{
				Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					turn++
					raw, err := io.ReadAll(r.Body)
					require.NoError(t, err)
					if turn == 1 {
						var firstReq geminiGenerateRequest
						require.NoError(t, json.Unmarshal(raw, &firstReq))
						require.Len(t, firstReq.Tools, 1)
						require.Len(t, firstReq.Tools[0].FunctionDeclarations, 1)
						assert.Equal(t, "current_time", firstReq.Tools[0].FunctionDeclarations[0].Name)
						return jsonResponse(http.StatusOK, `{
							"candidates": [{
								"content": {
									"role": "model",
									"parts": [{
										"thoughtSignature": "sig-abc-123",
										"functionCall": {
											"name": "current_time",
											"args": {}
										}
									}]
								}
							}]
						}`), nil
					}
					require.NoError(t, json.Unmarshal(raw, &secondReq))
					return jsonResponse(http.StatusOK, `{
						"candidates": [{
							"content": {
								"role": "model",
								"parts": [{"text": "It is 12:00 UTC."}]
							}
						}]
					}`), nil
				}),
			},
		})

		firstResp, err := p.Generate(context.Background(), Request{
			Messages: []Message{{Role: RoleUser, Content: "What time is it?"}},
			Tools:    []ToolDefinition{{Name: "current_time", Description: "Returns the current time."}},
		})
		require.NoError(t, err)
		require.Len(t, firstResp.ToolCalls, 1)
		assert.Equal(t, "current_time", firstResp.ToolCalls[0].Name)
		assert.Equal(t, "sig-abc-123", firstResp.ToolCalls[0].ThoughtSignature)

		secondResp, err := p.Generate(context.Background(), Request{
			Messages: []Message{
				{Role: RoleUser, Content: "What time is it?"},
				{Role: RoleAssistant, ToolCalls: firstResp.ToolCalls},
				{Role: RoleTool, ToolCallID: firstResp.ToolCalls[0].ID, ToolName: "current_time", Content: "utc=2026-12-19T12:00:00Z"},
			},
			Tools: []ToolDefinition{{Name: "current_time", Description: "Returns the current time."}},
		})
		require.NoError(t, err)
		assert.Equal(t, "It is 12:00 UTC.", secondResp.Content)

		require.Len(t, secondReq.Contents, 3)
		assert.Equal(t, "model", secondReq.Contents[1].Role)
		require.Len(t, secondReq.Contents[1].Parts, 1)
		assert.Equal(t, "sig-abc-123", secondReq.Contents[1].Parts[0].ThoughtSignature)
		require.NotNil(t, secondReq.Contents[1].Parts[0].FunctionCall)

		assert.Equal(t, "user", secondReq.Contents[2].Role)
		require.Len(t, secondReq.Contents[2].Parts, 1)
		require.NotNil(t, secondReq.Contents[2].Parts[0].FunctionResponse)
		assert.Equal(t, "current_time", secondReq.Contents[2].Parts[0].FunctionResponse.Name)
		assert.Equal(t, "utc=2026-12-19T12:00:00Z", secondReq.Contents[2].Parts[0].FunctionResponse.Response["result"])
	})

	t.Run("surfaces structured API error messages", func(t *testing.T) {
		p := CreateGeminiProvider(GeminiConfig{
			APIKey:  "bad-key",
			BaseURL: "https://gemini.test/v1beta",
			HTTPClient: &http.Client{
				Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
					return jsonResponse(http.StatusBadRequest, `{
						"error": {
							"code": 400,
							"message": "API key not valid. Please pass a valid API key.",
							"status": "INVALID_ARGUMENT"
						}
					}`), nil
				}),
			},
		})

		_, err := p.Generate(context.Background(), Request{
			Messages: []Message{{Role: RoleUser, Content: "Hi"}},
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "INVALID_ARGUMENT")
		assert.Contains(t, err.Error(), "API key not valid")
	})

	t.Run("discovers available models in Status and filters non-chat models", func(t *testing.T) {
		var calls int
		p := CreateGeminiProvider(GeminiConfig{
			APIKey:  "valid-key",
			Model:   "gemini-2.5-flash",
			BaseURL: "https://gemini.test/v1beta",
			HTTPClient: &http.Client{
				Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					calls++
					assert.Equal(t, "/v1beta/models", r.URL.Path)
					return jsonResponse(http.StatusOK, `{
						"models": [
							{
								"name": "models/gemini-2.5-flash",
								"displayName": "Gemini 2.5 Flash",
								"supportedGenerationMethods": ["generateContent"]
							},
							{
								"name": "models/gemini-2.5-pro",
								"displayName": "Gemini 2.5 Pro",
								"supportedGenerationMethods": ["generateContent"]
							},
							{
								"name": "models/gemini-embedding-001",
								"displayName": "Gemini Embedding",
								"supportedGenerationMethods": ["embedContent"]
							},
							{
								"name": "models/gemini-2.5-flash-preview-tts",
								"displayName": "Gemini TTS",
								"supportedGenerationMethods": ["generateContent"]
							}
						]
					}`), nil
				}),
			},
		})

		s1 := p.Status(context.Background())
		assert.True(t, s1.Configured)
		assert.True(t, s1.Available)
		assert.Empty(t, s1.Error)
		require.Len(t, s1.Models, 2)
		assert.Equal(t, "gemini-2.5-flash", s1.Models[0].ID)
		assert.Equal(t, "gemini-2.5-pro", s1.Models[1].ID)

		// Second call hits cache.
		s2 := p.Status(context.Background())
		assert.True(t, s2.Available)
		assert.Equal(t, 1, calls)
	})
}

func TestRouterDispatchAndStatus(t *testing.T) {
	router := CreateRouter(Config{
		Provider: "gemini",
		APIKey:   "test-key",
		Model:    "gemini-2.5-flash",
		BaseURL:  "https://gemini.test/v1beta",
	})
	router.Gemini().SetHTTPClient(&http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path == "/v1beta/models" {
				return jsonResponse(http.StatusOK, `{"models":[{"name":"models/gemini-2.5-flash","displayName":"Gemini 2.5 Flash","supportedGenerationMethods":["generateContent"]}]}`), nil
			}
			return jsonResponse(http.StatusOK, `{"candidates":[{"content":{"role":"model","parts":[{"text":"Hello from Gemini"}]}}]}`), nil
		}),
	})

	// Empty or "default" routes to configured default (gemini).
	gemResp, err := router.Generate(context.Background(), Request{
		Provider: ProviderDefault,
		Messages: []Message{{Role: RoleUser, Content: "Hi"}},
	})
	require.NoError(t, err)
	assert.Equal(t, ProviderGemini, gemResp.Provider)
	assert.Equal(t, "Hello from Gemini", gemResp.Content)

	// Explicit "mock" still routes to MockProvider.
	mockResp, err := router.Generate(context.Background(), Request{
		Provider: ProviderMock,
		Messages: []Message{{Role: RoleUser, Content: "Hi?"}},
	})
	require.NoError(t, err)
	assert.Equal(t, ProviderMock, mockResp.Provider)
	assert.Equal(t, "curious", mockResp.Expression)

	// Status includes both providers.
	status := router.Status(context.Background())
	assert.Equal(t, ProviderGemini, status.DefaultProvider)
	assert.Equal(t, "gemini-2.5-flash", status.DefaultModel)
	assert.True(t, status.Providers[ProviderGemini].Available)
	assert.True(t, status.Providers[ProviderMock].Available)
}
