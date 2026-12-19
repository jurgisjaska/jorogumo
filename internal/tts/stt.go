package tts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"time"
)

const (
	// DefaultSTTModel is a compact (~463 MB) 4-bit Whisper Large-v3-Turbo model for Apple Silicon mlx-audio.
	DefaultSTTModel = "mlx-community/whisper-large-v3-turbo-asr-4bit"
	maxSTTAudioSize = 15 * 1024 * 1024 // 15 MiB max audio upload
)

type (
	// TranscribeRequest holds raw recorded audio and optional language/prompt hints for local STT.
	TranscribeRequest struct {
		Audio    []byte
		Filename string
		Language string
		Prompt   string
	}

	// TranscribeResult contains the recognized text and telemetry returned by local mlx-audio STT.
	TranscribeResult struct {
		Text      string `json:"text"`
		Model     string `json:"model"`
		LatencyMs int64  `json:"latency_ms"`
	}
)

// Transcribe sends recorded audio (WAV/MP3/WebM) to the local mlx-audio /v1/audio/transcriptions
// endpoint and returns the transcribed text.
func (s *Service) Transcribe(ctx context.Context, req TranscribeRequest) (TranscribeResult, error) {
	if !s.Enabled() {
		return TranscribeResult{}, errors.New("local speech service is disabled")
	}
	if !IsMLXAudioProvider(s.cfg.Provider) {
		return TranscribeResult{}, errors.New("local STT requires mlx-audio provider")
	}
	if len(req.Audio) == 0 {
		return TranscribeResult{}, errors.New("audio payload is empty")
	}
	if len(req.Audio) > maxSTTAudioSize {
		return TranscribeResult{}, errors.New("audio payload exceeds 15 MB limit")
	}

	model := strings.TrimSpace(s.cfg.STTModel)
	if model == "" {
		model = DefaultSTTModel
	}
	filename := strings.TrimSpace(req.Filename)
	if filename == "" {
		filename = "speech.wav"
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)

	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		return TranscribeResult{}, err
	}
	if _, err := part.Write(req.Audio); err != nil {
		return TranscribeResult{}, err
	}

	_ = writer.WriteField("model", model)
	_ = writer.WriteField("response_format", "json")
	if lang := normalizeSTTLanguage(req.Language); lang != "" {
		_ = writer.WriteField("language", lang)
	}
	if prompt := strings.TrimSpace(req.Prompt); prompt != "" {
		_ = writer.WriteField("prompt", prompt)
	}
	if err := writer.Close(); err != nil {
		return TranscribeResult{}, err
	}

	doneJob := s.beginActivity("Transcribing speech via Whisper...")
	defer doneJob()

	start := time.Now()
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.BaseURL+"/audio/transcriptions", &body)
	if err != nil {
		return TranscribeResult{}, err
	}
	httpReq.Header.Set("Content-Type", writer.FormDataContentType())
	httpReq.Header.Set("Accept", "application/json")
	if s.cfg.APIKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+s.cfg.APIKey)
	}

	resp, err := s.client.Do(httpReq)
	if err != nil {
		return TranscribeResult{}, fmt.Errorf("stt request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errSnippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return TranscribeResult{}, fmt.Errorf("stt service returned %d: %s", resp.StatusCode, strings.TrimSpace(string(errSnippet)))
	}

	rawBody, err := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if err != nil {
		return TranscribeResult{}, fmt.Errorf("failed reading stt response: %w", err)
	}

	var parsed struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(rawBody, &parsed); err != nil {
		return TranscribeResult{}, fmt.Errorf("failed decoding stt response: %w", err)
	}

	text := cleanTranscriptText(parsed.Text)
	return TranscribeResult{
		Text:      text,
		Model:     model,
		LatencyMs: time.Since(start).Milliseconds(),
	}, nil
}

func normalizeSTTLanguage(raw string) string {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if trimmed == "" {
		return ""
	}
	if idx := strings.IndexAny(trimmed, "-_"); idx > 0 {
		trimmed = trimmed[:idx]
	}
	if len(trimmed) < 2 || len(trimmed) > 3 {
		return ""
	}
	return trimmed
}

func cleanTranscriptText(raw string) string {
	text := strings.TrimSpace(raw)
	if text == "" {
		return ""
	}
	// Strip common Whisper silence hallucination tags.
	lower := strings.ToLower(text)
	for _, artifact := range []string{"[blank_audio]", "(silence)", "[silence]", "[inaudible]", "(inaudible)", "thank you.", "thanks for watching."} {
		if lower == artifact {
			return ""
		}
	}
	return strings.Join(strings.Fields(text), " ")
}
