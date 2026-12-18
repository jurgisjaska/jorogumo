package assistant

import (
	"context"
	"testing"

	"github.com/jurgisjaska/jorogumo/internal/ai"
	"github.com/jurgisjaska/jorogumo/internal/hardware"
	"github.com/jurgisjaska/jorogumo/internal/runtime"
	"github.com/jurgisjaska/jorogumo/internal/tools"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEngineChatAndToolExecution(t *testing.T) {
	state := runtime.CreateState("local-mock")
	hw := hardware.CreateMockController("android-kiosk", hardware.Capabilities{Display: true, AudioOut: true})
	engine := CreateEngine(
		ai.CreateMockProvider("local-mock"),
		tools.CreateDefaultRegistry(),
		hw,
		state,
	)

	t.Run("plain chat records telemetry and updates expression", func(t *testing.T) {
		resp, err := engine.Chat(context.Background(), ChatRequest{
			DeviceID: "android-01",
			Message:  "Hello Jorogumo?",
		})
		require.NoError(t, err)
		assert.Equal(t, "Jorogumo", resp.Character)
		assert.Equal(t, "curious", resp.Expression)
		assert.Contains(t, resp.Reply, "Hello Jorogumo?")
		assert.Equal(t, "curious", hw.State().Expression)
	})

	t.Run("tool invocation executes host tool and feeds result back", func(t *testing.T) {
		resp, err := engine.Chat(context.Background(), ChatRequest{
			DeviceID: "rpi-01",
			Message:  "What time is it right now?",
		})
		require.NoError(t, err)
		assert.Equal(t, []string{"current_time"}, resp.ToolsUsed)
		assert.Contains(t, resp.Reply, "utc=")
		assert.Equal(t, "happy", resp.Expression)
	})
}
