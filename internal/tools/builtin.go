package tools

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"time"
)

const (
	StarterCurrentTimeID = "66666666-6666-6666-6666-666666666601"
	StarterHostInfoID    = "66666666-6666-6666-6666-666666666602"
	StarterBrainUptimeID = "66666666-6666-6666-6666-666666666603"
	StarterDiskUsageID   = "66666666-6666-6666-6666-666666666604"

	maxToolOutputBytes = 16 * 1024
)

var processStartedAt = time.Now()

// CurrentTimeTool returns the host's current timestamp.
type CurrentTimeTool struct{}

func (t *CurrentTimeTool) Name() string        { return "current_time" }
func (t *CurrentTimeTool) DisplayName() string { return "Current Time" }
func (t *CurrentTimeTool) Category() string    { return "system" }
func (t *CurrentTimeTool) StableID() string    { return StarterCurrentTimeID }
func (t *CurrentTimeTool) Description() string {
	return "Returns the host machine current local time, timezone, and UTC timestamp."
}

func (t *CurrentTimeTool) Execute(_ context.Context, _ map[string]any) (string, error) {
	now := time.Now()
	zone, _ := now.Zone()
	return fmt.Sprintf("local=%s tz=%s utc=%s", now.Format(time.RFC3339), zone, now.UTC().Format(time.RFC3339)), nil
}

// HostInfoTool reports basic host OS/architecture metadata for computer-interaction diagnostics.
type HostInfoTool struct{}

func (t *HostInfoTool) Name() string        { return "host_info" }
func (t *HostInfoTool) DisplayName() string { return "Host Info" }
func (t *HostInfoTool) Category() string    { return "system" }
func (t *HostInfoTool) StableID() string    { return StarterHostInfoID }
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

// BrainUptimeTool reports process uptime, active Go memory allocation, and goroutines.
type BrainUptimeTool struct{}

func (t *BrainUptimeTool) Name() string        { return "brain_uptime" }
func (t *BrainUptimeTool) DisplayName() string { return "Brain Uptime & Memory" }
func (t *BrainUptimeTool) Category() string    { return "system" }
func (t *BrainUptimeTool) StableID() string    { return StarterBrainUptimeID }
func (t *BrainUptimeTool) Description() string {
	return "Returns how long Jorogumo Brain has been running, live memory usage, and goroutine count."
}

func (t *BrainUptimeTool) Execute(_ context.Context, _ map[string]any) (string, error) {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	uptime := time.Since(processStartedAt).Round(time.Second)
	allocMB := float64(mem.Alloc) / (1024 * 1024)
	return fmt.Sprintf("uptime=%s alloc_mb=%.1f goroutines=%d", uptime, allocMB, runtime.NumGoroutine()), nil
}

// DiskUsageTool reports free and total disk capacity on the workspace filesystem.
type DiskUsageTool struct{}

func (t *DiskUsageTool) Name() string        { return "disk_usage" }
func (t *DiskUsageTool) DisplayName() string { return "Disk Usage" }
func (t *DiskUsageTool) Category() string    { return "system" }
func (t *DiskUsageTool) StableID() string    { return StarterDiskUsageID }
func (t *DiskUsageTool) Description() string {
	return "Returns free, used, and total disk space for the host workspace filesystem."
}

func (t *DiskUsageTool) Execute(_ context.Context, _ map[string]any) (string, error) {
	wd, err := os.Getwd()
	if err != nil || wd == "" {
		wd = "."
	}
	var stat syscall.Statfs_t
	if err := syscall.Statfs(wd, &stat); err != nil {
		return "", fmt.Errorf("failed reading disk usage: %w", err)
	}
	totalBytes := stat.Blocks * uint64(stat.Bsize)
	freeBytes := stat.Bavail * uint64(stat.Bsize)
	usedBytes := uint64(0)
	if totalBytes > freeBytes {
		usedBytes = totalBytes - freeBytes
	}
	const gb = 1024 * 1024 * 1024
	pct := 0.0
	if totalBytes > 0 {
		pct = float64(usedBytes) * 100 / float64(totalBytes)
	}
	return fmt.Sprintf(
		"path=%s free_gb=%.1f used_gb=%.1f total_gb=%.1f used_pct=%.1f%%",
		wd,
		float64(freeBytes)/gb,
		float64(usedBytes)/gb,
		float64(totalBytes)/gb,
		pct,
	), nil
}

// CreateDefaultRegistry creates a Registry preloaded with safe starter host tools.
func CreateDefaultRegistry() *Registry {
	reg := CreateRegistry()
	reg.Register(&CurrentTimeTool{})
	reg.Register(&HostInfoTool{})
	reg.Register(&BrainUptimeTool{})
	reg.Register(&DiskUsageTool{})
	return reg
}

func executeHTTPTool(ctx context.Context, client *http.Client, cfg ToolConfig, args map[string]any) (string, error) {
	rawURL := strings.TrimSpace(interpolateTemplate(cfg.HTTPURL, cfg.Parameters, args, url.QueryEscape))
	if rawURL == "" {
		return "", errors.New("http_url is required")
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", fmt.Errorf("invalid http_url %q (must start with http:// or https://)", rawURL)
	}

	method := strings.ToUpper(strings.TrimSpace(cfg.HTTPMethod))
	if method == "" {
		method = http.MethodGet
	}

	timeout := time.Duration(cfg.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var bodyReader io.Reader
	if method != http.MethodGet && method != http.MethodHead && strings.TrimSpace(cfg.HTTPBodyTemplate) != "" {
		renderedBody := interpolateTemplate(cfg.HTTPBodyTemplate, cfg.Parameters, args, nil)
		bodyReader = bytes.NewBufferString(renderedBody)
	}

	req, err := http.NewRequestWithContext(reqCtx, method, rawURL, bodyReader)
	if err != nil {
		return "", err
	}

	hasContentType := false
	for _, h := range cfg.Headers {
		k := strings.TrimSpace(h.Name)
		if k == "" {
			continue
		}
		if strings.EqualFold(k, "Content-Type") {
			hasContentType = true
		}
		req.Header.Set(k, interpolateTemplate(h.Value, cfg.Parameters, args, nil))
	}
	if bodyReader != nil && !hasContentType {
		req.Header.Set("Content-Type", "application/json")
	}

	httpClient := client
	if httpClient == nil {
		httpClient = &http.Client{Timeout: timeout}
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("http tool request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxToolOutputBytes))
	if err != nil {
		return "", fmt.Errorf("failed reading response body: %w", err)
	}
	out := strings.TrimSpace(string(data))
	if resp.StatusCode >= 400 {
		if out == "" {
			return "", fmt.Errorf("http %d %s", resp.StatusCode, resp.Status)
		}
		return "", fmt.Errorf("http %d: %s", resp.StatusCode, out)
	}
	if out == "" {
		return fmt.Sprintf("http %d OK (empty body)", resp.StatusCode), nil
	}
	return out, nil
}

func executeCommandTool(ctx context.Context, cfg ToolConfig, args map[string]any) (string, error) {
	tmpl := strings.TrimSpace(cfg.CommandTemplate)
	if tmpl == "" {
		return "", errors.New("command_template is required")
	}
	rendered := interpolateTemplate(tmpl, cfg.Parameters, args, shellQuote)

	timeout := time.Duration(cfg.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	cmdCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(cmdCtx, "/bin/sh", "-c", rendered)
	var buf bytes.Buffer
	cmd.Stdout = &limitedWriter{w: &buf, remaining: maxToolOutputBytes}
	cmd.Stderr = &limitedWriter{w: &buf, remaining: maxToolOutputBytes}

	err := cmd.Run()
	out := strings.TrimSpace(buf.String())
	if err != nil {
		if out != "" {
			return "", fmt.Errorf("%v: %s", err, out)
		}
		return "", err
	}
	if out == "" {
		return "(no output)", nil
	}
	return out, nil
}

func interpolateTemplate(tmpl string, params []ToolParameter, args map[string]any, transform func(string) string) string {
	if !strings.Contains(tmpl, "{{") {
		return tmpl
	}

	values := make(map[string]string, len(params)+len(args))
	for _, p := range params {
		if name := strings.TrimSpace(p.Name); name != "" {
			values[name] = p.DefaultValue
		}
	}
	for k, v := range args {
		if v == nil {
			continue
		}
		values[strings.TrimSpace(k)] = fmt.Sprint(v)
	}

	rendered := tmpl
	for k, v := range values {
		val := v
		if transform != nil {
			val = transform(val)
		}
		rendered = strings.ReplaceAll(rendered, "{{"+k+"}}", val)
		rendered = strings.ReplaceAll(rendered, "{{ "+k+" }}", val)
	}
	return rendered
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

type limitedWriter struct {
	w         io.Writer
	remaining int
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	if l.remaining <= 0 {
		return len(p), nil
	}
	if len(p) > l.remaining {
		p = p[:l.remaining]
	}
	n, err := l.w.Write(p)
	l.remaining -= n
	return n, err
}
