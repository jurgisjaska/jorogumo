package runtime

import (
	"sync"
	"time"
)

const maxInteractionHistory = 50

type (
	// CharacterConfig holds the live, hot-reloadable character and prompt configuration.
	CharacterConfig struct {
		Name         string            `json:"name"`
		Persona      string            `json:"persona"`
		SystemPrompt string            `json:"system_prompt"`
		Model        string            `json:"model"`
		Temperature  float64           `json:"temperature"`
		Expression   string            `json:"expression"`
		Prompts      map[string]string `json:"prompts"`
		UpdatedAt    time.Time         `json:"updated_at"`
	}

	// DeviceHeartbeat represents a live connected device (Android phone, Raspberry Pi, or desktop node).
	DeviceHeartbeat struct {
		ID           string    `json:"id"`
		Name         string    `json:"name"`
		Type         string    `json:"type"`
		Status       string    `json:"status"`
		Expression   string    `json:"expression"`
		Capabilities []string  `json:"capabilities,omitempty"`
		LastSeenAt   time.Time `json:"last_seen_at"`
	}

	// InteractionLog records a single prompt/response turn for live dashboard monitoring.
	InteractionLog struct {
		Timestamp  time.Time `json:"timestamp"`
		DeviceID   string    `json:"device_id,omitempty"`
		UserInput  string    `json:"user_input"`
		Response   string    `json:"response"`
		Expression string    `json:"expression"`
		ToolsUsed  []string  `json:"tools_used,omitempty"`
		LatencyMs  int64     `json:"latency_ms"`
	}

	// Snapshot provides a read-only view of Jorogumo's live state for the admin dashboard and API.
	Snapshot struct {
		StartedAt    time.Time         `json:"started_at"`
		Character    CharacterConfig   `json:"character"`
		Devices      []DeviceHeartbeat `json:"devices"`
		Interactions []InteractionLog  `json:"interactions"`
	}

	// State is a concurrency-safe store for on-the-fly configuration updates and live telemetry.
	State struct {
		mu           sync.RWMutex
		startedAt    time.Time
		character    CharacterConfig
		devices      map[string]DeviceHeartbeat
		interactions []InteractionLog
	}
)

// CreateState creates a live runtime State seeded with sensible Jorogumo defaults.
func CreateState(model string) *State {
	if model == "" {
		model = "local-mock"
	}

	now := time.Now().UTC()
	return &State{
		startedAt: now,
		character: CharacterConfig{
			Name:    "Jorogumo",
			Persona: "Expressive spider-inspired AI companion modeled after Rocky from Project Hail Mary — curious, friendly, resourceful, and concise.",
			SystemPrompt: "You are Jorogumo, a witty, loyal, physically embodied AI assistant companion. " +
				"Keep spoken answers concise and expressive, use available computer tools when asked about the host system, " +
				"and communicate clearly so your voice and robot gestures feel alive.",
			Model:       model,
			Temperature: 0.7,
			Expression:  "idle",
			Prompts: map[string]string{
				"greeting":   "Systems online. Ready to assist, question?",
				"tool_style": "Explain tool actions briefly and clearly before reporting results.",
			},
			UpdatedAt: now,
		},
		devices:      make(map[string]DeviceHeartbeat),
		interactions: make([]InteractionLog, 0, maxInteractionHistory),
	}
}

// Character returns a copy of the active live character configuration.
func (s *State) Character() CharacterConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()

	cp := s.character
	cp.Prompts = make(map[string]string, len(s.character.Prompts))
	for k, v := range s.character.Prompts {
		cp.Prompts[k] = v
	}
	return cp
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
	if update.Model != "" {
		s.character.Model = update.Model
	}
	if update.Temperature >= 0 && update.Temperature <= 2 {
		s.character.Temperature = update.Temperature
	}
	if update.Expression != "" {
		s.character.Expression = update.Expression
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

	cp := s.character
	cp.Prompts = make(map[string]string, len(s.character.Prompts))
	for k, v := range s.character.Prompts {
		cp.Prompts[k] = v
	}
	return cp
}

// SetExpression updates the active character expression across live state.
func (s *State) SetExpression(expression string) {
	if expression == "" {
		return
	}
	s.mu.Lock()
	s.character.Expression = expression
	s.character.UpdatedAt = time.Now().UTC()
	s.mu.Unlock()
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
	hb.LastSeenAt = time.Now().UTC()
	s.devices[hb.ID] = hb
	return hb
}

// RecordInteraction appends an interaction entry to the bounded history buffer.
func (s *State) RecordInteraction(entry InteractionLog) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if entry.Timestamp.IsZero() {
		entry.Timestamp = time.Now().UTC()
	}
	s.interactions = append(s.interactions, entry)
	if len(s.interactions) > maxInteractionHistory {
		s.interactions = s.interactions[len(s.interactions)-maxInteractionHistory:]
	}
}

// Snapshot returns a thread-safe copy of live config, connected devices, and recent interactions.
func (s *State) Snapshot() Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()

	charCopy := s.character
	charCopy.Prompts = make(map[string]string, len(s.character.Prompts))
	for k, v := range s.character.Prompts {
		charCopy.Prompts[k] = v
	}

	devices := make([]DeviceHeartbeat, 0, len(s.devices))
	for _, d := range s.devices {
		devices = append(devices, d)
	}

	interactions := make([]InteractionLog, len(s.interactions))
	copy(interactions, s.interactions)

	return Snapshot{
		StartedAt:    s.startedAt,
		Character:    charCopy,
		Devices:      devices,
		Interactions: interactions,
	}
}
