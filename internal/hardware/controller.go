package hardware

import (
	"context"
	"log/slog"
	"strings"
	"sync"
)

const (
	// Activity states
	ExpressionIdle      = "idle"
	ExpressionListening = "listening"
	ExpressionThinking  = "thinking"
	ExpressionSpeaking  = "speaking"

	// Emotions
	ExpressionHappy     = "happy"
	ExpressionExcited   = "excited"
	ExpressionLaughing  = "laughing"
	ExpressionLove      = "love"
	ExpressionPlayful   = "playful"
	ExpressionProud     = "proud"
	ExpressionShy       = "shy"
	ExpressionCurious   = "curious"
	ExpressionSkeptical = "skeptical"
	ExpressionConfused  = "confused"
	ExpressionBored     = "bored"
	ExpressionSleepy    = "sleepy"
	ExpressionSurprised = "surprised"
	ExpressionScared    = "scared"
	ExpressionSad       = "sad"
	ExpressionAngry     = "angry"

	ExpressionCategoryEmotion = "emotion"
	ExpressionCategoryState   = "state"
)

type (
	// ExpressionInfo describes a supported facial expression or activity state.
	ExpressionInfo struct {
		ID       string `json:"id"`
		Label    string `json:"label"`
		Category string `json:"category"`
	}

	// Capabilities describes what a physical device (Android phone vs Raspberry Pi robot) supports.
	Capabilities struct {
		Display  bool `json:"display"`
		AudioIn  bool `json:"audio_in"`
		AudioOut bool `json:"audio_out"`
		Motion   bool `json:"motion"`
		Camera   bool `json:"camera"`
	}

	// MotionCommand describes a high-level robot gesture or pose for servos/steppers.
	MotionCommand struct {
		Gesture  string  `json:"gesture"`
		PanDeg   float64 `json:"pan_deg,omitempty"`
		TiltDeg  float64 `json:"tilt_deg,omitempty"`
		SpeedPct int     `json:"speed_pct,omitempty"`
	}

	// State captures the current logical hardware state reported to the admin dashboard and clients.
	State struct {
		Driver        string       `json:"driver"`
		Expression    string       `json:"expression"`
		LastGesture   string       `json:"last_gesture,omitempty"`
		LastUtterance string       `json:"last_utterance,omitempty"`
		Capabilities  Capabilities `json:"capabilities"`
	}

	// Controller abstracts character display, audio, and physical robot actuation across devices.
	Controller interface {
		SetExpression(ctx context.Context, expression string) error
		Move(ctx context.Context, cmd MotionCommand) error
		Speak(ctx context.Context, text string) error
		State() State
	}

	// MockController is an in-memory hardware controller used during Android web/kiosk mode and local development.
	MockController struct {
		mu    sync.RWMutex
		state State
	}
)

var supportedExpressions = []ExpressionInfo{
	{ID: ExpressionHappy, Label: "Happy", Category: ExpressionCategoryEmotion},
	{ID: ExpressionExcited, Label: "Excited", Category: ExpressionCategoryEmotion},
	{ID: ExpressionLaughing, Label: "Laughing", Category: ExpressionCategoryEmotion},
	{ID: ExpressionLove, Label: "Love", Category: ExpressionCategoryEmotion},
	{ID: ExpressionPlayful, Label: "Playful", Category: ExpressionCategoryEmotion},
	{ID: ExpressionProud, Label: "Proud", Category: ExpressionCategoryEmotion},
	{ID: ExpressionShy, Label: "Shy", Category: ExpressionCategoryEmotion},
	{ID: ExpressionCurious, Label: "Curious", Category: ExpressionCategoryEmotion},
	{ID: ExpressionSkeptical, Label: "Skeptical", Category: ExpressionCategoryEmotion},
	{ID: ExpressionConfused, Label: "Confused", Category: ExpressionCategoryEmotion},
	{ID: ExpressionBored, Label: "Bored", Category: ExpressionCategoryEmotion},
	{ID: ExpressionSleepy, Label: "Sleepy", Category: ExpressionCategoryEmotion},
	{ID: ExpressionSurprised, Label: "Surprised", Category: ExpressionCategoryEmotion},
	{ID: ExpressionScared, Label: "Scared", Category: ExpressionCategoryEmotion},
	{ID: ExpressionSad, Label: "Sad", Category: ExpressionCategoryEmotion},
	{ID: ExpressionAngry, Label: "Angry", Category: ExpressionCategoryEmotion},
	{ID: ExpressionIdle, Label: "Idle", Category: ExpressionCategoryState},
	{ID: ExpressionListening, Label: "Listening", Category: ExpressionCategoryState},
	{ID: ExpressionThinking, Label: "Thinking", Category: ExpressionCategoryState},
	{ID: ExpressionSpeaking, Label: "Speaking", Category: ExpressionCategoryState},
}

// SupportedExpressions returns a copy of all supported emotions and activity states.
func SupportedExpressions() []ExpressionInfo {
	out := make([]ExpressionInfo, len(supportedExpressions))
	copy(out, supportedExpressions)
	return out
}

// ExpressionsByCategory returns supported expressions filtered by category ("emotion" or "state").
func ExpressionsByCategory(category string) []ExpressionInfo {
	out := make([]ExpressionInfo, 0, len(supportedExpressions))
	for _, expr := range supportedExpressions {
		if expr.Category == category {
			out = append(out, expr)
		}
	}
	return out
}

// IsSupportedExpression reports whether expression matches a known emotion or activity state.
func IsSupportedExpression(expression string) bool {
	normalized := strings.ToLower(strings.TrimSpace(expression))
	for _, expr := range supportedExpressions {
		if expr.ID == normalized {
			return true
		}
	}
	return false
}

// NormalizeExpression canonicalizes a supported expression or falls back to ExpressionIdle.
func NormalizeExpression(expression string) string {
	normalized := strings.ToLower(strings.TrimSpace(expression))
	if IsSupportedExpression(normalized) {
		return normalized
	}
	return ExpressionIdle
}

// CreateMockController initializes a MockController with screen/audio capabilities enabled and motion stubbed.
func CreateMockController(driver string, caps Capabilities) *MockController {
	if driver == "" {
		driver = "mock"
	}
	return &MockController{
		state: State{
			Driver:       driver,
			Expression:   ExpressionIdle,
			Capabilities: caps,
		},
	}
}

// SetExpression updates the character's current facial expression or LED/display mood.
func (c *MockController) SetExpression(_ context.Context, expression string) error {
	normalized := NormalizeExpression(expression)
	c.mu.Lock()
	c.state.Expression = normalized
	c.mu.Unlock()

	slog.Debug("hardware expression updated", "driver", c.state.Driver, "expression", normalized)
	return nil
}

// Move records a motion gesture command (no-op on Android phone; wired to GPIO/PWM on Raspberry Pi).
func (c *MockController) Move(_ context.Context, cmd MotionCommand) error {
	c.mu.Lock()
	c.state.LastGesture = cmd.Gesture
	c.mu.Unlock()

	slog.Debug("hardware motion command", "driver", c.state.Driver, "gesture", cmd.Gesture, "pan", cmd.PanDeg, "tilt", cmd.TiltDeg)
	return nil
}

// Speak records the latest spoken output for audio playback or client TTS synthesis.
func (c *MockController) Speak(_ context.Context, text string) error {
	c.mu.Lock()
	c.state.LastUtterance = text
	c.mu.Unlock()

	slog.Debug("hardware speak command", "driver", c.state.Driver, "chars", len(text))
	return nil
}

// State returns a snapshot of the controller's current state.
func (c *MockController) State() State {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.state
}
