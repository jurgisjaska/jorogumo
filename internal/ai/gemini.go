package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultGeminiBaseURL is the Google AI Studio Gemini REST API base URL.
	DefaultGeminiBaseURL = "https://generativelanguage.googleapis.com/v1beta"
	// DefaultGeminiModel is the fast default Gemini model optimized for low-latency spoken replies.
	DefaultGeminiModel = "gemini-3.5-flash-lite"

	geminiModelCacheTTL = 60 * time.Second
	geminiHTTPTimeout   = 45 * time.Second
	geminiProbeTimeout  = 10 * time.Second
)

var (
	// ErrGeminiAPIKeyMissing is returned when Gemini is invoked without an API key configured.
	ErrGeminiAPIKeyMissing = errors.New("gemini API key is not configured: set AI_API_KEY or GEMINI_API_KEY in .env")

	curatedGeminiModels = []ModelInfo{
		{
			ID:          "gemini-3.5-flash-lite",
			DisplayName: "Gemini 3.5 Flash-Lite",
			Description: "Ultra-low latency voice companion model (recommended)",
			Provider:    ProviderGemini,
		},
		{
			ID:          "gemini-3.5-flash",
			DisplayName: "Gemini 3.5 Flash",
			Description: "Balanced fast model with strong tool calling",
			Provider:    ProviderGemini,
		},
		{
			ID:          "gemini-flash-lite-latest",
			DisplayName: "Gemini Flash-Lite (Latest Alias)",
			Description: "Rolling alias pointing to the latest Flash-Lite release",
			Provider:    ProviderGemini,
		},
		{
			ID:          "gemini-flash-latest",
			DisplayName: "Gemini Flash (Latest Alias)",
			Description: "Rolling alias pointing to the latest Flash release",
			Provider:    ProviderGemini,
		},
		{
			ID:          "gemini-pro-latest",
			DisplayName: "Gemini Pro (Latest Alias)",
			Description: "Stronger reasoning for complex questions",
			Provider:    ProviderGemini,
		},
	}
)

type (
	// GeminiConfig configures the Google AI Studio Gemini provider.
	GeminiConfig struct {
		APIKey     string
		Model      string
		BaseURL    string
		HTTPClient *http.Client
	}

	// GeminiProvider calls the Google AI Studio Gemini REST API (generateContent & models list).
	GeminiProvider struct {
		apiKey  string
		model   string
		baseURL string
		client  *http.Client

		mu            sync.RWMutex
		cachedModels  []ModelInfo
		cachedAvail   bool
		cachedErr     string
		lastCheckedAt time.Time
	}

	geminiGenerateRequest struct {
		SystemInstruction *geminiContent          `json:"system_instruction,omitempty"`
		Contents          []geminiContent         `json:"contents"`
		Tools             []geminiTool            `json:"tools,omitempty"`
		GenerationConfig  *geminiGenerationConfig `json:"generationConfig,omitempty"`
	}

	geminiGenerationConfig struct {
		Temperature *float64 `json:"temperature,omitempty"`
	}

	geminiTool struct {
		FunctionDeclarations []geminiFunctionDecl `json:"functionDeclarations,omitempty"`
	}

	geminiFunctionDecl struct {
		Name        string         `json:"name"`
		Description string         `json:"description,omitempty"`
		Parameters  map[string]any `json:"parameters,omitempty"`
	}

	geminiContent struct {
		Role  string       `json:"role,omitempty"`
		Parts []geminiPart `json:"parts"`
	}

	geminiPart struct {
		Text             string                  `json:"text,omitempty"`
		Thought          bool                    `json:"thought,omitempty"`
		ThoughtSignature string                  `json:"thoughtSignature,omitempty"`
		FunctionCall     *geminiFunctionCall     `json:"functionCall,omitempty"`
		FunctionResponse *geminiFunctionResponse `json:"functionResponse,omitempty"`
	}

	geminiFunctionCall struct {
		ID   string         `json:"id,omitempty"`
		Name string         `json:"name"`
		Args map[string]any `json:"args,omitempty"`
	}

	geminiFunctionResponse struct {
		ID       string         `json:"id,omitempty"`
		Name     string         `json:"name"`
		Response map[string]any `json:"response"`
	}

	geminiGenerateResponse struct {
		Candidates     []geminiCandidate     `json:"candidates"`
		PromptFeedback *geminiPromptFeedback `json:"promptFeedback,omitempty"`
		ModelVersion   string                `json:"modelVersion,omitempty"`
	}

	geminiCandidate struct {
		Content      geminiContent `json:"content"`
		FinishReason string        `json:"finishReason,omitempty"`
	}

	geminiPromptFeedback struct {
		BlockReason string `json:"blockReason,omitempty"`
	}

	geminiErrorEnvelope struct {
		Error struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
			Status  string `json:"status"`
		} `json:"error"`
	}

	geminiModelsListResponse struct {
		Models []struct {
			Name                       string   `json:"name"`
			DisplayName                string   `json:"displayName"`
			Description                string   `json:"description"`
			SupportedGenerationMethods []string `json:"supportedGenerationMethods"`
		} `json:"models"`
	}
)

// CreateGeminiProvider constructs a GeminiProvider configured for Google AI Studio.
func CreateGeminiProvider(cfg GeminiConfig) *GeminiProvider {
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		baseURL = DefaultGeminiBaseURL
	}
	model := normalizeGeminiModel(cfg.Model)
	if model == "" {
		model = DefaultGeminiModel
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: geminiHTTPTimeout}
	}

	return &GeminiProvider{
		apiKey:  strings.TrimSpace(cfg.APIKey),
		model:   model,
		baseURL: baseURL,
		client:  client,
	}
}

// Name returns the provider identifier ("gemini").
func (p *GeminiProvider) Name() string {
	return ProviderGemini
}

// Configured reports whether a Google AI Studio API key has been provided.
func (p *GeminiProvider) Configured() bool {
	return p != nil && p.apiKey != ""
}

// DefaultModel returns the provider's configured default Gemini model ID.
func (p *GeminiProvider) DefaultModel() string {
	if p == nil || p.model == "" {
		return DefaultGeminiModel
	}
	return p.model
}

// SetHTTPClient replaces the underlying HTTP client (primarily for tests).
func (p *GeminiProvider) SetHTTPClient(client *http.Client) *GeminiProvider {
	if client != nil {
		p.client = client
	}
	return p
}

// Generate sends a chat/tool turn to Google AI Studio's Gemini generateContent endpoint.
func (p *GeminiProvider) Generate(ctx context.Context, req Request) (Response, error) {
	if !p.Configured() {
		return Response{}, ErrGeminiAPIKeyMissing
	}

	model := p.resolveModel(req.Model)
	payload := buildGeminiRequest(req)

	body, err := json.Marshal(payload)
	if err != nil {
		return Response{}, fmt.Errorf("marshal gemini request: %w", err)
	}

	endpoint := fmt.Sprintf("%s/models/%s:generateContent", p.baseURL, url.PathEscape(model))
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return Response{}, fmt.Errorf("create gemini request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("x-goog-api-key", p.apiKey)

	httpResp, err := p.client.Do(httpReq)
	if err != nil {
		return Response{}, fmt.Errorf("gemini request failed: %w", err)
	}
	defer func() { _ = httpResp.Body.Close() }()

	respBody, err := io.ReadAll(io.LimitReader(httpResp.Body, 4<<20))
	if err != nil {
		return Response{}, fmt.Errorf("read gemini response: %w", err)
	}

	if httpResp.StatusCode < 200 || httpResp.StatusCode >= 300 {
		return Response{}, parseGeminiAPIError(httpResp.StatusCode, respBody)
	}

	var parsed geminiGenerateResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return Response{}, fmt.Errorf("decode gemini response: %w", err)
	}

	if len(parsed.Candidates) == 0 {
		if parsed.PromptFeedback != nil && parsed.PromptFeedback.BlockReason != "" {
			return Response{}, fmt.Errorf("gemini blocked the prompt (%s)", parsed.PromptFeedback.BlockReason)
		}
		return Response{}, errors.New("gemini returned no candidates")
	}

	candidate := parsed.Candidates[0]
	var textParts []string
	var toolCalls []ToolCall

	for _, part := range candidate.Content.Parts {
		if part.Thought {
			continue
		}
		if part.FunctionCall != nil && strings.TrimSpace(part.FunctionCall.Name) != "" {
			callID := strings.TrimSpace(part.FunctionCall.ID)
			if callID == "" {
				callID = fmt.Sprintf("gemini-call-%d", len(toolCalls)+1)
			}
			toolCalls = append(toolCalls, ToolCall{
				ID:               callID,
				Name:             strings.TrimSpace(part.FunctionCall.Name),
				Arguments:        part.FunctionCall.Args,
				ThoughtSignature: part.ThoughtSignature,
			})
			continue
		}
		if text := strings.TrimSpace(part.Text); text != "" {
			textParts = append(textParts, text)
		}
	}

	content := strings.TrimSpace(strings.Join(textParts, "\n"))
	if content == "" && len(toolCalls) == 0 {
		if candidate.FinishReason != "" && candidate.FinishReason != "STOP" {
			return Response{}, fmt.Errorf("gemini returned an empty response (finish reason: %s)", candidate.FinishReason)
		}
		return Response{}, errors.New("gemini returned an empty response")
	}

	return Response{
		Content:   content,
		ToolCalls: toolCalls,
		Provider:  ProviderGemini,
		Model:     model,
	}, nil
}

// Status verifies Google AI Studio connectivity and lists available Gemini models (cached briefly).
func (p *GeminiProvider) Status(ctx context.Context) ProviderStatus {
	status := ProviderStatus{
		Name:       ProviderGemini,
		Configured: p.Configured(),
		Model:      p.DefaultModel(),
		BaseURL:    p.baseURL,
		Models:     append([]ModelInfo(nil), curatedGeminiModels...),
	}
	if !p.Configured() {
		status.Error = "Set AI_API_KEY (or GEMINI_API_KEY) in .env to enable Gemini."
		return status
	}

	p.mu.RLock()
	if !p.lastCheckedAt.IsZero() && time.Since(p.lastCheckedAt) < geminiModelCacheTTL {
		status.Available = p.cachedAvail
		if len(p.cachedModels) > 0 {
			status.Models = append([]ModelInfo(nil), p.cachedModels...)
		}
		status.Error = p.cachedErr
		p.mu.RUnlock()
		return status
	}
	p.mu.RUnlock()

	probeCtx, cancel := context.WithTimeout(ctx, geminiProbeTimeout)
	defer cancel()

	models, err := p.fetchModels(probeCtx)

	p.mu.Lock()
	p.lastCheckedAt = time.Now()
	if err != nil {
		p.cachedAvail = false
		p.cachedErr = err.Error()
		status.Available = false
		status.Error = err.Error()
	} else {
		merged := mergeGeminiModels(models, p.DefaultModel())
		p.cachedAvail = true
		p.cachedErr = ""
		p.cachedModels = merged
		status.Available = true
		status.Models = append([]ModelInfo(nil), merged...)
	}
	p.mu.Unlock()

	return status
}

func (p *GeminiProvider) fetchModels(ctx context.Context) ([]ModelInfo, error) {
	endpoint := fmt.Sprintf("%s/models?pageSize=100", p.baseURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("x-goog-api-key", p.apiKey)

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cannot reach Gemini API: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, fmt.Errorf("read Gemini models list: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, parseGeminiAPIError(resp.StatusCode, body)
	}

	var parsed geminiModelsListResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("decode Gemini models list: %w", err)
	}

	out := make([]ModelInfo, 0, len(parsed.Models))
	for _, m := range parsed.Models {
		if !slices.Contains(m.SupportedGenerationMethods, "generateContent") {
			continue
		}
		id := normalizeGeminiModel(m.Name)
		lowerID := strings.ToLower(id)
		if !strings.HasPrefix(lowerID, "gemini-") {
			continue
		}
		// Skip specialized non-chat models (embeddings, pure TTS/image/transcribe/robotics models).
		if strings.Contains(lowerID, "embedding") ||
			strings.Contains(lowerID, "-tts") ||
			strings.Contains(lowerID, "-image") ||
			strings.Contains(lowerID, "transcribe") ||
			strings.Contains(lowerID, "nano-banana") ||
			strings.Contains(lowerID, "robotics") ||
			strings.Contains(lowerID, "computer-use") {
			continue
		}
		display := strings.TrimSpace(m.DisplayName)
		if display == "" {
			display = id
		}
		out = append(out, ModelInfo{
			ID:          id,
			DisplayName: display,
			Description: strings.TrimSpace(m.Description),
			Provider:    ProviderGemini,
		})
	}
	return out, nil
}

func mergeGeminiModels(discovered []ModelInfo, activeDefault string) []ModelInfo {
	seen := make(map[string]bool, len(discovered)+len(curatedGeminiModels)+1)
	out := make([]ModelInfo, 0, len(discovered)+len(curatedGeminiModels)+1)

	discoveredMap := make(map[string]ModelInfo, len(discovered))
	for _, m := range discovered {
		discoveredMap[strings.ToLower(m.ID)] = m
	}

	// Put configured default model first if not already in curated top order.
	if def := normalizeGeminiModel(activeDefault); def != "" {
		key := strings.ToLower(def)
		if info, ok := discoveredMap[key]; ok {
			out = append(out, info)
			seen[key] = true
		} else {
			out = append(out, ModelInfo{
				ID:          def,
				DisplayName: def,
				Provider:    ProviderGemini,
			})
			seen[key] = true
		}
	}

	// Include curated models that exist in the account (or all curated if list was empty).
	for _, curated := range curatedGeminiModels {
		key := strings.ToLower(curated.ID)
		if seen[key] {
			continue
		}
		if len(discoveredMap) == 0 {
			out = append(out, curated)
			seen[key] = true
			continue
		}
		if info, ok := discoveredMap[key]; ok {
			if info.Description == "" {
				info.Description = curated.Description
			}
			out = append(out, info)
			seen[key] = true
		}
	}

	// Append remaining discovered chat-capable Gemini models.
	for _, m := range discovered {
		key := strings.ToLower(m.ID)
		if seen[key] {
			continue
		}
		out = append(out, m)
		seen[key] = true
	}

	return out
}

func (p *GeminiProvider) resolveModel(requested string) string {
	trimmed := normalizeGeminiModel(requested)
	if trimmed == "" || strings.EqualFold(trimmed, "local-mock") {
		return p.DefaultModel()
	}
	return trimmed
}

func normalizeGeminiModel(raw string) string {
	trimmed := strings.TrimSpace(raw)
	trimmed = strings.TrimPrefix(trimmed, "models/")
	return strings.TrimSpace(trimmed)
}

func buildGeminiRequest(req Request) geminiGenerateRequest {
	out := geminiGenerateRequest{
		Contents: buildGeminiContents(req.Messages),
	}

	if sys := strings.TrimSpace(req.SystemPrompt); sys != "" {
		out.SystemInstruction = &geminiContent{
			Parts: []geminiPart{{Text: sys}},
		}
	}

	if req.Temperature >= 0 && req.Temperature <= 2 {
		temp := req.Temperature
		out.GenerationConfig = &geminiGenerationConfig{
			Temperature: &temp,
		}
	}

	if len(req.Tools) > 0 {
		decls := make([]geminiFunctionDecl, 0, len(req.Tools))
		for _, t := range req.Tools {
			name := strings.TrimSpace(t.Name)
			if name == "" {
				continue
			}
			decl := geminiFunctionDecl{
				Name:        name,
				Description: strings.TrimSpace(t.Description),
			}
			if len(t.Parameters) > 0 {
				decl.Parameters = t.Parameters
			}
			decls = append(decls, decl)
		}
		if len(decls) > 0 {
			out.Tools = []geminiTool{{FunctionDeclarations: decls}}
		}
	}

	return out
}

func buildGeminiContents(messages []Message) []geminiContent {
	callNamesByID := make(map[string]string)
	contents := make([]geminiContent, 0, len(messages))

	appendTurn := func(role string, parts []geminiPart) {
		if len(parts) == 0 {
			return
		}
		if n := len(contents); n > 0 && contents[n-1].Role == role {
			contents[n-1].Parts = append(contents[n-1].Parts, parts...)
			return
		}
		contents = append(contents, geminiContent{
			Role:  role,
			Parts: parts,
		})
	}

	for _, msg := range messages {
		switch msg.Role {
		case RoleUser:
			if text := strings.TrimSpace(msg.Content); text != "" {
				appendTurn("user", []geminiPart{{Text: text}})
			}

		case RoleAssistant:
			parts := make([]geminiPart, 0, len(msg.ToolCalls)+1)
			if text := strings.TrimSpace(msg.Content); text != "" {
				parts = append(parts, geminiPart{Text: text})
			}
			for _, tc := range msg.ToolCalls {
				if tc.ID != "" && tc.Name != "" {
					callNamesByID[tc.ID] = tc.Name
				}
				args := tc.Arguments
				if args == nil {
					args = map[string]any{}
				}
				parts = append(parts, geminiPart{
					ThoughtSignature: tc.ThoughtSignature,
					FunctionCall: &geminiFunctionCall{
						ID:   tc.ID,
						Name: tc.Name,
						Args: args,
					},
				})
			}
			appendTurn("model", parts)

		case RoleTool:
			fnName := strings.TrimSpace(msg.ToolName)
			if fnName == "" && msg.ToolCallID != "" {
				fnName = callNamesByID[msg.ToolCallID]
			}
			if fnName == "" {
				fnName = "tool"
			}
			appendTurn("user", []geminiPart{
				{
					FunctionResponse: &geminiFunctionResponse{
						ID:   msg.ToolCallID,
						Name: fnName,
						Response: map[string]any{
							"result": msg.Content,
						},
					},
				},
			})
		}
	}

	if len(contents) == 0 {
		contents = append(contents, geminiContent{
			Role:  "user",
			Parts: []geminiPart{{Text: "Hello"}},
		})
	}

	return contents
}

func parseGeminiAPIError(statusCode int, body []byte) error {
	var env geminiErrorEnvelope
	if err := json.Unmarshal(body, &env); err == nil && strings.TrimSpace(env.Error.Message) != "" {
		if env.Error.Status != "" {
			return fmt.Errorf("gemini API error (%d %s): %s", statusCode, env.Error.Status, strings.TrimSpace(env.Error.Message))
		}
		return fmt.Errorf("gemini API error (%d): %s", statusCode, strings.TrimSpace(env.Error.Message))
	}
	trimmed := strings.TrimSpace(string(body))
	if len(trimmed) > 240 {
		trimmed = trimmed[:240] + "..."
	}
	if trimmed != "" {
		return fmt.Errorf("gemini API error (%d): %s", statusCode, trimmed)
	}
	return fmt.Errorf("gemini API error (%d)", statusCode)
}
