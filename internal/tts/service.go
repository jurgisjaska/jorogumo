package tts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	voiceCacheTTL            = 20 * time.Second
	cloneMaxInternalPause    = 420 * time.Millisecond
	cloneTargetInternalPause = 300 * time.Millisecond
)

type (
	// Config configures the Brain's neural TTS clients (local mlx-audio and optional Kokoro Docker).
	Config struct {
		Enabled       bool
		Provider      string
		BaseURL       string
		APIKey        string
		Model         string
		CloneModel    string
		STTModel      string
		KokoroBaseURL string
		KokoroModel   string
		DefaultVoice  string
		VoicesDir     string
	}

	// BackendStatus summarizes health and voice discovery for a secondary TTS backend (such as Kokoro Docker).
	BackendStatus struct {
		Available  bool        `json:"available"`
		BaseURL    string      `json:"base_url"`
		Model      string      `json:"model"`
		VoiceCount int         `json:"voice_count"`
		Voices     []VoiceInfo `json:"voices"`
		Error      string      `json:"error,omitempty"`
	}

	// VoiceInfo describes a neural voice available on the TTS service.
	VoiceInfo struct {
		ID     string `json:"id"`
		Label  string `json:"label"`
		Lang   string `json:"lang"`
		Gender string `json:"gender,omitempty"`
		Style  string `json:"style,omitempty"`
	}

	// Status summarizes live TTS service health and available capabilities for the Admin SPA.
	Status struct {
		Enabled         bool              `json:"enabled"`
		Available       bool              `json:"available"`
		Busy            bool              `json:"busy"`
		Activity        string            `json:"activity,omitempty"`
		ActiveJobs      int               `json:"active_jobs,omitempty"`
		Provider        string            `json:"provider"`
		BaseURL         string            `json:"base_url"`
		Model           string            `json:"model"`
		CloneModel      string            `json:"clone_model,omitempty"`
		CloneModelReady bool              `json:"clone_model_ready"`
		VoicesDir       string            `json:"voices_dir,omitempty"`
		SupportsCloning bool              `json:"supports_cloning"`
		Managed         bool              `json:"managed"`
		ManagedRunning  bool              `json:"managed_running"`
		VoiceCount      int               `json:"voice_count"`
		Voices          []VoiceInfo       `json:"voices"`
		VoiceSamples    []VoiceSampleInfo `json:"voice_samples"`
		Kokoro          *BackendStatus    `json:"kokoro,omitempty"`
		FXPresets       []FXPresetInfo    `json:"fx_presets"`
		Error           string            `json:"error,omitempty"`
		LastCloneError  string            `json:"last_clone_error,omitempty"`
	}

	// SynthesizeRequest specifies text, target backend provider, neural voice or reference clip, speed, emotion, and FX.
	SynthesizeRequest struct {
		Provider   string    `json:"provider,omitempty"`
		Text       string    `json:"text"`
		Voice      string    `json:"voice,omitempty"`
		RefAudio   string    `json:"ref_audio,omitempty"`
		RefText    string    `json:"ref_text,omitempty"`
		Speed      float64   `json:"speed,omitempty"`
		Expression string    `json:"expression,omitempty"`
		FX         FXProfile `json:"fx"`
	}

	// Service talks to OpenAI-compatible local TTS backends (mlx-audio and Kokoro-FastAPI Docker),
	// applies configurable WAV FX profiles, manages local voice samples, and caches generated clips.
	Service struct {
		cfg     Config
		client  *http.Client
		cache   *AudioCache
		manager *Manager

		mu                sync.RWMutex
		cachedVoices      []VoiceInfo
		cachedAvail       bool
		cachedErr         string
		cachedKokoro      *BackendStatus
		lastCheckedAt     time.Time
		lastKokoroChecked time.Time
		activeJobs        int
		activity          string
		lastCloneErr      string
	}

	openAISpeechPayload struct {
		Model          string  `json:"model"`
		Input          string  `json:"input"`
		Voice          string  `json:"voice,omitempty"`
		Speed          float64 `json:"speed,omitempty"`
		ResponseFormat string  `json:"response_format"`
		LangCode       string  `json:"lang_code,omitempty"`
		RefAudio       string  `json:"ref_audio,omitempty"`
		RefText        string  `json:"ref_text,omitempty"`
	}
)

var curatedKokoroVoices = []VoiceInfo{
	{ID: "am_puck", Label: "Puck (US Male · Expressive)", Lang: "en-US", Gender: "male", Style: "Bright & eager (great for Rocky)"},
	{ID: "am_echo", Label: "Echo (US Male · Crisp)", Lang: "en-US", Gender: "male", Style: "Clean & agile"},
	{ID: "am_onyx", Label: "Onyx (US Male · Deep)", Lang: "en-US", Gender: "male", Style: "Deep & steady (great for TARS)"},
	{ID: "am_adam", Label: "Adam (US Male · Grounded)", Lang: "en-US", Gender: "male", Style: "Calm & direct"},
	{ID: "am_fenrir", Label: "Fenrir (US Male · Bold)", Lang: "en-US", Gender: "male", Style: "Resonant & commanding"},
	{ID: "am_michael", Label: "Michael (US Male · Warm)", Lang: "en-US", Gender: "male", Style: "Friendly narrator"},
	{ID: "am_eric", Label: "Eric (US Male · Conversational)", Lang: "en-US", Gender: "male", Style: "Relaxed & clear"},
	{ID: "bm_george", Label: "George (UK Male · Refined)", Lang: "en-GB", Gender: "male", Style: "Polished British butler (great for J.A.R.V.I.S.)"},
	{ID: "bm_daniel", Label: "Daniel (UK Male · Articulate)", Lang: "en-GB", Gender: "male", Style: "Crisp & formal British"},
	{ID: "bm_lewis", Label: "Lewis (UK Male · Rich)", Lang: "en-GB", Gender: "male", Style: "Warm British baritone"},
	{ID: "bm_fable", Label: "Fable (UK Male · Expressive)", Lang: "en-GB", Gender: "male", Style: "Theatrical storyteller"},
	{ID: "af_heart", Label: "Heart (US Female · Warm)", Lang: "en-US", Gender: "female", Style: "Expressive & friendly"},
	{ID: "af_bella", Label: "Bella (US Female · Smooth)", Lang: "en-US", Gender: "female", Style: "Natural companion"},
	{ID: "af_nova", Label: "Nova (US Female · Bright)", Lang: "en-US", Gender: "female", Style: "Clear & upbeat"},
	{ID: "af_sky", Label: "Sky (US Female · Airy)", Lang: "en-US", Gender: "female", Style: "Gentle & calm"},
	{ID: "bf_emma", Label: "Emma (UK Female · Poised)", Lang: "en-GB", Gender: "female", Style: "Crisp British assistant"},
	{ID: "bf_isabella", Label: "Isabella (UK Female · Classic)", Lang: "en-GB", Gender: "female", Style: "Refined & measured"},
}

// CreateService constructs a neural TTS Service with fast dial timeouts for graceful fallback.
func CreateService(cfg Config) *Service {
	if strings.TrimSpace(cfg.Provider) == "" {
		cfg.Provider = ProviderMLXAudio
	}
	if strings.TrimSpace(cfg.BaseURL) == "" {
		if IsMLXAudioProvider(cfg.Provider) {
			cfg.BaseURL = "http://127.0.0.1:8890/v1"
		} else {
			cfg.BaseURL = "http://localhost:8880/v1"
		}
	}
	cfg.BaseURL = strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if strings.TrimSpace(cfg.Model) == "" {
		if IsMLXAudioProvider(cfg.Provider) {
			cfg.Model = "mlx-community/Kokoro-82M-bf16"
		} else {
			cfg.Model = "kokoro"
		}
	}
	if strings.TrimSpace(cfg.CloneModel) == "" {
		cfg.CloneModel = "mlx-community/chatterbox-turbo-fp16"
	}
	if strings.TrimSpace(cfg.STTModel) == "" {
		cfg.STTModel = DefaultSTTModel
	}
	if strings.TrimSpace(cfg.KokoroBaseURL) == "" {
		if !IsMLXAudioProvider(cfg.Provider) {
			cfg.KokoroBaseURL = cfg.BaseURL
		} else {
			cfg.KokoroBaseURL = "http://localhost:8880/v1"
		}
	}
	cfg.KokoroBaseURL = strings.TrimRight(strings.TrimSpace(cfg.KokoroBaseURL), "/")
	if strings.TrimSpace(cfg.KokoroModel) == "" {
		cfg.KokoroModel = "kokoro"
	}
	if strings.TrimSpace(cfg.DefaultVoice) == "" {
		cfg.DefaultVoice = "am_puck"
	}
	if strings.TrimSpace(cfg.VoicesDir) == "" {
		cfg.VoicesDir = defaultVoicesDir
	}

	transport := &http.Transport{
		DialContext: (&net.Dialer{
			Timeout:   2 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		MaxIdleConns:        16,
		IdleConnTimeout:     60 * time.Second,
		TLSHandshakeTimeout: 3 * time.Second,
	}

	return &Service{
		cfg: cfg,
		client: &http.Client{
			Transport: transport,
			// Allow enough time for one-time Hugging Face weight download (~1.5 GB for cloning models) + Metal warmup.
			Timeout: 5 * time.Minute,
		},
		cache: CreateAudioCache(defaultMaxClips, defaultMaxBytes),
	}
}

// SetManager attaches the optional Brain-managed mlx-audio subprocess supervisor for richer status reporting.
func (s *Service) SetManager(manager *Manager) *Service {
	s.manager = manager
	return s
}

// SetHTTPClient overrides the underlying HTTP client (useful for tests or custom transports).
func (s *Service) SetHTTPClient(client *http.Client) {
	if client != nil {
		s.client = client
	}
}

// Enabled reports whether Brain-side neural TTS is enabled in configuration.
func (s *Service) Enabled() bool {
	return s != nil && s.cfg.Enabled && s.cfg.BaseURL != ""
}

// Synthesize calls the configured OpenAI-compatible TTS backend and applies optional FX DSP.
func (s *Service) Synthesize(ctx context.Context, req SynthesizeRequest) ([]byte, string, error) {
	if !s.Enabled() {
		return nil, "", errors.New("tts service is disabled")
	}

	text := strings.TrimSpace(req.Text)
	if text == "" {
		return nil, "", errors.New("text is required")
	}

	voice := strings.TrimSpace(req.Voice)
	if voice == "" {
		voice = s.cfg.DefaultVoice
	}
	speed := req.Speed
	if speed <= 0 {
		speed = 1.0
	} else if speed < 0.5 {
		speed = 0.5
	} else if speed > 2.0 {
		speed = 2.0
	}

	targetProvider := strings.TrimSpace(req.Provider)
	if targetProvider == "" {
		targetProvider = s.cfg.Provider
	}

	useKokoroDocker := strings.EqualFold(targetProvider, ProviderKokoro)
	baseURL := s.cfg.BaseURL
	model := s.cfg.Model
	if useKokoroDocker && s.cfg.KokoroBaseURL != "" {
		baseURL = s.cfg.KokoroBaseURL
		model = s.cfg.KokoroModel
	}

	payload := openAISpeechPayload{
		Model:          model,
		Input:          ApplyTTSPronunciations(text),
		Voice:          voice,
		Speed:          speed,
		ResponseFormat: "wav",
	}

	if !useKokoroDocker && IsMLXAudioProvider(targetProvider) {
		if refName := strings.TrimSpace(req.RefAudio); refName != "" {
			if absPath, err := s.ResolveVoiceSamplePath(refName); err == nil {
				payload.Model = s.cfg.CloneModel
				donePrep := s.beginActivity("Preparing reference audio clip (" + refName + ")...")
				payload.RefAudio = s.PrepareFastRefAudio(absPath)
				donePrep()
				payload.RefText = strings.TrimSpace(req.RefText)
				// Omit voice when passing ref_audio so both Chatterbox-Turbo and Qwen3-TTS Base accept it.
				payload.Voice = ""
			} else {
				slog.Warn("reference voice clip missing; falling back to preset neural voice", "ref_audio", refName, "error", err)
				s.setLastCloneError("Reference clip \"" + refName + "\" not found in " + s.VoicesDir())
			}
		}

		if payload.RefAudio == "" {
			payload.Voice = formatMLXKokoroVoice(payload.Voice)
			payload.LangCode = kokoroLangCodeForVoice(payload.Voice)
		}
	}

	isCloneReq := payload.RefAudio != ""
	activityLabel := "Synthesizing neural speech..."
	if isCloneReq {
		if isHFModelCached(s.cfg.CloneModel) {
			activityLabel = "Cloning voice via " + shortModelLabel(s.cfg.CloneModel) + "..."
		} else {
			activityLabel = "Downloading & loading " + shortModelLabel(s.cfg.CloneModel) + " (~1.5 GB first run)..."
		}
	}
	doneJob := s.beginActivity(activityLabel)
	defer doneJob()

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, "", err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/audio/speech", bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, "", err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "audio/wav, audio/*")
	if s.cfg.APIKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+s.cfg.APIKey)
	}

	resp, err := s.client.Do(httpReq)
	if err != nil {
		if isCloneReq {
			s.setLastCloneError("Voice cloning request failed: " + err.Error())
		}
		return nil, "", fmt.Errorf("tts request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errSnippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		errText := fmt.Sprintf("tts service returned %d: %s", resp.StatusCode, strings.TrimSpace(string(errSnippet)))
		if isCloneReq {
			s.setLastCloneError(errText)
		}
		return nil, "", errors.New(errText)
	}
	if isCloneReq {
		s.setLastCloneError("")
	}

	audioBytes, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024))
	if err != nil {
		return nil, "", fmt.Errorf("failed reading tts audio: %w", err)
	}
	if len(audioBytes) == 0 {
		return nil, "", errors.New("tts service returned empty audio")
	}

	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "audio/wav"
	}

	if len(audioBytes) >= 12 && string(audioBytes[0:4]) == "RIFF" {
		audioBytes = TrimSilence(audioBytes)
		if isCloneReq {
			audioBytes = ClampInternalSilence(audioBytes, cloneMaxInternalPause, cloneTargetInternalPause)
		}
		if HasActiveFX(req.FX) {
			processed, fxErr := ApplyFXWithEmotion(audioBytes, text, req.Expression, req.FX)
			if fxErr != nil {
				slog.Warn("audio FX post-processing skipped", "preset", req.FX.Preset, "error", fxErr)
			} else {
				audioBytes = processed
				contentType = "audio/wav"
			}
		}
	}

	return audioBytes, contentType, nil
}

// SynthesizeAndStore synthesizes speech with FX, caches it in memory, and returns the clip ID.
func (s *Service) SynthesizeAndStore(ctx context.Context, req SynthesizeRequest) (string, error) {
	audioBytes, contentType, err := s.Synthesize(ctx, req)
	if err != nil {
		return "", err
	}
	return s.cache.Put(audioBytes, contentType), nil
}

// ReserveClip allocates a clip ID for background pipelined synthesis.
func (s *Service) ReserveClip() (string, func(data []byte, contentType string, err error)) {
	return s.cache.Reserve()
}

// GetClip retrieves a cached audio clip by ID without waiting.
func (s *Service) GetClip(id string) (Clip, bool) {
	if s == nil || s.cache == nil {
		return Clip{}, false
	}
	return s.cache.Get(id)
}

// Warmup waits briefly for the local mlx-audio server to become reachable and preloads
// modelName into Apple Silicon memory via POST /v1/models so the first spoken reply does
// not suffer a multi-second cold model-load stall.
func (s *Service) Warmup(ctx context.Context, modelName string) error {
	if !s.Enabled() || !IsMLXAudioProvider(s.cfg.Provider) {
		return nil
	}
	model := strings.TrimSpace(modelName)
	if model == "" {
		return nil
	}

	// Wait up to 20s for managed mlx-audio to finish starting up.
	waitDeadline := time.Now().Add(20 * time.Second)
	ready := false
	for time.Now().Before(waitDeadline) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.cfg.BaseURL+"/models", nil)
		if err == nil {
			if s.cfg.APIKey != "" {
				req.Header.Set("Authorization", "Bearer "+s.cfg.APIKey)
			}
			resp, err := s.client.Do(req)
			if err == nil {
				_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
				_ = resp.Body.Close()
				if resp.StatusCode >= 200 && resp.StatusCode < 300 {
					ready = true
					break
				}
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	if !ready {
		return errors.New("mlx-audio server did not become ready for warmup")
	}

	done := s.beginActivity("Warming up " + shortModelLabel(model) + "...")
	defer done()

	endpoint := s.cfg.BaseURL + "/models?model_name=" + url.QueryEscape(model)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, nil)
	if err != nil {
		return err
	}
	if s.cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+s.cfg.APIKey)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("tts warmup failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("tts warmup returned %d", resp.StatusCode)
	}
	slog.Info("pre-warmed local TTS model", "model", model)
	return nil
}

// GetClipWait retrieves a clip by ID, waiting if it is currently being synthesized in the background.
func (s *Service) GetClipWait(ctx context.Context, id string) (Clip, bool) {
	if s == nil || s.cache == nil {
		return Clip{}, false
	}
	return s.cache.GetWait(ctx, id)
}

// beginActivity increments the active job counter and updates the live activity description.
func (s *Service) beginActivity(label string) func() {
	if s == nil {
		return func() {}
	}
	s.mu.Lock()
	s.activeJobs++
	if strings.TrimSpace(label) != "" {
		s.activity = strings.TrimSpace(label)
	}
	s.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			s.mu.Lock()
			if s.activeJobs > 0 {
				s.activeJobs--
			}
			if s.activeJobs == 0 {
				s.activity = ""
			}
			s.mu.Unlock()
		})
	}
}

func (s *Service) setLastCloneError(msg string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.lastCloneErr = strings.TrimSpace(msg)
	s.mu.Unlock()
}

func shortModelLabel(modelID string) string {
	trimmed := strings.TrimSpace(modelID)
	if idx := strings.LastIndex(trimmed, "/"); idx >= 0 && idx+1 < len(trimmed) {
		return trimmed[idx+1:]
	}
	if trimmed == "" {
		return "voice cloning model"
	}
	return trimmed
}

func isHFModelCached(modelID string) bool {
	trimmed := strings.TrimSpace(modelID)
	if trimmed == "" {
		return false
	}
	hubDir := strings.TrimSpace(os.Getenv("HF_HUB_CACHE"))
	if hubDir == "" {
		hfHome := strings.TrimSpace(os.Getenv("HF_HOME"))
		if hfHome != "" {
			hubDir = filepath.Join(hfHome, "hub")
		} else if home, err := os.UserHomeDir(); err == nil && home != "" {
			hubDir = filepath.Join(home, ".cache", "huggingface", "hub")
		}
	}
	if hubDir == "" {
		return false
	}
	cacheName := "models--" + strings.ReplaceAll(trimmed, "/", "--")
	info, err := os.Stat(filepath.Join(hubDir, cacheName))
	return err == nil && info.IsDir()
}

// Status checks live availability and discovers available voices and local cloning samples.
func (s *Service) Status(ctx context.Context) Status {
	isMLX := IsMLXAudioProvider(s.cfg.Provider)
	samples := s.ListVoiceSamples()
	s.mu.RLock()
	activeJobs := s.activeJobs
	activity := s.activity
	lastCloneErr := s.lastCloneErr
	s.mu.RUnlock()

	st := Status{
		Enabled:         s.Enabled(),
		Busy:            activeJobs > 0,
		Activity:        activity,
		ActiveJobs:      activeJobs,
		Provider:        s.cfg.Provider,
		BaseURL:         s.cfg.BaseURL,
		Model:           s.cfg.Model,
		CloneModel:      s.cfg.CloneModel,
		CloneModelReady: isMLX && isHFModelCached(s.cfg.CloneModel),
		VoicesDir:       s.VoicesDir(),
		SupportsCloning: isMLX,
		Managed:         s.manager != nil && s.manager.Managed(),
		ManagedRunning:  s.manager != nil && s.manager.Running(),
		Voices:          append([]VoiceInfo(nil), curatedKokoroVoices...),
		VoiceSamples:    samples,
		FXPresets:       SupportedFXPresets(),
		LastCloneError:  lastCloneErr,
	}
	if !st.Enabled {
		st.VoiceCount = len(st.Voices)
		return st
	}

	s.mu.RLock()
	// Use a short cache TTL when offline or busy so boot/job completion shows up quickly in the Admin UI.
	ttl := voiceCacheTTL
	if !s.cachedAvail || activeJobs > 0 {
		ttl = 2 * time.Second
	}
	fresh := time.Since(s.lastCheckedAt) < ttl && !s.lastCheckedAt.IsZero()
	if fresh {
		st.Available = s.cachedAvail || activeJobs > 0
		st.Error = s.cachedErr
		if !st.Available && st.ManagedRunning && st.Activity == "" {
			st.Busy = true
			st.Activity = "Starting local mlx-audio server..."
		}
		if len(s.cachedVoices) > 0 {
			st.Voices = append([]VoiceInfo(nil), s.cachedVoices...)
		}
		if s.cachedKokoro != nil {
			cp := *s.cachedKokoro
			cp.Voices = append([]VoiceInfo(nil), s.cachedKokoro.Voices...)
			st.Kokoro = &cp
		}
		st.VoiceCount = len(st.Voices)
		s.mu.RUnlock()
		return st
	}
	s.mu.RUnlock()

	checkCtx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()

	var (
		discovered []VoiceInfo
		avail      bool
		errMsg     string
		kokoroSt   *BackendStatus
		wg         sync.WaitGroup
	)

	wg.Add(1)
	go func() {
		defer wg.Done()
		discovered, avail, errMsg = s.fetchRemoteVoices(checkCtx)
		// Do not report MLX-Audio as offline when it is simply busy running GPU synthesis/cloning.
		if !avail && activeJobs > 0 && (s.manager == nil || !s.manager.Managed() || s.manager.Running()) {
			avail = true
			errMsg = ""
		}
		if !avail && s.manager != nil {
			if mgrErr := s.manager.LastError(); mgrErr != "" {
				errMsg = mgrErr
			} else if s.manager.Running() {
				errMsg = "Starting local mlx-audio server..."
			}
		}
	}()

	if s.cfg.KokoroBaseURL != "" && (isMLX || s.cfg.KokoroBaseURL != s.cfg.BaseURL) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			kVoices, kAvail, kErr := s.fetchKokoroVoices(checkCtx, s.cfg.KokoroBaseURL)
			kokoroSt = &BackendStatus{
				Available:  kAvail,
				BaseURL:    s.cfg.KokoroBaseURL,
				Model:      s.cfg.KokoroModel,
				VoiceCount: len(kVoices),
				Voices:     kVoices,
				Error:      kErr,
			}
		}()
	}

	wg.Wait()

	if kokoroSt == nil && !isMLX {
		kokoroSt = &BackendStatus{
			Available:  avail,
			BaseURL:    s.cfg.BaseURL,
			Model:      s.cfg.Model,
			VoiceCount: len(discovered),
			Voices:     append([]VoiceInfo(nil), discovered...),
			Error:      errMsg,
		}
	}

	s.mu.Lock()
	s.cachedAvail = avail
	s.cachedErr = errMsg
	s.cachedVoices = discovered
	s.cachedKokoro = kokoroSt
	s.lastCheckedAt = time.Now()
	s.lastKokoroChecked = s.lastCheckedAt
	s.mu.Unlock()

	st.Available = avail || activeJobs > 0
	st.Error = errMsg
	if !st.Available && st.ManagedRunning && st.Activity == "" {
		st.Busy = true
		st.Activity = "Starting local mlx-audio server..."
	}
	if len(discovered) > 0 {
		st.Voices = discovered
	}
	if kokoroSt != nil {
		cp := *kokoroSt
		cp.Voices = append([]VoiceInfo(nil), kokoroSt.Voices...)
		st.Kokoro = &cp
	}
	st.VoiceCount = len(st.Voices)
	return st
}

func (s *Service) fetchRemoteVoices(ctx context.Context) ([]VoiceInfo, bool, string) {
	if IsMLXAudioProvider(s.cfg.Provider) {
		return s.checkMLXAudioHealth(ctx)
	}
	return s.fetchKokoroVoices(ctx, s.cfg.BaseURL)
}

func (s *Service) fetchKokoroVoices(ctx context.Context, baseURL string) ([]VoiceInfo, bool, string) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(baseURL, "/")+"/audio/voices", nil)
	if err != nil {
		return append([]VoiceInfo(nil), curatedKokoroVoices...), false, err.Error()
	}
	httpReq.Header.Set("Accept", "application/json")
	if s.cfg.APIKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+s.cfg.APIKey)
	}

	resp, err := s.client.Do(httpReq)
	if err != nil {
		return append([]VoiceInfo(nil), curatedKokoroVoices...), false, "TTS service offline (start with `make up` or `make up-tts`)"
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return append([]VoiceInfo(nil), curatedKokoroVoices...), false, fmt.Sprintf("TTS service returned HTTP %d", resp.StatusCode)
	}

	var parsed struct {
		Voices []string `json:"voices"`
		Data   []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 512*1024)).Decode(&parsed); err != nil {
		return append([]VoiceInfo(nil), curatedKokoroVoices...), true, ""
	}

	rawIDs := parsed.Voices
	if len(rawIDs) == 0 && len(parsed.Data) > 0 {
		rawIDs = make([]string, 0, len(parsed.Data))
		for _, item := range parsed.Data {
			rawIDs = append(rawIDs, item.ID)
		}
	}
	if len(rawIDs) == 0 {
		return append([]VoiceInfo(nil), curatedKokoroVoices...), true, ""
	}

	curatedByID := make(map[string]VoiceInfo, len(curatedKokoroVoices))
	for _, v := range curatedKokoroVoices {
		curatedByID[v.ID] = v
	}

	out := make([]VoiceInfo, 0, len(rawIDs))
	seen := make(map[string]struct{}, len(rawIDs))
	for _, rawID := range rawIDs {
		id := strings.TrimSpace(rawID)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		if info, ok := curatedByID[id]; ok {
			out = append(out, info)
			continue
		}
		out = append(out, describeVoiceID(id))
	}

	slices.SortFunc(out, func(a, b VoiceInfo) int {
		aCurated := 1
		bCurated := 1
		if _, ok := curatedByID[a.ID]; ok {
			aCurated = 0
		}
		if _, ok := curatedByID[b.ID]; ok {
			bCurated = 0
		}
		if aCurated != bCurated {
			return aCurated - bCurated
		}
		return strings.Compare(a.ID, b.ID)
	})

	return out, true, ""
}

func (s *Service) checkMLXAudioHealth(ctx context.Context) ([]VoiceInfo, bool, string) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, s.cfg.BaseURL+"/models", nil)
	if err != nil {
		return append([]VoiceInfo(nil), curatedKokoroVoices...), false, err.Error()
	}
	httpReq.Header.Set("Accept", "application/json")
	if s.cfg.APIKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+s.cfg.APIKey)
	}

	resp, err := s.client.Do(httpReq)
	if err != nil {
		return append([]VoiceInfo(nil), curatedKokoroVoices...), false, "mlx-audio offline (run `make install-tts` and restart Brain)"
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return append([]VoiceInfo(nil), curatedKokoroVoices...), false, fmt.Sprintf("mlx-audio returned HTTP %d", resp.StatusCode)
	}

	return append([]VoiceInfo(nil), curatedKokoroVoices...), true, ""
}

// formatMLXKokoroVoice translates Kokoro-FastAPI weighted blends (e.g. "am_puck(2)+am_echo(1)")
// into mlx-audio's comma-separated voice list ("am_puck,am_puck,am_echo") so blends work seamlessly.
func formatMLXKokoroVoice(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "am_puck"
	}
	if !strings.ContainsAny(trimmed, "+(") {
		return trimmed
	}

	parts := strings.Split(trimmed, "+")
	expanded := make([]string, 0, len(parts)*2)
	for _, part := range parts {
		token := strings.TrimSpace(part)
		if token == "" {
			continue
		}
		weight := 1
		if openIdx := strings.IndexByte(token, '('); openIdx != -1 {
			if closeIdx := strings.IndexByte(token[openIdx:], ')'); closeIdx != -1 {
				wStr := strings.TrimSpace(token[openIdx+1 : openIdx+closeIdx])
				if parsed, err := strconv.Atoi(wStr); err == nil && parsed > 0 {
					if parsed > 5 {
						parsed = 5
					}
					weight = parsed
				}
			}
			token = strings.TrimSpace(token[:openIdx])
		}
		if token == "" {
			continue
		}
		for i := 0; i < weight; i++ {
			expanded = append(expanded, token)
		}
	}
	if len(expanded) == 0 {
		return "am_puck"
	}
	return strings.Join(expanded, ",")
}

func kokoroLangCodeForVoice(voice string) string {
	first := strings.TrimSpace(voice)
	if idx := strings.IndexAny(first, ",+("); idx != -1 {
		first = strings.TrimSpace(first[:idx])
	}
	if len(first) >= 3 && first[2] == '_' {
		switch first[0] {
		case 'a', 'b', 'e', 'f', 'h', 'i', 'j', 'p', 'z':
			return string(first[0])
		}
	}
	return "a"
}

func describeVoiceID(id string) VoiceInfo {
	lang := "en-US"
	gender := ""
	region := ""

	if len(id) >= 3 && id[2] == '_' {
		switch id[0] {
		case 'a':
			lang, region = "en-US", "US"
		case 'b':
			lang, region = "en-GB", "UK"
		case 'e':
			lang, region = "es-ES", "ES"
		case 'f':
			lang, region = "fr-FR", "FR"
		case 'h':
			lang, region = "hi-IN", "HI"
		case 'i':
			lang, region = "it-IT", "IT"
		case 'j':
			lang, region = "ja-JP", "JP"
		case 'p':
			lang, region = "pt-BR", "PT"
		case 'z':
			lang, region = "zh-CN", "ZH"
		}
		switch id[1] {
		case 'm':
			gender = "male"
		case 'f':
			gender = "female"
		}
	}

	namePart := id
	if idx := strings.IndexByte(id, '_'); idx != -1 && idx+1 < len(id) {
		namePart = id[idx+1:]
	}
	if len(namePart) > 0 {
		namePart = strings.ToUpper(namePart[:1]) + namePart[1:]
	}

	label := namePart
	if region != "" && gender != "" {
		gLabel := strings.ToUpper(gender[:1]) + gender[1:]
		label = fmt.Sprintf("%s (%s %s)", namePart, region, gLabel)
	}

	return VoiceInfo{
		ID:     id,
		Label:  label,
		Lang:   lang,
		Gender: gender,
	}
}
