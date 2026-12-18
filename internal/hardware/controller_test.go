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
