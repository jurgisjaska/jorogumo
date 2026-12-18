package tools

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"time"
)

// CurrentTimeTool returns the host's current timestamp.
type CurrentTimeTool struct{}

func (t *CurrentTimeTool) Name() string        { return "current_time" }
func (t *CurrentTimeTool) Description() string { return "Returns the current local and UTC time." }

func (t *CurrentTimeTool) Execute(_ context.Context, _ map[string]any) (string, error) {
	now := time.Now()
	return fmt.Sprintf("local=%s utc=%s", now.Format(time.RFC3339), now.UTC().Format(time.RFC3339)), nil
}

// HostInfoTool reports basic host OS/architecture metadata for computer-interaction diagnostics.
type HostInfoTool struct{}

func (t *HostInfoTool) Name() string { return "host_info" }
func (t *HostInfoTool) Description() string {
	return "Returns host machine name, operating system, architecture, and CPU count."
}

func (t *HostInfoTool) Execute(_ context.Context, _ map[string]any) (string, error) {
	hostname, err := os.Hostname()
	if err != nil {
		hostname = "unknown"
	}
	return fmt.Sprintf("host=%s os=%s arch=%s cpus=%d", hostname, runtime.GOOS, runtime.GOARCH, runtime.NumCPU()), nil
}

// CreateDefaultRegistry creates a Registry preloaded with safe starter host tools.
func CreateDefaultRegistry() *Registry {
	reg := CreateRegistry()
	reg.Register(&CurrentTimeTool{})
	reg.Register(&HostInfoTool{})
	return reg
}
