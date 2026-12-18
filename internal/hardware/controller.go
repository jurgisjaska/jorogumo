package hardware

import (
	"context"
	"log/slog"
	"sync"
)

const (
	ExpressionIdle      = "idle"
	ExpressionListening = "listening"
	ExpressionThinking  = "thinking"
	ExpressionSpeaking  = "speaking"
	ExpressionHappy     = "happy"
	ExpressionCurious   = "curious"
)

type (
	// Capabilities describes what a physical device (Android phone vs Raspberry Pi robot) supports.
	Capabilities struct {
		Display  bool `json:"display"`
		AudioIn  bool `json:"audio_in"`
		AudioOut bool `json:"audio_out"`
		Motion   bool `json:"motion"`
		Camera   bool `json:"camera"`
	}

	// MotionCommand describes a high-level robot gesture or pose (for Phase 2 Raspberry Pi servos/steppers).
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
	if expression == "" {
		expression = ExpressionIdle
	}
	c.mu.Lock()
	c.state.Expression = expression
	c.mu.Unlock()

	slog.Debug("hardware expression updated", "driver", c.state.Driver, "expression", expression)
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
