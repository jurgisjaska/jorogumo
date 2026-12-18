package hardware

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMockController(t *testing.T) {
	ctrl := CreateMockController("android-kiosk", Capabilities{
		Display:  true,
		AudioIn:  true,
		AudioOut: true,
		Motion:   false,
	})

	require.NoError(t, ctrl.SetExpression(context.Background(), ExpressionHappy))
	require.NoError(t, ctrl.Move(context.Background(), MotionCommand{Gesture: "nod", TiltDeg: 15}))
	require.NoError(t, ctrl.Speak(context.Background(), "Amaze!"))

	state := ctrl.State()
	assert.Equal(t, "android-kiosk", state.Driver)
	assert.Equal(t, ExpressionHappy, state.Expression)
	assert.Equal(t, "nod", state.LastGesture)
	assert.Equal(t, "Amaze!", state.LastUtterance)
	assert.True(t, state.Capabilities.Display)
	assert.False(t, state.Capabilities.Motion)
}

func TestExpressionsCatalogAndNormalization(t *testing.T) {
	all := SupportedExpressions()
	emotions := ExpressionsByCategory(ExpressionCategoryEmotion)
	states := ExpressionsByCategory(ExpressionCategoryState)

	assert.Len(t, emotions, 16)
	assert.Len(t, states, 4)
	assert.Len(t, all, len(emotions)+len(states))

	tests := []struct {
		name      string
		input     string
		supported bool
		want      string
	}{
		{name: "happy emotion", input: "happy", supported: true, want: ExpressionHappy},
		{name: "excited emotion", input: "excited", supported: true, want: ExpressionExcited},
		{name: "laughing emotion", input: "laughing", supported: true, want: ExpressionLaughing},
		{name: "mixed case love", input: " Love ", supported: true, want: ExpressionLove},
		{name: "playful emotion", input: "playful", supported: true, want: ExpressionPlayful},
		{name: "proud emotion", input: "proud", supported: true, want: ExpressionProud},
		{name: "shy emotion", input: "shy", supported: true, want: ExpressionShy},
		{name: "skeptical emotion", input: "skeptical", supported: true, want: ExpressionSkeptical},
		{name: "bored emotion", input: "bored", supported: true, want: ExpressionBored},
		{name: "scared emotion", input: "scared", supported: true, want: ExpressionScared},
		{name: "surprised emotion", input: "surprised", supported: true, want: ExpressionSurprised},
		{name: "confused emotion", input: "confused", supported: true, want: ExpressionConfused},
		{name: "sleepy emotion", input: "sleepy", supported: true, want: ExpressionSleepy},
		{name: "angry emotion", input: "angry", supported: true, want: ExpressionAngry},
		{name: "sad emotion", input: "sad", supported: true, want: ExpressionSad},
		{name: "speaking state", input: "speaking", supported: true, want: ExpressionSpeaking},
		{name: "empty falls back to idle", input: "", supported: false, want: ExpressionIdle},
		{name: "unknown falls back to idle", input: "hyperdrive", supported: false, want: ExpressionIdle},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.supported, IsSupportedExpression(tt.input))
			assert.Equal(t, tt.want, NormalizeExpression(tt.input))
		})
	}
}
