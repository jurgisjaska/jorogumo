package runtime

import (
	"cmp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jurgisjaska/jorogumo/internal/hardware"
)

const (
	maxInteractionHistory = 50
	maxSpeechHistory      = 25
	defaultVoiceLang      = "en-US"
	defaultVoiceRate      = 1.0
	defaultVoicePitch     = 1.0
	minVoiceFactor        = 0.5
	maxVoiceFactor        = 2.0

	VoiceEngineDevice = "device"
	VoiceEngineTTS    = "tts"
	VoiceEngineKokoro = "kokoro"
)

type (
	// DeviceVoice describes a TTS voice reported by a connected browser or Android device.
	DeviceVoice struct {
		Name    string `json:"name"`
		Lang    string `json:"lang"`
		Local   bool   `json:"local,omitempty"`
		Default bool   `json:"default,omitempty"`
	}

	// VoiceFXConfig configures post-processing audio effects (e.g. Rocky's musical chords, TARS intercom, J.A.R.V.I.S. sheen).
	VoiceFXConfig struct {
		Preset        string  `json:"preset,omitempty"`
		MusicalChords bool    `json:"musical_chords,omitempty"`
		ChordVolume   float64 `json:"chord_volume,omitempty"`
		Metallic      float64 `json:"metallic,omitempty"`
		RadioFilter   float64 `json:"radio_filter,omitempty"`
		Reverb        float64 `json:"reverb,omitempty"`
		PitchShift    float64 `json:"pitch_shift,omitempty"`
	}

	// VoiceConfig controls how connected devices or the Brain TTS service synthesize spoken replies.
	VoiceConfig struct {
		Enabled  bool           `json:"enabled"`
		Engine   string         `json:"engine,omitempty"`
		TTSVoice string         `json:"tts_voice,omitempty"`
		RefAudio string         `json:"ref_audio,omitempty"`
		RefText  string         `json:"ref_text,omitempty"`
		Rate     float64        `json:"rate"`
		Pitch    float64        `json:"pitch"`
		Lang     string         `json:"lang"`
		Voice    string         `json:"voice,omitempty"`
		FX       *VoiceFXConfig `json:"fx,omitempty"`
	}

	// EmotionConfig controls how the local ONNX emotion model shapes a character's expressions and voice.
	EmotionConfig struct {
		Enabled          bool              `json:"enabled"`
		Expressiveness   float64           `json:"expressiveness"`
		NeutralToDefault bool              `json:"neutral_to_default"`
		ModulateVoice    bool              `json:"modulate_voice"`
		Remap            map[string]string `json:"remap,omitempty"`
	}

	// CharacterConfig holds a character profile and live hot-reloadable configuration.
	CharacterConfig struct {
		ID                string            `json:"id,omitempty"`
		Slug              string            `json:"slug,omitempty"`
		Name              string            `json:"name"`
		Persona           string            `json:"persona"`
		SystemPrompt      string            `json:"system_prompt"`
		ModelProvider     string            `json:"model_provider,omitempty"`
		Model             string            `json:"model"`
		Temperature       float64           `json:"temperature"`
		DefaultExpression string            `json:"default_expression,omitempty"`
		Expression        string            `json:"expression"`
		Speaking          bool              `json:"speaking"`
		Voice             *VoiceConfig      `json:"voice,omitempty"`
		Emotion           *EmotionConfig    `json:"emotion,omitempty"`
		Prompts           map[string]string `json:"prompts"`
		IsActive          bool              `json:"is_active,omitempty"`
		UpdatedAt         time.Time         `json:"updated_at"`
	}

	// SpeechSegment pairs a spoken sentence or clause with its facial expression and optional Brain TTS audio URL.
	SpeechSegment struct {
		Text       string `json:"text"`
		Expression string `json:"expression"`
		AudioURL   string `json:"audio_url,omitempty"`
	}

	// SpeechUtterance represents a spoken output queued for connected devices to read aloud.
	SpeechUtterance struct {
		ID             uint64          `json:"id"`
		Text           string          `json:"text"`
		Expression     string          `json:"expression"`
		AudioURL       string          `json:"audio_url,omitempty"`
		Segments       []SpeechSegment `json:"segments,omitempty"`
		Voice          *VoiceConfig    `json:"voice,omitempty"`
		Source         string          `json:"source,omitempty"`
		DeviceID       string          `json:"device_id,omitempty"`
		TargetDeviceID string          `json:"target_device_id,omitempty"`
		Heard          string          `json:"heard,omitempty"`
		PromptChars    int             `json:"prompt_chars,omitempty"`
		Provider       string          `json:"provider,omitempty"`
		Model          string          `json:"model,omitempty"`
		LatencyMs      int64           `json:"latency_ms,omitempty"`
		Interrupt      bool            `json:"interrupt"`
		ExpectFollowUp bool            `json:"expect_follow_up,omitempty"`
		CreatedAt      time.Time       `json:"created_at"`
	}

	// SpeechState exposes the live speech sequence cursor and recent utterances for device playback.
	SpeechState struct {
		InitialID  uint64            `json:"initial_id,omitempty"`
		LatestID   uint64            `json:"latest_id"`
		StopSeq    uint64            `json:"stop_seq"`
		Utterances []SpeechUtterance `json:"utterances"`
	}

	// DeviceHeartbeat represents a live connected device (Android phone, Raspberry Pi, or desktop node).
	DeviceHeartbeat struct {
		ID           string        `json:"id"`
		Name         string        `json:"name"`
		Type         string        `json:"type"`
		Status       string        `json:"status"`
		Expression   string        `json:"expression"`
		Capabilities []string      `json:"capabilities,omitempty"`
		Voices       []DeviceVoice `json:"voices,omitempty"`
		LastSeenAt   time.Time     `json:"last_seen_at"`
	}

	// InteractionLog records a single prompt/response turn for live dashboard monitoring.
	InteractionLog struct {
		Timestamp         time.Time `json:"timestamp"`
		CharacterID       string    `json:"character_id,omitempty"`
		CharacterName     string    `json:"character_name,omitempty"`
		SpeakerID         string    `json:"speaker_id,omitempty"`
		SpeakerName       string    `json:"speaker_name,omitempty"`
		SpeakerConfidence float64   `json:"speaker_confidence,omitempty"`
		DeviceID          string    `json:"device_id,omitempty"`
		UserInput         string    `json:"user_input"`
		Response          string    `json:"response"`
		Expression        string    `json:"expression"`
		ToolsUsed         []string  `json:"tools_used,omitempty"`
		PromptChars       int       `json:"prompt_chars,omitempty"`
		Provider          string    `json:"provider,omitempty"`
		Model             string    `json:"model,omitempty"`
		LatencyMs         int64     `json:"latency_ms"`
	}

	// Snapshot provides a read-only view of Jorogumo's live state for the admin dashboard and API.
	Snapshot struct {
		StartedAt     time.Time         `json:"started_at"`
		Character     CharacterConfig   `json:"character"`
		Characters    []CharacterConfig `json:"characters"`
		Household     []HouseholdMember `json:"household,omitempty"`
		ActiveSpeaker *ActiveSpeaker    `json:"active_speaker,omitempty"`
		VoiceIDReady  bool              `json:"voice_id_ready"`
		Devices       []DeviceHeartbeat `json:"devices"`
		Interactions  []InteractionLog  `json:"interactions"`
		Speech        SpeechState       `json:"speech"`
	}

	// State is a concurrency-safe store for on-the-fly configuration updates and live telemetry.
	State struct {
		mu              sync.RWMutex
		startedAt       time.Time
		character       CharacterConfig
		characters      []CharacterConfig
		household       []HouseholdMember
		activeSpeaker   *ActiveSpeaker
		devices         map[string]DeviceHeartbeat
		interactions    []InteractionLog
		bootSpeechSeq   uint64
		speechSeq       uint64
		stopSeq         uint64
		utterances      []SpeechUtterance
		onSpeechPersist func(characterID string, utterance SpeechUtterance)
		subscribers     map[uint64]chan struct{}
		nextSubID       uint64
		done            chan struct{}
		closeOnce       sync.Once
	}
)

// CreateState creates a live runtime State seeded with the starter character library.
func CreateState(model string) *State {
	if model == "" {
		model = "local-mock"
	}

	now := time.Now().UTC()
	starter := DefaultCharacters(model)
	active := cloneCharacter(starter[0])
	active.Expression = hardware.ExpressionIdle
	active.Speaking = false

	return &State{
		startedAt:    now,
		character:    active,
		characters:   starter,
		household:    DefaultHousehold(),
		devices:      make(map[string]DeviceHeartbeat),
		interactions: make([]InteractionLog, 0, maxInteractionHistory),
		utterances:   make([]SpeechUtterance, 0, maxSpeechHistory),
		subscribers:  make(map[uint64]chan struct{}),
		done:         make(chan struct{}),
	}
}

func cloneCharacter(src CharacterConfig) CharacterConfig {
	cp := src
	cp.Prompts = make(map[string]string, len(src.Prompts))
	for k, v := range src.Prompts {
		cp.Prompts[k] = v
	}
	if src.Voice != nil {
		voiceCopy := *src.Voice
		if src.Voice.FX != nil {
			fxCopy := *src.Voice.FX
			voiceCopy.FX = &fxCopy
		}
		cp.Voice = &voiceCopy
	} else {
		cp.Voice = &VoiceConfig{
			Enabled: true,
			Engine:  VoiceEngineDevice,
			Rate:    defaultVoiceRate,
			Pitch:   defaultVoicePitch,
			Lang:    defaultVoiceLang,
		}
	}
	if src.Emotion != nil {
		emCopy := *src.Emotion
		if len(src.Emotion.Remap) > 0 {
			emCopy.Remap = make(map[string]string, len(src.Emotion.Remap))
			for k, v := range src.Emotion.Remap {
				emCopy.Remap[k] = v
			}
		}
		cp.Emotion = &emCopy
	} else {
		cp.Emotion = DefaultEmotionConfig()
	}
	return cp
}

func clampVoiceFactor(v, fallback float64) float64 {
	if v <= 0 {
		return fallback
	}
	if v < minVoiceFactor {
		return minVoiceFactor
	}
	if v > maxVoiceFactor {
		return maxVoiceFactor
	}
	return v
}

func (s *State) notifyLocked() {
	for _, ch := range s.subscribers {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// Subscribe registers a listener notified whenever live runtime state changes.
func (s *State) Subscribe() (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)

	s.mu.Lock()
	s.nextSubID++
	id := s.nextSubID
	s.subscribers[id] = ch
	s.mu.Unlock()

	unsubscribe := func() {
		s.mu.Lock()
		delete(s.subscribers, id)
		s.mu.Unlock()
	}

	return ch, unsubscribe
}

// Close signals long-lived subscribers (such as SSE streams) that the server is shutting down.
func (s *State) Close() {
	s.closeOnce.Do(func() {
		close(s.done)
	})
}

// Done returns a channel that is closed when Close is called.
func (s *State) Done() <-chan struct{} {
	return s.done
}

// Character returns a copy of the active live character configuration.
func (s *State) Character() CharacterConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return cloneCharacter(s.character)
}

// UpdateCharacter updates character and prompt settings on the fly.
func (s *State) UpdateCharacter(update CharacterConfig) CharacterConfig {
	s.mu.Lock()
	defer s.mu.Unlock()

	if update.Name != "" {
		s.character.Name = update.Name
	}
	if update.Persona != "" {
		s.character.Persona = update.Persona
	}
	if update.SystemPrompt != "" {
		s.character.SystemPrompt = update.SystemPrompt
	}
	if update.ModelProvider != "" {
		s.character.ModelProvider = update.ModelProvider
	}
	if update.Model != "" {
		s.character.Model = update.Model
	}
	if update.Temperature >= 0 && update.Temperature <= 2 {
		s.character.Temperature = update.Temperature
	}
	if strings.TrimSpace(update.DefaultExpression) != "" {
		s.character.DefaultExpression = hardware.NormalizeExpression(update.DefaultExpression)
	}
	if strings.TrimSpace(update.Expression) != "" {
		s.character.Expression = hardware.NormalizeExpression(update.Expression)
	}
	if update.Voice != nil {
		s.character.Voice = normalizeVoiceConfig(update.Voice, s.character.Voice)
	}
	if update.Emotion != nil {
		s.character.Emotion = normalizeEmotionConfig(update.Emotion, s.character.Emotion)
	}
	if update.Prompts != nil {
		if s.character.Prompts == nil {
			s.character.Prompts = make(map[string]string)
		}
		for k, v := range update.Prompts {
			s.character.Prompts[k] = v
		}
	}
	s.character.UpdatedAt = time.Now().UTC()

	// Mirror live updates back into the active library entry so both stay consistent.
	if idx := s.findCharacterIndexLocked(s.character.ID); idx != -1 {
		synced := cloneCharacter(s.character)
		synced.IsActive = true
		s.characters[idx] = synced
	}
	s.notifyLocked()

	return cloneCharacter(s.character)
}

// SetExpression updates the active character expression across live state.
func (s *State) SetExpression(expression string) {
	if strings.TrimSpace(expression) == "" {
		return
	}
	normalized := hardware.NormalizeExpression(expression)
	s.mu.Lock()
	s.character.Expression = normalized
	s.character.Speaking = normalized == hardware.ExpressionSpeaking
	s.character.UpdatedAt = time.Now().UTC()
	s.notifyLocked()
	s.mu.Unlock()
}

// SetExpressionState updates both the active character expression and live speaking flag so
// clients can render emotion + talking simultaneously.
func (s *State) SetExpressionState(expression string, speaking bool) {
	s.mu.Lock()
	if strings.TrimSpace(expression) != "" {
		s.character.Expression = hardware.NormalizeExpression(expression)
	}
	s.character.Speaking = speaking || s.character.Expression == hardware.ExpressionSpeaking
	s.character.UpdatedAt = time.Now().UTC()
	s.notifyLocked()
	s.mu.Unlock()
}

// NormalizeTargetDeviceID canonicalizes a target device ID, treating empty or "all" as broadcast.
func NormalizeTargetDeviceID(target string) string {
	trimmed := strings.TrimSpace(target)
	if trimmed == "" || strings.EqualFold(trimmed, "all") {
		return ""
	}
	return trimmed
}

// SetSpeechPersistence registers a callback invoked after every EnqueueSpeech so the Brain
// can persist each newly spoken utterance to MariaDB without holding State locks during DB I/O.
func (s *State) SetSpeechPersistence(fn func(characterID string, utterance SpeechUtterance)) {
	s.mu.Lock()
	s.onSpeechPersist = fn
	s.mu.Unlock()
}

// LoadSpeechHistory hydrates historical utterances on startup (typically from MariaDB) and advances
// the boot speech watermark so connected devices do not auto-replay pre-restart utterances.
func (s *State) LoadSpeechHistory(entries []SpeechUtterance) {
	if len(entries) == 0 {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if len(entries) > maxSpeechHistory {
		entries = entries[len(entries)-maxSpeechHistory:]
	}

	loaded := make([]SpeechUtterance, 0, len(entries))
	var maxID uint64
	for _, raw := range entries {
		u := cloneUtteranceForHistory(raw)
		if strings.TrimSpace(u.Text) == "" {
			continue
		}
		if u.ID <= maxID {
			maxID++
			u.ID = maxID
		} else {
			maxID = u.ID
		}
		loaded = append(loaded, u)
	}
	if len(loaded) == 0 {
		return
	}

	s.utterances = loaded
	s.speechSeq = maxID
	s.bootSpeechSeq = maxID
	s.notifyLocked()
}

func cloneUtteranceForHistory(src SpeechUtterance) SpeechUtterance {
	u := src
	u.Text = strings.TrimSpace(u.Text)
	u.AudioURL = ""
	if len(src.Segments) > 0 {
		segs := make([]SpeechSegment, len(src.Segments))
		for i, seg := range src.Segments {
			segs[i] = SpeechSegment{
				Text:       strings.TrimSpace(seg.Text),
				Expression: seg.Expression,
			}
		}
		u.Segments = segs
	}
	if src.Voice != nil {
		v := *src.Voice
		if src.Voice.FX != nil {
			fx := *src.Voice.FX
			v.FX = &fx
		}
		u.Voice = &v
	}
	return u
}

// EnqueueSpeech appends a spoken utterance for connected devices to read aloud.
func (s *State) EnqueueSpeech(utterance SpeechUtterance) SpeechUtterance {
	text := strings.TrimSpace(utterance.Text)
	if text == "" {
		return SpeechUtterance{}
	}

	s.mu.Lock()

	s.speechSeq++
	utterance.ID = s.speechSeq
	utterance.Text = text
	utterance.AudioURL = strings.TrimSpace(utterance.AudioURL)
	utterance.TargetDeviceID = NormalizeTargetDeviceID(utterance.TargetDeviceID)

	if strings.TrimSpace(utterance.Expression) != "" {
		utterance.Expression = hardware.NormalizeExpression(utterance.Expression)
	} else if s.character.Expression != "" {
		utterance.Expression = s.character.Expression
	} else {
		utterance.Expression = hardware.ExpressionIdle
	}

	if len(utterance.Segments) > 0 {
		cleanSegments := make([]SpeechSegment, 0, len(utterance.Segments))
		for _, seg := range utterance.Segments {
			segText := strings.TrimSpace(seg.Text)
			if segText == "" {
				continue
			}
			segExpr := utterance.Expression
			if strings.TrimSpace(seg.Expression) != "" {
				segExpr = hardware.NormalizeExpression(seg.Expression)
			}
			cleanSegments = append(cleanSegments, SpeechSegment{
				Text:       segText,
				Expression: segExpr,
				AudioURL:   strings.TrimSpace(seg.AudioURL),
			})
		}
		utterance.Segments = cleanSegments
	}

	if utterance.Voice != nil {
		utterance.Voice = normalizeVoiceConfig(utterance.Voice, nil)
	}

	if utterance.CreatedAt.IsZero() {
		utterance.CreatedAt = time.Now().UTC()
	}

	s.utterances = append(s.utterances, utterance)
	if len(s.utterances) > maxSpeechHistory {
		s.utterances = s.utterances[len(s.utterances)-maxSpeechHistory:]
	}

	persistFn := s.onSpeechPersist
	persistCharID := s.character.ID
	var persistCopy SpeechUtterance
	if persistFn != nil {
		persistCopy = cloneUtteranceForHistory(utterance)
	}

	s.notifyLocked()
	s.mu.Unlock()

	if persistFn != nil {
		persistFn(persistCharID, persistCopy)
	}

	return utterance
}

// StopSpeech signals all connected devices to cancel active speech playback.
func (s *State) StopSpeech() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.stopSeq++
	s.character.Speaking = false
	if s.character.Expression == hardware.ExpressionSpeaking {
		s.character.Expression = hardware.ExpressionIdle
	}
	s.character.UpdatedAt = time.Now().UTC()
	s.notifyLocked()

	return s.stopSeq
}

// UpsertDevice registers or refreshes a device heartbeat.
func (s *State) UpsertDevice(hb DeviceHeartbeat) DeviceHeartbeat {
	s.mu.Lock()
	defer s.mu.Unlock()

	if hb.Status == "" {
		hb.Status = "online"
	}
	if hb.Expression == "" {
		hb.Expression = s.character.Expression
	}
	if len(hb.Voices) > 0 {
		cleanVoices := make([]DeviceVoice, 0, min(len(hb.Voices), 200))
		for _, v := range hb.Voices {
			name := strings.TrimSpace(v.Name)
			if name == "" {
				continue
			}
			cleanVoices = append(cleanVoices, DeviceVoice{
				Name:    name,
				Lang:    strings.TrimSpace(v.Lang),
				Local:   v.Local,
				Default: v.Default,
			})
			if len(cleanVoices) >= 200 {
				break
			}
		}
		hb.Voices = cleanVoices
	} else if existing, ok := s.devices[hb.ID]; ok && len(existing.Voices) > 0 {
		hb.Voices = append([]DeviceVoice(nil), existing.Voices...)
	}
	hb.LastSeenAt = time.Now().UTC()
	s.devices[hb.ID] = hb
	s.notifyLocked()
	return hb
}

func (s *State) characterNameByIDLocked(id string) string {
	trimmed := strings.TrimSpace(id)
	if trimmed == "" {
		return ""
	}
	if idx := s.findCharacterIndexLocked(trimmed); idx != -1 {
		return s.characters[idx].Name
	}
	if s.character.ID == trimmed || strings.EqualFold(s.character.Slug, trimmed) {
		return s.character.Name
	}
	return ""
}

// RecordInteraction appends an interaction entry to the bounded history buffer.
func (s *State) RecordInteraction(entry InteractionLog) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if entry.Timestamp.IsZero() {
		entry.Timestamp = time.Now().UTC()
	}
	entry.CharacterID = strings.TrimSpace(entry.CharacterID)
	entry.CharacterName = strings.TrimSpace(entry.CharacterName)
	if entry.CharacterID == "" && entry.CharacterName == "" {
		entry.CharacterID = s.character.ID
		entry.CharacterName = s.character.Name
	} else if entry.CharacterName == "" {
		entry.CharacterName = s.characterNameByIDLocked(entry.CharacterID)
	}
	s.interactions = append(s.interactions, entry)
	if len(s.interactions) > maxInteractionHistory {
		s.interactions = s.interactions[len(s.interactions)-maxInteractionHistory:]
	}
	s.notifyLocked()
}

// LoadInteractions replaces the in-memory interaction buffer (typically hydrated from MariaDB on startup).
func (s *State) LoadInteractions(entries []InteractionLog) {
	if len(entries) == 0 {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if len(entries) > maxInteractionHistory {
		entries = entries[len(entries)-maxInteractionHistory:]
	}
	loaded := make([]InteractionLog, len(entries))
	copy(loaded, entries)
	for i := range loaded {
		loaded[i].CharacterID = strings.TrimSpace(loaded[i].CharacterID)
		loaded[i].CharacterName = strings.TrimSpace(loaded[i].CharacterName)
		if loaded[i].CharacterName == "" && loaded[i].CharacterID != "" {
			loaded[i].CharacterName = s.characterNameByIDLocked(loaded[i].CharacterID)
		}
	}
	s.interactions = loaded
	s.notifyLocked()
}

// SetHousehold updates the live household member roster and broadcasts a state snapshot.
func (s *State) SetHousehold(members []HouseholdMember) {
	s.mu.Lock()
	s.household = cloneHouseholdMembers(members)
	SetLiveHousehold(s.household)
	s.notifyLocked()
	s.mu.Unlock()
}

// Household returns a copy of the live household roster.
func (s *State) Household() []HouseholdMember {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.household) == 0 {
		return DefaultHousehold()
	}
	return cloneHouseholdMembers(s.household)
}

// SetActiveSpeaker updates the most recently detected household speaker.
func (s *State) SetActiveSpeaker(speaker *ActiveSpeaker) {
	s.mu.Lock()
	if speaker == nil || strings.TrimSpace(speaker.Name) == "" {
		s.activeSpeaker = nil
	} else {
		cp := *speaker
		if cp.DetectedAt.IsZero() {
			cp.DetectedAt = time.Now().UTC()
		}
		s.activeSpeaker = &cp
	}
	s.notifyLocked()
	s.mu.Unlock()
}

// ActiveSpeaker returns a copy of the most recently detected household speaker, if any.
func (s *State) ActiveSpeaker() *ActiveSpeaker {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.activeSpeaker == nil {
		return nil
	}
	cp := *s.activeSpeaker
	return &cp
}

// Snapshot returns a thread-safe copy of live config, connected devices, recent interactions, and speech state.
func (s *State) Snapshot() Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()

	charCopy := cloneCharacter(s.character)

	characters := make([]CharacterConfig, len(s.characters))
	for i, c := range s.characters {
		characters[i] = cloneCharacter(c)
	}

	devices := make([]DeviceHeartbeat, 0, len(s.devices))
	for _, d := range s.devices {
		if len(d.Capabilities) > 0 {
			d.Capabilities = append([]string(nil), d.Capabilities...)
		}
		if len(d.Voices) > 0 {
			d.Voices = append([]DeviceVoice(nil), d.Voices...)
		}
		devices = append(devices, d)
	}
	slices.SortFunc(devices, func(a, b DeviceHeartbeat) int {
		if c := cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})

	interactions := make([]InteractionLog, len(s.interactions))
	copy(interactions, s.interactions)

	utterances := make([]SpeechUtterance, len(s.utterances))
	for i, u := range s.utterances {
		if len(u.Segments) > 0 {
			segs := make([]SpeechSegment, len(u.Segments))
			copy(segs, u.Segments)
			u.Segments = segs
		}
		if u.Voice != nil {
			v := *u.Voice
			if u.Voice.FX != nil {
				fx := *u.Voice.FX
				v.FX = &fx
			}
			u.Voice = &v
		}
		utterances[i] = u
	}

	household := cloneHouseholdMembers(s.household)
	voiceIDReady := false
	for _, m := range household {
		if m.Enrolled && m.SampleCount > 0 {
			voiceIDReady = true
			break
		}
	}
	var activeSpeaker *ActiveSpeaker
	if s.activeSpeaker != nil {
		cp := *s.activeSpeaker
		activeSpeaker = &cp
	}

	return Snapshot{
		StartedAt:     s.startedAt,
		Character:     charCopy,
		Characters:    characters,
		Household:     household,
		ActiveSpeaker: activeSpeaker,
		VoiceIDReady:  voiceIDReady,
		Devices:       devices,
		Interactions:  interactions,
		Speech: SpeechState{
			InitialID:  s.bootSpeechSeq,
			LatestID:   s.speechSeq,
			StopSeq:    s.stopSeq,
			Utterances: utterances,
		},
	}
}

// SnapshotForDevice returns a Snapshot with speech utterances filtered for a specific device ID.
// When deviceID is empty, it returns the full unfiltered Snapshot (used by the Admin dashboard).
func (s *State) SnapshotForDevice(deviceID string) Snapshot {
	snap := s.Snapshot()
	target := strings.TrimSpace(deviceID)
	if target == "" {
		return snap
	}

	if len(snap.Speech.Utterances) > 0 {
		latest := snap.Speech.Utterances[len(snap.Speech.Utterances)-1]
		if latest.TargetDeviceID != "" && latest.TargetDeviceID != target && snap.Character.Expression == hardware.ExpressionSpeaking {
			snap.Character.Expression = hardware.ExpressionIdle
		}
	}

	filtered := make([]SpeechUtterance, 0, len(snap.Speech.Utterances))
	for _, u := range snap.Speech.Utterances {
		if u.TargetDeviceID == "" || u.TargetDeviceID == target {
			filtered = append(filtered, u)
		}
	}
	snap.Speech.Utterances = filtered
	return snap
}
