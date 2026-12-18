package tts

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	// ProviderMLXAudio runs Apple Silicon local neural TTS & zero-shot voice cloning via mlx-audio.
	ProviderMLXAudio = "mlx-audio"
	// ProviderKokoro talks to an external OpenAI-compatible Kokoro-FastAPI server (e.g. Docker).
	ProviderKokoro = "kokoro"

	defaultMLXHost       = "127.0.0.1"
	defaultMLXPort       = "8890"
	defaultMLXPythonPath = "var/tts-venv/bin/python"
	defaultMLXLogDir     = "var/logs"
	defaultVoicesDir     = "var/voices"
)

type (
	// ManagerConfig configures the optional Brain-managed mlx-audio child process.
	ManagerConfig struct {
		Enabled    bool
		AutoStart  bool
		Provider   string
		BaseURL    string
		PythonPath string
		LogDir     string
		VoicesDir  string
	}

	// Manager owns the lifecycle of a local mlx_audio.server subprocess so it starts with
	// the Jorogumo Brain and shuts down cleanly when the Brain exits.
	Manager struct {
		cfg ManagerConfig

		mu          sync.RWMutex
		cmd         *exec.Cmd
		doneCh      chan struct{}
		running     bool
		managed     bool
		stopping    bool
		lastErr     string
		logFile     *os.File
		stopContext func() bool
	}

	tailBuffer struct {
		mu  sync.Mutex
		max int
		buf bytes.Buffer
	}
)

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.max <= 0 {
		b.max = 4096
	}
	if len(p) >= b.max {
		b.buf.Reset()
		b.buf.Write(p[len(p)-b.max:])
		return len(p), nil
	}
	if b.buf.Len()+len(p) > b.max {
		excess := b.buf.Len() + len(p) - b.max
		b.buf.Next(excess)
	}
	b.buf.Write(p)
	return len(p), nil
}

func (b *tailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.TrimSpace(b.buf.String())
}

// CreateManager creates a new mlx-audio process lifecycle manager.
func CreateManager(cfg ManagerConfig) *Manager {
	if strings.TrimSpace(cfg.PythonPath) == "" {
		cfg.PythonPath = defaultMLXPythonPath
	}
	if strings.TrimSpace(cfg.LogDir) == "" {
		cfg.LogDir = defaultMLXLogDir
	}
	if strings.TrimSpace(cfg.VoicesDir) == "" {
		cfg.VoicesDir = defaultVoicesDir
	}
	return &Manager{cfg: cfg}
}

// Start launches mlx_audio.server in the background when enabled, auto-start is true,
// and the configured provider is mlx-audio. It never blocks Brain HTTP startup.
func (m *Manager) Start(ctx context.Context) error {
	if m == nil {
		return nil
	}

	// Always ensure the voices directory exists so Admin uploads work immediately.
	if err := os.MkdirAll(m.cfg.VoicesDir, 0o755); err != nil {
		slog.Warn("failed creating voices directory", "dir", m.cfg.VoicesDir, "error", err)
	}

	if !m.cfg.Enabled || !m.cfg.AutoStart || !IsMLXAudioProvider(m.cfg.Provider) {
		return nil
	}

	host, port := parseHostPort(m.cfg.BaseURL)
	addr := net.JoinHostPort(host, port)

	// If an mlx-audio (or compatible) server is already listening on the target port,
	// attach without spawning a duplicate process.
	if conn, err := net.DialTimeout("tcp", addr, 350*time.Millisecond); err == nil {
		_ = conn.Close()
		slog.Info("local TTS server already listening; skipping auto-start", "addr", addr)
		return nil
	}

	pythonPath, err := resolvePythonExecutable(m.cfg.PythonPath)
	if err != nil {
		msg := fmt.Sprintf("mlx-audio virtualenv not found at %s (run `make install-tts`)", m.cfg.PythonPath)
		m.mu.Lock()
		m.lastErr = msg
		m.mu.Unlock()
		slog.Warn("mlx-audio auto-start skipped", "reason", msg)
		return nil
	}

	if err := os.MkdirAll(m.cfg.LogDir, 0o755); err != nil {
		slog.Warn("failed creating mlx-audio log directory", "dir", m.cfg.LogDir, "error", err)
	}

	logPath := filepath.Join(m.cfg.LogDir, "mlx-audio.log")
	logFile, logErr := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if logErr != nil {
		slog.Warn("unable to open mlx-audio log file; child output will be buffered only", "path", logPath, "error", logErr)
	}

	tail := &tailBuffer{max: 4096}
	var outWriter io.Writer = tail
	if logFile != nil {
		outWriter = io.MultiWriter(logFile, tail)
	}

	cmd := exec.Command(
		pythonPath,
		"-m", "mlx_audio.server",
		"--host", host,
		"--port", port,
		"--log-dir", m.cfg.LogDir,
	)
	cmd.Stdout = outWriter
	cmd.Stderr = outWriter
	env := append(os.Environ(),
		"PYTHONUNBUFFERED=1",
		"TOKENIZERS_PARALLELISM=false",
	)
	if libPath, dataPath := findBundledEspeak(pythonPath); libPath != "" {
		env = append(env, "PHONEMIZER_ESPEAK_LIBRARY="+libPath)
		if dataPath != "" {
			env = append(env, "ESPEAK_DATA_PATH="+dataPath)
		}
	}
	cmd.Env = env
	// Put the server in its own process group so Stop cleanly terminates any child workers.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	if err := cmd.Start(); err != nil {
		if logFile != nil {
			_ = logFile.Close()
		}
		m.mu.Lock()
		m.lastErr = fmt.Sprintf("failed starting mlx-audio: %v", err)
		m.mu.Unlock()
		slog.Warn("failed starting mlx-audio server", "python", pythonPath, "error", err)
		return err
	}

	doneCh := make(chan struct{})

	m.mu.Lock()
	m.cmd = cmd
	m.doneCh = doneCh
	m.running = true
	m.managed = true
	m.stopping = false
	m.lastErr = ""
	m.logFile = logFile
	m.stopContext = context.AfterFunc(ctx, m.Stop)
	m.mu.Unlock()

	slog.Info("started managed mlx-audio server",
		"pid", cmd.Process.Pid,
		"addr", addr,
		"log_file", logPath,
	)

	go func() {
		waitErr := cmd.Wait()

		m.mu.Lock()
		wasStopping := m.stopping
		m.running = false
		if !wasStopping && waitErr != nil {
			snippet := tail.String()
			if len(snippet) > 240 {
				snippet = snippet[len(snippet)-240:]
			}
			if snippet != "" {
				m.lastErr = fmt.Sprintf("mlx-audio exited (%v): %s", waitErr, snippet)
			} else {
				m.lastErr = fmt.Sprintf("mlx-audio exited: %v", waitErr)
			}
			slog.Warn("managed mlx-audio server stopped unexpectedly", "error", waitErr, "log_file", logPath)
		}
		if m.logFile != nil {
			_ = m.logFile.Close()
			m.logFile = nil
		}
		close(doneCh)
		m.mu.Unlock()
	}()

	return nil
}

// Stop gracefully terminates the Brain-managed mlx-audio process group and waits briefly for exit.
func (m *Manager) Stop() {
	if m == nil {
		return
	}

	m.mu.Lock()
	if m.stopContext != nil {
		m.stopContext()
		m.stopContext = nil
	}
	cmd := m.cmd
	doneCh := m.doneCh
	running := m.running
	m.stopping = true
	m.mu.Unlock()

	if !running || cmd == nil || cmd.Process == nil {
		return
	}

	pid := cmd.Process.Pid
	slog.Info("stopping managed mlx-audio server", "pid", pid)

	// Send SIGTERM to the entire process group first; fall back to direct process signal.
	if err := syscall.Kill(-pid, syscall.SIGTERM); err != nil && !errors.Is(err, syscall.ESRCH) {
		_ = cmd.Process.Signal(syscall.SIGTERM)
	}

	select {
	case <-doneCh:
		slog.Info("managed mlx-audio server stopped cleanly", "pid", pid)
		return
	case <-time.After(3 * time.Second):
	}

	slog.Warn("managed mlx-audio server did not exit on SIGTERM; sending SIGKILL", "pid", pid)
	if err := syscall.Kill(-pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		_ = cmd.Process.Kill()
	}

	select {
	case <-doneCh:
	case <-time.After(1 * time.Second):
	}
}

// Managed reports whether this Brain instance spawned and owns the local mlx-audio subprocess.
func (m *Manager) Managed() bool {
	if m == nil {
		return false
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.managed
}

// Running reports whether the Brain-managed mlx-audio subprocess is currently alive.
func (m *Manager) Running() bool {
	if m == nil {
		return false
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.running
}

// LastError returns the most recent startup or runtime error observed by the manager.
func (m *Manager) LastError() string {
	if m == nil {
		return ""
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.lastErr
}

// IsMLXAudioProvider reports whether the provider string refers to mlx-audio.
func IsMLXAudioProvider(provider string) bool {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "mlx-audio", "mlx_audio", "mlx":
		return true
	default:
		return false
	}
}

func parseHostPort(rawURL string) (string, string) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return defaultMLXHost, defaultMLXPort
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" {
		return defaultMLXHost, defaultMLXPort
	}
	host := parsed.Hostname()
	port := parsed.Port()
	if host == "" || strings.EqualFold(host, "localhost") {
		host = defaultMLXHost
	}
	if port == "" {
		if parsed.Scheme == "https" {
			port = "443"
		} else {
			port = defaultMLXPort
		}
	}
	return host, port
}

func findBundledEspeak(pythonPath string) (string, string) {
	venvRoot := filepath.Dir(filepath.Dir(pythonPath))
	matches, err := filepath.Glob(filepath.Join(venvRoot, "lib", "python*", "site-packages", "espeakng_loader", "libespeak-ng.*"))
	if err != nil || len(matches) == 0 {
		return "", ""
	}
	libPath := matches[0]
	dataPath := filepath.Join(filepath.Dir(libPath), "espeak-ng-data")
	if info, statErr := os.Stat(dataPath); statErr != nil || !info.IsDir() {
		dataPath = ""
	}
	return libPath, dataPath
}

func resolvePythonExecutable(candidate string) (string, error) {
	trimmed := strings.TrimSpace(candidate)
	if trimmed == "" {
		return "", errors.New("empty python path")
	}
	if strings.ContainsRune(trimmed, os.PathSeparator) {
		abs, err := filepath.Abs(trimmed)
		if err != nil {
			return "", err
		}
		info, err := os.Stat(abs)
		if err != nil || info.IsDir() {
			return "", fmt.Errorf("python executable not found at %s", abs)
		}
		return abs, nil
	}
	return exec.LookPath(trimmed)
}
