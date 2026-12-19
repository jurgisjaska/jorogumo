package tts

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	maxVoiceSampleBytes    = 15 * 1024 * 1024 // 15 MiB max reference clip
	fastRefClipMaxSeconds  = "6.5"            // Safely above Chatterbox-Turbo's >5s minimum while cutting conditioning overhead ~25%
	fastRefClipSampleRate  = "24000"          // Native S3Gen sample rate (avoids resampling every request)
	fastRefClipCacheSubdir = ".cache"
)

var fastRefPrepMu sync.Mutex

var (
	// ErrInvalidVoiceSampleName indicates an empty, unsafe, or unsupported sample filename.
	ErrInvalidVoiceSampleName = errors.New("invalid voice sample filename (supported: .wav, .mp3, .m4a, .ogg, .flac, .webm)")
	// ErrVoiceSampleTooLarge indicates an uploaded clip exceeds the safety limit.
	ErrVoiceSampleTooLarge = errors.New("voice sample exceeds 15 MB limit")
	// ErrVoiceSampleNotFound indicates the requested sample file does not exist.
	ErrVoiceSampleNotFound = errors.New("voice sample not found")
)

var allowedVoiceSampleExts = map[string]string{
	".wav":  "audio/wav",
	".mp3":  "audio/mpeg",
	".m4a":  "audio/mp4",
	".ogg":  "audio/ogg",
	".flac": "audio/flac",
	".webm": "audio/webm",
}

// VoiceSampleInfo describes a local reference audio clip stored in VoicesDir for zero-shot cloning.
type VoiceSampleInfo struct {
	Name      string    `json:"name"`
	SizeBytes int64     `json:"size_bytes"`
	URL       string    `json:"url"`
	UpdatedAt time.Time `json:"updated_at"`
}

// SanitizeVoiceSampleName validates and cleans a voice reference clip filename so it cannot escape VoicesDir.
func SanitizeVoiceSampleName(raw string) (string, error) {
	base := filepath.Base(strings.TrimSpace(raw))
	if base == "" || base == "." || base == ".." || strings.HasPrefix(base, ".") {
		return "", ErrInvalidVoiceSampleName
	}

	ext := strings.ToLower(filepath.Ext(base))
	if _, ok := allowedVoiceSampleExts[ext]; !ok {
		return "", ErrInvalidVoiceSampleName
	}

	stem := strings.TrimSuffix(base, filepath.Ext(base))
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(stem) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_':
			b.WriteRune(r)
			lastDash = false
		case !lastDash && b.Len() > 0:
			b.WriteByte('-')
			lastDash = true
		}
	}
	cleanStem := strings.Trim(b.String(), "-_")
	if cleanStem == "" {
		cleanStem = "voice-sample"
	}
	if len(cleanStem) > 64 {
		cleanStem = cleanStem[:64]
	}

	return cleanStem + ext, nil
}

// VoiceSampleContentType returns the MIME content type for a supported sample filename.
func VoiceSampleContentType(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	if ct, ok := allowedVoiceSampleExts[ext]; ok {
		return ct
	}
	return "application/octet-stream"
}

// VoicesDir returns the configured directory storing local reference audio clips.
func (s *Service) VoicesDir() string {
	if s == nil || strings.TrimSpace(s.cfg.VoicesDir) == "" {
		return defaultVoicesDir
	}
	return s.cfg.VoicesDir
}

// ListVoiceSamples enumerates all valid reference audio clips inside VoicesDir.
func (s *Service) ListVoiceSamples() []VoiceSampleInfo {
	dir := s.VoicesDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []VoiceSampleInfo{}
	}

	samples := make([]VoiceSampleInfo, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if _, ok := allowedVoiceSampleExts[strings.ToLower(filepath.Ext(name))]; !ok {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			continue
		}
		samples = append(samples, VoiceSampleInfo{
			Name:      name,
			SizeBytes: info.Size(),
			URL:       "/admin/tts/samples/" + url.PathEscape(name),
			UpdatedAt: info.ModTime().UTC(),
		})
	}

	slices.SortFunc(samples, func(a, b VoiceSampleInfo) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})

	return samples
}

// SaveVoiceSample stores a reference audio clip inside VoicesDir using a sanitized filename.
func (s *Service) SaveVoiceSample(rawName string, r io.Reader) (VoiceSampleInfo, error) {
	if r == nil {
		return VoiceSampleInfo{}, errors.New("empty sample upload")
	}

	cleanName, err := SanitizeVoiceSampleName(rawName)
	if err != nil {
		return VoiceSampleInfo{}, err
	}

	dir := s.VoicesDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return VoiceSampleInfo{}, fmt.Errorf("failed preparing voices directory: %w", err)
	}

	limited := io.LimitReader(r, maxVoiceSampleBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return VoiceSampleInfo{}, fmt.Errorf("failed reading voice sample: %w", err)
	}
	if len(data) == 0 {
		return VoiceSampleInfo{}, errors.New("voice sample file is empty")
	}
	if len(data) > maxVoiceSampleBytes {
		return VoiceSampleInfo{}, ErrVoiceSampleTooLarge
	}

	targetPath := filepath.Join(dir, cleanName)
	if err := os.WriteFile(targetPath, data, 0o644); err != nil {
		return VoiceSampleInfo{}, fmt.Errorf("failed writing voice sample: %w", err)
	}

	// Pre-build a compact 6.5s 24kHz mono WAV copy in the background so first cloning is fast.
	if absTarget, absErr := filepath.Abs(targetPath); absErr == nil {
		go func(p string) {
			done := s.beginActivity("Preparing reference audio clip (" + cleanName + ")...")
			defer done()
			_ = s.PrepareFastRefAudio(p)
		}(absTarget)
	}

	info, err := os.Stat(targetPath)
	if err != nil {
		return VoiceSampleInfo{
			Name:      cleanName,
			SizeBytes: int64(len(data)),
			URL:       "/admin/tts/samples/" + url.PathEscape(cleanName),
			UpdatedAt: time.Now().UTC(),
		}, nil
	}

	return VoiceSampleInfo{
		Name:      cleanName,
		SizeBytes: info.Size(),
		URL:       "/admin/tts/samples/" + url.PathEscape(cleanName),
		UpdatedAt: info.ModTime().UTC(),
	}, nil
}

// ResolveVoiceSamplePath resolves a sample filename to an absolute path inside VoicesDir.
func (s *Service) ResolveVoiceSamplePath(rawName string) (string, error) {
	trimmed := strings.TrimSpace(rawName)
	if trimmed == "" {
		return "", ErrInvalidVoiceSampleName
	}
	// Reject any path separators or parent traversal.
	if strings.ContainsAny(trimmed, `/\`) || trimmed == "." || trimmed == ".." || strings.HasPrefix(trimmed, ".") {
		return "", ErrInvalidVoiceSampleName
	}
	if _, ok := allowedVoiceSampleExts[strings.ToLower(filepath.Ext(trimmed))]; !ok {
		return "", ErrInvalidVoiceSampleName
	}

	absDir, err := filepath.Abs(s.VoicesDir())
	if err != nil {
		return "", err
	}
	absPath, err := filepath.Abs(filepath.Join(absDir, trimmed))
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(absDir, absPath)
	if err != nil || strings.HasPrefix(rel, "..") || rel == "." {
		return "", ErrInvalidVoiceSampleName
	}

	info, err := os.Stat(absPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", ErrVoiceSampleNotFound
		}
		return "", err
	}
	if info.IsDir() {
		return "", ErrVoiceSampleNotFound
	}
	return absPath, nil
}

// PrepareFastRefAudio creates and caches a compact 6.5-second, 24kHz mono PCM16 WAV copy
// inside VoicesDir/.cache so zero-shot voice cloning models (like Chatterbox-Turbo) don't
// decode, loudness-normalize, and resample long stereo 48kHz source clips on every request.
// Falls back cleanly to absPath if ffmpeg is unavailable or fails.
func (s *Service) PrepareFastRefAudio(absPath string) string {
	srcInfo, err := os.Stat(absPath)
	if err != nil || srcInfo.IsDir() {
		return absPath
	}

	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		return absPath
	}

	cacheDir := filepath.Join(filepath.Dir(absPath), fastRefClipCacheSubdir)
	cachedName := fmt.Sprintf("%s.%d.%d.%ss.24k.wav", filepath.Base(absPath), srcInfo.Size(), srcInfo.ModTime().Unix(), fastRefClipMaxSeconds)
	cachedPath := filepath.Join(cacheDir, cachedName)

	if info, statErr := os.Stat(cachedPath); statErr == nil && info.Size() > 44 {
		return cachedPath
	}

	fastRefPrepMu.Lock()
	defer fastRefPrepMu.Unlock()

	if info, statErr := os.Stat(cachedPath); statErr == nil && info.Size() > 44 {
		return cachedPath
	}

	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return absPath
	}

	// Clean any stale cached variants for the same source file.
	if stale, globErr := filepath.Glob(filepath.Join(cacheDir, filepath.Base(absPath)+".*.24k.wav")); globErr == nil {
		for _, old := range stale {
			if old != cachedPath {
				_ = os.Remove(old)
			}
		}
	}

	tmpPath := cachedPath + ".tmp.wav"
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cmd := exec.CommandContext(
		ctx,
		ffmpegPath,
		"-y",
		"-v", "error",
		"-i", absPath,
		"-t", fastRefClipMaxSeconds,
		"-ac", "1",
		"-ar", fastRefClipSampleRate,
		"-c:a", "pcm_s16le",
		tmpPath,
	)
	if err := cmd.Run(); err != nil {
		_ = os.Remove(tmpPath)
		return absPath
	}

	info, statErr := os.Stat(tmpPath)
	if statErr != nil || info.Size() <= 44 {
		_ = os.Remove(tmpPath)
		return absPath
	}

	if err := os.Rename(tmpPath, cachedPath); err != nil {
		_ = os.Remove(tmpPath)
		return absPath
	}
	return cachedPath
}

// DeleteVoiceSample removes a reference audio clip (and any cached fast copy) from VoicesDir.
func (s *Service) DeleteVoiceSample(rawName string) error {
	absPath, err := s.ResolveVoiceSamplePath(rawName)
	if err != nil {
		return err
	}
	cacheDir := filepath.Join(filepath.Dir(absPath), fastRefClipCacheSubdir)
	if cached, globErr := filepath.Glob(filepath.Join(cacheDir, filepath.Base(absPath)+".*.24k.wav")); globErr == nil {
		for _, f := range cached {
			_ = os.Remove(f)
		}
	}
	return os.Remove(absPath)
}
