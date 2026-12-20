package household

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	dbhousehold "github.com/jurgisjaska/jorogumo/internal/database/household"
	"github.com/jurgisjaska/jorogumo/internal/runtime"
	"github.com/jurgisjaska/jorogumo/internal/speaker"
)

const (
	defaultDataFile   = "var/household.json"
	defaultSamplesDir = "var/voices/family"
	maxSampleBytes    = 15 * 1024 * 1024
)

var (
	// ErrMemberNotFound is returned when a household member ID or slug cannot be found.
	ErrMemberNotFound = errors.New("household member not found")
	// ErrSampleNotFound is returned when an enrolled voice sample cannot be found.
	ErrSampleNotFound = errors.New("voice sample not found")
	// ErrMemberNameRequired is returned when creating or updating a member without a name.
	ErrMemberNameRequired = errors.New("member name is required")
)

type (
	storedSample struct {
		ID          string    `json:"id"`
		Filename    string    `json:"filename"`
		DurationSec float64   `json:"duration_sec"`
		Engine      string    `json:"engine"`
		Embedding   []float64 `json:"embedding"`
		CreatedAt   time.Time `json:"created_at"`
	}

	storedMember struct {
		ID            string            `json:"id"`
		Slug          string            `json:"slug,omitempty"`
		Name          string            `json:"name"`
		Role          string            `json:"role"`
		Pronunciation string            `json:"pronunciation,omitempty"`
		TTSPhonetic   string            `json:"tts_phonetic,omitempty"`
		TTSForms      map[string]string `json:"tts_forms,omitempty"`
		STTAliases    []string          `json:"stt_aliases,omitempty"`
		MovieNotes    string            `json:"movie_notes,omitempty"`
		Samples       []storedSample    `json:"samples,omitempty"`
		Centroid      []float64         `json:"centroid,omitempty"`
		Engine        string            `json:"engine,omitempty"`
		Order         int               `json:"order,omitempty"`
	}

	storedPayload struct {
		Version int            `json:"version"`
		Members []storedMember `json:"members"`
	}

	// MemberInput holds editable fields for creating or updating a household member.
	MemberInput struct {
		Name          string            `json:"name"`
		Role          string            `json:"role"`
		Pronunciation string            `json:"pronunciation,omitempty"`
		TTSPhonetic   string            `json:"tts_phonetic,omitempty"`
		TTSForms      map[string]string `json:"tts_forms,omitempty"`
		STTAliases    []string          `json:"stt_aliases,omitempty"`
		MovieNotes    string            `json:"movie_notes,omitempty"`
	}

	// Overview combines the household roster, speaker engine status, and last detected speaker.
	Overview struct {
		Members       []runtime.HouseholdMember `json:"members"`
		ActiveSpeaker *runtime.ActiveSpeaker    `json:"active_speaker,omitempty"`
		VoiceIDReady  bool                      `json:"voice_id_ready"`
		SpeakerEngine speaker.Status            `json:"speaker_engine"`
	}

	// Service manages household member profiles, editable TTS pronunciations,
	// enrolled voiceprint clips, and automatic speaker identification.
	// When a MariaDB HouseholdRepository is attached, MariaDB is the source of truth;
	// otherwise it falls back gracefully to a local JSON file (for offline dev/tests).
	Service struct {
		state      *runtime.State
		speaker    *speaker.Service
		repo       dbhousehold.HouseholdRepository
		dataFile   string
		samplesDir string

		mu      sync.RWMutex
		members []storedMember
	}
)

// CreateService constructs a household management and speaker-enrollment Service.
func CreateService(state *runtime.State, speakerSvc *speaker.Service, dataFile, samplesDir string) *Service {
	if strings.TrimSpace(dataFile) == "" {
		dataFile = defaultDataFile
	}
	if strings.TrimSpace(samplesDir) == "" {
		samplesDir = defaultSamplesDir
	}
	return &Service{
		state:      state,
		speaker:    speakerSvc,
		dataFile:   dataFile,
		samplesDir: samplesDir,
	}
}

// SetRepository attaches a MariaDB HouseholdRepository for persisting family profiles and voiceprints.
func (s *Service) SetRepository(repo dbhousehold.HouseholdRepository) *Service {
	s.mu.Lock()
	s.repo = repo
	s.mu.Unlock()
	return s
}

// Bootstrap loads persisted family profiles and embeddings from MariaDB (migrating any legacy
// var/household.json file or seeding the default starter family on first run), or falls back to
// local file/in-memory state when no database is configured.
func (s *Service) Bootstrap() error {
	s.mu.RLock()
	repo := s.repo
	dataFile := s.dataFile
	s.mu.RUnlock()

	if repo != nil {
		if err := repo.EnsureSchema(); err != nil {
			s.bootstrapFallback()
			return err
		}

		rows, err := repo.FindAll()
		if err != nil {
			s.bootstrapFallback()
			return err
		}

		if len(rows) > 0 {
			loaded := make([]storedMember, 0, len(rows))
			for idx, row := range rows {
				m := entityToMember(row)
				if m.Order == 0 && idx > 0 {
					m.Order = idx
				}
				loaded = append(loaded, m)
			}
			s.mu.Lock()
			s.members = loaded
			s.syncStateLocked()
			s.mu.Unlock()
			return nil
		}

		// Database table is empty: migrate legacy JSON file if present, otherwise seed defaults.
		seed, migratedFromFile := loadLegacySeed(dataFile)
		if len(seed) == 0 {
			seed = starterStoredMembers()
		}

		for i := range seed {
			seed[i].Order = i
			entity := memberToEntity(seed[i])
			if err := repo.Create(&entity); err != nil {
				slog.Warn("failed seeding household member into database", "member", seed[i].Name, "error", err)
			} else {
				seed[i].ID = strconv.FormatUint(entity.ID, 10)
				for j := range seed[i].Samples {
					if j < len(entity.Samples) && entity.Samples[j].ID > 0 {
						seed[i].Samples[j].ID = strconv.FormatUint(entity.Samples[j].ID, 10)
					}
				}
			}
		}

		if migratedFromFile {
			slog.Info("migrated household members from legacy JSON file into MariaDB", "count", len(seed), "source", dataFile)
		}

		s.mu.Lock()
		s.members = seed
		s.syncStateLocked()
		s.mu.Unlock()
		return nil
	}

	s.bootstrapFallback()
	return nil
}

func (s *Service) bootstrapFallback() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if loaded, ok := loadLegacySeed(s.dataFile); ok && len(loaded) > 0 {
		s.members = loaded
		s.syncStateLocked()
		return
	}

	s.members = starterStoredMembers()
	s.syncStateLocked()
	_ = s.persistFileLocked()
}

// Overview returns all household members, enrollment status, speaker engine info, and current speaker.
func (s *Service) Overview() Overview {
	s.mu.RLock()
	members := s.publicMembersLocked()
	s.mu.RUnlock()

	voiceIDReady := false
	for _, m := range members {
		if m.Enrolled && m.SampleCount > 0 {
			voiceIDReady = true
			break
		}
	}

	var activeSpeaker *runtime.ActiveSpeaker
	if s.state != nil {
		activeSpeaker = s.state.ActiveSpeaker()
	}

	st := speaker.Status{Enabled: false, Engine: speaker.EngineAcousticGo}
	if s.speaker != nil {
		st = s.speaker.Status()
	}

	return Overview{
		Members:       members,
		ActiveSpeaker: activeSpeaker,
		VoiceIDReady:  voiceIDReady,
		SpeakerEngine: st,
	}
}

// List returns all household members.
func (s *Service) List() []runtime.HouseholdMember {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.publicMembersLocked()
}

// Get fetches a single household member by ID or slug.
func (s *Service) Get(idOrSlug string) (runtime.HouseholdMember, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	idx := s.findIndexLocked(idOrSlug)
	if idx == -1 {
		return runtime.HouseholdMember{}, false
	}
	return toPublicMember(s.members[idx]), true
}

// Create adds a new household member and persists it to MariaDB (or fallback file).
func (s *Service) Create(input MemberInput) (runtime.HouseholdMember, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return runtime.HouseholdMember{}, ErrMemberNameRequired
	}

	s.mu.Lock()
	slug := s.uniqueSlugLocked(name, "")
	order := len(s.members)
	nextID := s.nextMemberIDLocked()
	repo := s.repo

	m := storedMember{
		ID:            nextID,
		Slug:          slug,
		Name:          name,
		Role:          strings.TrimSpace(input.Role),
		Pronunciation: strings.TrimSpace(input.Pronunciation),
		TTSPhonetic:   strings.TrimSpace(input.TTSPhonetic),
		TTSForms:      cleanFormsMap(input.TTSForms),
		STTAliases:    cleanStringSlice(input.STTAliases),
		MovieNotes:    strings.TrimSpace(input.MovieNotes),
		Order:         order,
	}
	s.mu.Unlock()

	if repo != nil {
		entity := memberToEntity(m)
		entity.ID = 0
		if err := repo.Create(&entity); err != nil {
			return runtime.HouseholdMember{}, err
		}
		if entity.ID > 0 {
			m.ID = strconv.FormatUint(entity.ID, 10)
		}
	}

	s.mu.Lock()
	s.members = append(s.members, m)
	s.syncStateLocked()
	if repo == nil {
		if err := s.persistFileLocked(); err != nil {
			slog.Warn("failed persisting household file", "error", err)
		}
	}
	s.mu.Unlock()

	return toPublicMember(m), nil
}

// Update modifies a household member's profile and TTS pronunciation rules live.
func (s *Service) Update(idOrSlug string, input MemberInput) (runtime.HouseholdMember, error) {
	s.mu.Lock()
	idx := s.findIndexLocked(idOrSlug)
	if idx == -1 {
		s.mu.Unlock()
		return runtime.HouseholdMember{}, ErrMemberNotFound
	}
	m := cloneStoredMember(s.members[idx])
	repo := s.repo
	s.mu.Unlock()

	if name := strings.TrimSpace(input.Name); name != "" {
		m.Name = name
	}
	m.Role = strings.TrimSpace(input.Role)
	m.Pronunciation = strings.TrimSpace(input.Pronunciation)
	m.TTSPhonetic = strings.TrimSpace(input.TTSPhonetic)
	if input.TTSForms != nil {
		m.TTSForms = cleanFormsMap(input.TTSForms)
	} else if m.TTSPhonetic != "" {
		// Keep default name key synced with TTSPhonetic when caller doesn't send explicit map.
		if m.TTSForms == nil {
			m.TTSForms = make(map[string]string)
		}
		nameKey := strings.ToLower(m.Name)
		m.TTSForms[nameKey] = m.TTSPhonetic
		if strings.ContainsRune(nameKey, 'ė') {
			m.TTSForms[strings.ReplaceAll(nameKey, "ė", "e")] = m.TTSPhonetic
		}
	}
	if input.STTAliases != nil {
		m.STTAliases = cleanStringSlice(input.STTAliases)
	}
	m.MovieNotes = strings.TrimSpace(input.MovieNotes)

	if repo != nil {
		entity := memberToEntity(m)
		if err := repo.Update(&entity); err != nil {
			return runtime.HouseholdMember{}, err
		}
	}

	s.mu.Lock()
	if curIdx := s.findIndexLocked(m.ID); curIdx != -1 {
		s.members[curIdx] = m
	}
	s.syncStateLocked()
	if repo == nil {
		if err := s.persistFileLocked(); err != nil {
			slog.Warn("failed persisting household file", "error", err)
		}
	}
	s.mu.Unlock()

	return toPublicMember(m), nil
}

// Delete removes a household member and their enrolled voice clips.
func (s *Service) Delete(idOrSlug string) error {
	s.mu.Lock()
	idx := s.findIndexLocked(idOrSlug)
	if idx == -1 {
		s.mu.Unlock()
		return ErrMemberNotFound
	}
	target := s.members[idx]
	repo := s.repo
	samplesDir := s.samplesDir
	s.mu.Unlock()

	if repo != nil {
		if parsedID, err := strconv.ParseUint(strings.TrimSpace(target.ID), 10, 64); err == nil && parsedID > 0 {
			if err := repo.Delete(parsedID); err != nil {
				return err
			}
		}
	}

	s.mu.Lock()
	if curIdx := s.findIndexLocked(target.ID); curIdx != -1 {
		s.members = append(s.members[:curIdx], s.members[curIdx+1:]...)
	}
	if target.Slug != "" {
		_ = os.RemoveAll(filepath.Join(samplesDir, target.Slug))
	}
	if target.ID != "" && target.ID != target.Slug {
		_ = os.RemoveAll(filepath.Join(samplesDir, target.ID))
	}
	s.syncStateLocked()
	var fileErr error
	if repo == nil {
		fileErr = s.persistFileLocked()
	}
	s.mu.Unlock()
	return fileErr
}

// EnrollSample saves a voice sample clip for memberID (ID or slug), extracts its speaker embedding,
// updates the member's centroid, and persists to MariaDB (or fallback file).
func (s *Service) EnrollSample(ctx context.Context, memberID, filename string, audioBytes []byte) (runtime.HouseholdMember, runtime.HouseholdVoiceSample, error) {
	if len(audioBytes) == 0 {
		return runtime.HouseholdMember{}, runtime.HouseholdVoiceSample{}, errors.New("audio sample is empty")
	}
	if len(audioBytes) > maxSampleBytes {
		return runtime.HouseholdMember{}, runtime.HouseholdVoiceSample{}, errors.New("audio sample exceeds 15 MB limit")
	}
	if s.speaker == nil {
		return runtime.HouseholdMember{}, runtime.HouseholdVoiceSample{}, errors.New("speaker engine is unavailable")
	}

	s.mu.RLock()
	idx := s.findIndexLocked(memberID)
	var canonicalID, dirName, nextSampleID string
	if idx != -1 {
		canonicalID = s.members[idx].ID
		dirName = s.members[idx].sampleDirName()
		nextSampleID = s.nextSampleIDLocked()
	}
	s.mu.RUnlock()
	if idx == -1 {
		return runtime.HouseholdMember{}, runtime.HouseholdVoiceSample{}, ErrMemberNotFound
	}

	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(filename)))
	switch ext {
	case ".wav", ".webm", ".mp3", ".m4a", ".ogg", ".flac":
	default:
		ext = ".wav"
	}

	embRes, err := s.speaker.Embed(ctx, audioBytes, "enroll"+ext)
	if err != nil {
		return runtime.HouseholdMember{}, runtime.HouseholdVoiceSample{}, fmt.Errorf("failed extracting voiceprint: %w", err)
	}

	cleanFilename := fmt.Sprintf("sample-%s-%d%s", nextSampleID, time.Now().UnixMilli(), ext)
	memberDir := filepath.Join(s.samplesDir, dirName)
	if err := os.MkdirAll(memberDir, 0o755); err != nil {
		return runtime.HouseholdMember{}, runtime.HouseholdVoiceSample{}, err
	}
	sampleDiskPath := filepath.Join(memberDir, cleanFilename)
	if err := os.WriteFile(sampleDiskPath, audioBytes, 0o644); err != nil {
		return runtime.HouseholdMember{}, runtime.HouseholdVoiceSample{}, err
	}

	now := time.Now().UTC()
	stored := storedSample{
		ID:          nextSampleID,
		Filename:    cleanFilename,
		DurationSec: embRes.DurationSec,
		Engine:      embRes.Engine,
		Embedding:   embRes.Embedding,
		CreatedAt:   now,
	}

	s.mu.Lock()
	idx = s.findIndexLocked(canonicalID)
	if idx == -1 {
		s.mu.Unlock()
		_ = os.Remove(sampleDiskPath)
		return runtime.HouseholdMember{}, runtime.HouseholdVoiceSample{}, ErrMemberNotFound
	}
	updated := cloneStoredMember(s.members[idx])
	updated.Samples = append(updated.Samples, stored)
	recomputeCentroid(&updated, embRes.Engine)
	repo := s.repo
	s.mu.Unlock()

	if repo != nil {
		entity := memberToEntity(updated)
		if len(entity.Samples) > 0 {
			entity.Samples[len(entity.Samples)-1].ID = 0
		}
		if err := repo.Update(&entity); err != nil {
			_ = os.Remove(sampleDiskPath)
			return runtime.HouseholdMember{}, runtime.HouseholdVoiceSample{}, err
		}
		if len(entity.Samples) == len(updated.Samples) {
			for i := range entity.Samples {
				if entity.Samples[i].ID > 0 {
					updated.Samples[i].ID = strconv.FormatUint(entity.Samples[i].ID, 10)
				}
			}
			stored = updated.Samples[len(updated.Samples)-1]
		}
	}

	s.mu.Lock()
	if curIdx := s.findIndexLocked(canonicalID); curIdx != -1 {
		s.members[curIdx] = updated
	}
	s.syncStateLocked()
	if repo == nil {
		if err := s.persistFileLocked(); err != nil {
			slog.Warn("failed persisting household voiceprint", "member_id", canonicalID, "error", err)
		}
	}
	s.mu.Unlock()

	pubSample := runtime.HouseholdVoiceSample{
		ID:          stored.ID,
		Filename:    stored.Filename,
		URL:         sampleURL(canonicalID, stored.ID),
		DurationSec: stored.DurationSec,
		Engine:      stored.Engine,
		CreatedAt:   stored.CreatedAt,
	}
	return toPublicMember(updated), pubSample, nil
}

// SamplePath returns the on-disk file path and filename of an enrolled voice sample.
func (s *Service) SamplePath(memberID, sampleID string) (string, string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	idx := s.findIndexLocked(memberID)
	if idx == -1 {
		return "", "", ErrMemberNotFound
	}
	m := s.members[idx]
	for _, sample := range m.Samples {
		if sample.ID == strings.TrimSpace(sampleID) {
			return s.resolveSamplePathLocked(m, sample.Filename), sample.Filename, nil
		}
	}
	return "", "", ErrSampleNotFound
}

// DeleteSample removes an enrolled sample clip and recomputes the member's centroid.
func (s *Service) DeleteSample(memberID, sampleID string) (runtime.HouseholdMember, error) {
	s.mu.Lock()
	idx := s.findIndexLocked(memberID)
	if idx == -1 {
		s.mu.Unlock()
		return runtime.HouseholdMember{}, ErrMemberNotFound
	}
	m := cloneStoredMember(s.members[idx])
	found := -1
	for i, sample := range m.Samples {
		if sample.ID == strings.TrimSpace(sampleID) {
			found = i
			break
		}
	}
	if found == -1 {
		s.mu.Unlock()
		return runtime.HouseholdMember{}, ErrSampleNotFound
	}

	removed := m.Samples[found]
	removedPath := s.resolveSamplePathLocked(m, removed.Filename)
	m.Samples = append(m.Samples[:found], m.Samples[found+1:]...)
	recomputeCentroid(&m, m.Engine)
	repo := s.repo
	s.mu.Unlock()

	if repo != nil {
		entity := memberToEntity(m)
		if err := repo.Update(&entity); err != nil {
			return runtime.HouseholdMember{}, err
		}
	}

	_ = os.Remove(removedPath)

	s.mu.Lock()
	if curIdx := s.findIndexLocked(m.ID); curIdx != -1 {
		s.members[curIdx] = m
	}
	s.syncStateLocked()
	if repo == nil {
		if err := s.persistFileLocked(); err != nil {
			slog.Warn("failed persisting household after sample delete", "error", err)
		}
	}
	s.mu.Unlock()

	return toPublicMember(m), nil
}

// HasEnrolledSpeakers reports whether at least one household member has an enrolled voiceprint.
func (s *Service) HasEnrolledSpeakers() bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, m := range s.members {
		if len(m.Centroid) > 0 && len(m.Samples) > 0 {
			return true
		}
	}
	return false
}

// Identify extracts a speaker embedding from audioBytes and compares it against enrolled family members.
// If a member matches confidently, runtime.State's ActiveSpeaker is updated automatically.
func (s *Service) Identify(ctx context.Context, audioBytes []byte, filename string) (speaker.MatchResult, error) {
	if s == nil || s.speaker == nil || len(audioBytes) == 0 {
		return speaker.MatchResult{}, nil
	}

	s.mu.RLock()
	hasSamples := false
	for _, m := range s.members {
		if len(m.Samples) > 0 {
			hasSamples = true
			break
		}
	}
	s.mu.RUnlock()
	if !hasSamples {
		return speaker.MatchResult{}, nil
	}

	embRes, err := s.speaker.Embed(ctx, audioBytes, filename)
	if err != nil {
		return speaker.MatchResult{}, err
	}

	// If any enrolled samples were previously computed with a different engine (e.g. fallback acoustic-go
	// before MLX CAM++ warmed up), re-embed them lazily on disk so dimensions and model space match!
	s.ensureEmbeddingsForEngine(ctx, embRes.Engine)

	s.mu.RLock()
	candidates := make([]speaker.Candidate, 0, len(s.members))
	for _, m := range s.members {
		var matching [][]float64
		for _, sample := range m.Samples {
			if len(sample.Embedding) == len(embRes.Embedding) && (sample.Engine == "" || sample.Engine == embRes.Engine) {
				matching = append(matching, sample.Embedding)
			}
		}
		if len(matching) == 0 {
			continue
		}
		centroid := m.Centroid
		if len(centroid) != len(embRes.Embedding) || m.Engine != embRes.Engine {
			centroid = speaker.Centroid(matching)
		}
		candidates = append(candidates, speaker.Candidate{
			MemberID:   m.ID,
			Name:       m.Name,
			Engine:     embRes.Engine,
			Centroid:   centroid,
			Embeddings: matching,
		})
	}
	s.mu.RUnlock()

	match := speaker.MatchEmbedding(embRes.Embedding, embRes.Engine, embRes.LatencyMs, candidates)
	if match.Matched && s.state != nil {
		s.state.SetActiveSpeaker(&runtime.ActiveSpeaker{
			MemberID:   match.MemberID,
			Name:       match.Name,
			Confidence: match.Confidence,
			Engine:     match.Engine,
			DetectedAt: time.Now().UTC(),
		})
	}
	return match, nil
}

func (s *Service) ensureEmbeddingsForEngine(ctx context.Context, engine string) {
	type reembedTask struct {
		memberID string
		sampleID string
		path     string
		filename string
	}

	s.mu.RLock()
	var tasks []reembedTask
	for _, m := range s.members {
		for _, sample := range m.Samples {
			if sample.Engine != engine {
				tasks = append(tasks, reembedTask{
					memberID: m.ID,
					sampleID: sample.ID,
					path:     s.resolveSamplePathLocked(m, sample.Filename),
					filename: sample.Filename,
				})
			}
		}
	}
	repo := s.repo
	s.mu.RUnlock()

	if len(tasks) == 0 {
		return
	}

	touchedMembers := make(map[string]storedMember)
	for _, task := range tasks {
		raw, err := os.ReadFile(task.path)
		if err != nil {
			continue
		}
		res, err := s.speaker.Embed(ctx, raw, task.filename)
		if err != nil || res.Engine != engine {
			continue
		}
		s.mu.Lock()
		if idx := s.findIndexLocked(task.memberID); idx != -1 {
			m := cloneStoredMember(s.members[idx])
			for j := range m.Samples {
				if m.Samples[j].ID == task.sampleID {
					m.Samples[j].Embedding = res.Embedding
					m.Samples[j].Engine = res.Engine
					m.Samples[j].DurationSec = res.DurationSec
					break
				}
			}
			recomputeCentroid(&m, engine)
			s.members[idx] = m
			touchedMembers[m.ID] = m
		}
		s.mu.Unlock()
	}

	if len(touchedMembers) == 0 {
		return
	}

	if repo != nil {
		for _, m := range touchedMembers {
			entity := memberToEntity(m)
			if err := repo.Update(&entity); err != nil {
				slog.Warn("failed updating re-embedded household voiceprints in database", "member", m.Name, "error", err)
			}
		}
	}

	s.mu.Lock()
	s.syncStateLocked()
	if repo == nil {
		_ = s.persistFileLocked()
	}
	s.mu.Unlock()
}

func recomputeCentroid(m *storedMember, preferredEngine string) {
	if len(m.Samples) == 0 {
		m.Centroid = nil
		m.Engine = ""
		return
	}
	engine := preferredEngine
	if engine == "" {
		engine = m.Samples[len(m.Samples)-1].Engine
	}
	var vecs [][]float64
	for _, sample := range m.Samples {
		if len(sample.Embedding) > 0 && (engine == "" || sample.Engine == engine) {
			vecs = append(vecs, sample.Embedding)
		}
	}
	if len(vecs) == 0 {
		for _, sample := range m.Samples {
			if len(sample.Embedding) > 0 {
				vecs = append(vecs, sample.Embedding)
				engine = sample.Engine
			}
		}
	}
	m.Centroid = speaker.Centroid(vecs)
	m.Engine = engine
}

func (m storedMember) sampleDirName() string {
	if strings.TrimSpace(m.Slug) != "" {
		return strings.TrimSpace(m.Slug)
	}
	return strings.TrimSpace(m.ID)
}

func (s *Service) resolveSamplePathLocked(m storedMember, filename string) string {
	primary := filepath.Join(s.samplesDir, m.sampleDirName(), filename)
	if _, err := os.Stat(primary); err == nil {
		return primary
	}
	if m.ID != "" && m.ID != m.sampleDirName() {
		alt := filepath.Join(s.samplesDir, m.ID, filename)
		if _, err := os.Stat(alt); err == nil {
			return alt
		}
	}
	return primary
}

func (s *Service) findIndexLocked(idOrSlug string) int {
	needle := strings.TrimSpace(idOrSlug)
	if needle == "" {
		return -1
	}
	for i, m := range s.members {
		if strings.EqualFold(m.ID, needle) || (m.Slug != "" && strings.EqualFold(m.Slug, needle)) {
			return i
		}
	}
	return -1
}

func (s *Service) uniqueSlugLocked(base, excludeID string) string {
	candidate := slugifyMember(base)
	if !s.slugExistsLocked(candidate, excludeID) {
		return candidate
	}
	for i := 2; ; i++ {
		next := fmt.Sprintf("%s-%d", candidate, i)
		if !s.slugExistsLocked(next, excludeID) {
			return next
		}
	}
}

var memberSlugFoldReplacer = strings.NewReplacer(
	"ą", "a", "č", "c", "ę", "e", "ė", "e", "į", "i", "š", "s", "ų", "u", "ū", "u", "ž", "z",
)

func slugifyMember(raw string) string {
	folded := memberSlugFoldReplacer.Replace(strings.ToLower(strings.TrimSpace(raw)))
	return runtime.SlugifyCharacter(folded)
}

func (s *Service) slugExistsLocked(slug, excludeID string) bool {
	for _, m := range s.members {
		if excludeID != "" && m.ID == excludeID {
			continue
		}
		if strings.EqualFold(m.Slug, slug) {
			return true
		}
	}
	return false
}

func (s *Service) publicMembersLocked() []runtime.HouseholdMember {
	out := make([]runtime.HouseholdMember, len(s.members))
	for i, m := range s.members {
		out[i] = toPublicMember(m)
	}
	return out
}

func (s *Service) syncStateLocked() {
	members := s.publicMembersLocked()
	runtime.SetLiveHousehold(members)
	if s.state != nil {
		s.state.SetHousehold(members)
	}
}

func (s *Service) persistFileLocked() error {
	if strings.TrimSpace(s.dataFile) == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.dataFile), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(storedPayload{
		Version: 1,
		Members: s.members,
	}, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.dataFile + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.dataFile)
}

func starterStoredMembers() []storedMember {
	starters := runtime.DefaultHousehold()
	out := make([]storedMember, 0, len(starters))
	for i, m := range starters {
		out = append(out, storedMember{
			ID:            m.ID,
			Slug:          m.Slug,
			Name:          m.Name,
			Role:          m.Role,
			Pronunciation: m.Pronunciation,
			TTSPhonetic:   m.TTSPhonetic,
			TTSForms:      cloneStringMap(m.TTSForms),
			STTAliases:    append([]string(nil), m.STTAliases...),
			MovieNotes:    m.MovieNotes,
			Order:         i,
		})
	}
	return out
}

func loadLegacySeed(dataFile string) ([]storedMember, bool) {
	if strings.TrimSpace(dataFile) == "" {
		return nil, false
	}
	data, err := os.ReadFile(dataFile)
	if err != nil || len(data) == 0 {
		return nil, false
	}
	var payload storedPayload
	if err := json.Unmarshal(data, &payload); err != nil || len(payload.Members) == 0 {
		return nil, false
	}

	usedSlugs := make(map[string]bool, len(payload.Members))
	normalized := make([]storedMember, 0, len(payload.Members))
	for idx, raw := range payload.Members {
		m := normalizeLegacyMember(raw, idx, usedSlugs)
		normalized = append(normalized, m)
	}
	return normalized, true
}

func (s *Service) nextMemberIDLocked() string {
	var maxID uint64
	for _, m := range s.members {
		if n, err := strconv.ParseUint(strings.TrimSpace(m.ID), 10, 64); err == nil && n > maxID {
			maxID = n
		}
	}
	return strconv.FormatUint(maxID+1, 10)
}

func (s *Service) nextSampleIDLocked() string {
	var maxID uint64
	for _, m := range s.members {
		for _, sample := range m.Samples {
			if n, err := strconv.ParseUint(strings.TrimSpace(sample.ID), 10, 64); err == nil && n > maxID {
				maxID = n
			}
		}
	}
	return strconv.FormatUint(maxID+1, 10)
}

func normalizeLegacyMember(raw storedMember, order int, usedSlugs map[string]bool) storedMember {
	m := cloneStoredMember(raw)
	m.Order = order

	slug := strings.TrimSpace(m.Slug)
	if slug == "" {
		if _, err := strconv.ParseUint(strings.TrimSpace(m.ID), 10, 64); err != nil && strings.TrimSpace(m.ID) != "" {
			slug = slugifyMember(m.ID)
		} else {
			slug = slugifyMember(m.Name)
		}
	}
	baseSlug := slug
	for i := 2; usedSlugs[strings.ToLower(slug)]; i++ {
		slug = fmt.Sprintf("%s-%d", baseSlug, i)
	}
	usedSlugs[strings.ToLower(slug)] = true
	m.Slug = slug

	if _, err := strconv.ParseUint(strings.TrimSpace(m.ID), 10, 64); err != nil {
		m.ID = starterIDForSlug(slug, order)
	}

	for i := range m.Samples {
		if _, err := strconv.ParseUint(strings.TrimSpace(m.Samples[i].ID), 10, 64); err != nil {
			m.Samples[i].ID = strconv.Itoa(i + 1)
		}
	}
	return m
}

func starterIDForSlug(slug string, order int) string {
	switch strings.ToLower(strings.TrimSpace(slug)) {
	case "jurgis":
		return runtime.StarterJurgisID
	case "danute":
		return runtime.StarterDanuteID
	case "ema":
		return runtime.StarterEmaID
	default:
		return strconv.Itoa(order + 10)
	}
}

func memberToEntity(m storedMember) dbhousehold.Member {
	memberID, _ := strconv.ParseUint(strings.TrimSpace(m.ID), 10, 64)
	slug := strings.TrimSpace(m.Slug)
	if slug == "" {
		slug = slugifyMember(m.Name)
	}

	formsJSON := "{}"
	if len(m.TTSForms) > 0 {
		if raw, err := json.Marshal(m.TTSForms); err == nil {
			formsJSON = string(raw)
		}
	}
	aliasesJSON := "[]"
	if len(m.STTAliases) > 0 {
		if raw, err := json.Marshal(m.STTAliases); err == nil {
			aliasesJSON = string(raw)
		}
	}
	var centroidJSON *string
	if len(m.Centroid) > 0 {
		if raw, err := json.Marshal(m.Centroid); err == nil {
			s := string(raw)
			centroidJSON = &s
		}
	}

	now := time.Now().UTC()
	samples := make([]dbhousehold.VoiceSample, 0, len(m.Samples))
	for _, sample := range m.Samples {
		sampleID, _ := strconv.ParseUint(strings.TrimSpace(sample.ID), 10, 64)
		var embJSON *string
		if len(sample.Embedding) > 0 {
			if raw, err := json.Marshal(sample.Embedding); err == nil {
				s := string(raw)
				embJSON = &s
			}
		}
		createdAt := sample.CreatedAt
		if createdAt.IsZero() {
			createdAt = now
		}
		samples = append(samples, dbhousehold.VoiceSample{
			ID:            sampleID,
			MemberID:      memberID,
			Filename:      sample.Filename,
			DurationSec:   sample.DurationSec,
			Engine:        sample.Engine,
			EmbeddingJSON: embJSON,
			CreatedAt:     createdAt,
		})
	}

	return dbhousehold.Member{
		ID:             memberID,
		Slug:           slug,
		Name:           m.Name,
		Role:           m.Role,
		Pronunciation:  m.Pronunciation,
		TTSPhonetic:    m.TTSPhonetic,
		TTSFormsJSON:   formsJSON,
		STTAliasesJSON: aliasesJSON,
		MovieNotes:     m.MovieNotes,
		SpeakerEngine:  m.Engine,
		CentroidJSON:   centroidJSON,
		Order:          m.Order,
		CreatedAt:      now,
		Samples:        samples,
	}
}

func entityToMember(row dbhousehold.Member) storedMember {
	var forms map[string]string
	if strings.TrimSpace(row.TTSFormsJSON) != "" {
		_ = json.Unmarshal([]byte(row.TTSFormsJSON), &forms)
		if len(forms) == 0 {
			forms = nil
		}
	}
	var aliases []string
	if strings.TrimSpace(row.STTAliasesJSON) != "" {
		_ = json.Unmarshal([]byte(row.STTAliasesJSON), &aliases)
		if len(aliases) == 0 {
			aliases = nil
		}
	}
	var centroid []float64
	if row.CentroidJSON != nil && strings.TrimSpace(*row.CentroidJSON) != "" {
		_ = json.Unmarshal([]byte(*row.CentroidJSON), &centroid)
	}

	samples := make([]storedSample, 0, len(row.Samples))
	for _, s := range row.Samples {
		var emb []float64
		if s.EmbeddingJSON != nil && strings.TrimSpace(*s.EmbeddingJSON) != "" {
			_ = json.Unmarshal([]byte(*s.EmbeddingJSON), &emb)
		}
		samples = append(samples, storedSample{
			ID:          strconv.FormatUint(s.ID, 10),
			Filename:    s.Filename,
			DurationSec: s.DurationSec,
			Engine:      s.Engine,
			Embedding:   emb,
			CreatedAt:   s.CreatedAt,
		})
	}

	return storedMember{
		ID:            strconv.FormatUint(row.ID, 10),
		Slug:          row.Slug,
		Name:          row.Name,
		Role:          row.Role,
		Pronunciation: row.Pronunciation,
		TTSPhonetic:   row.TTSPhonetic,
		TTSForms:      forms,
		STTAliases:    aliases,
		MovieNotes:    row.MovieNotes,
		Samples:       samples,
		Centroid:      centroid,
		Engine:        row.SpeakerEngine,
		Order:         row.Order,
	}
}

func cloneStoredMember(src storedMember) storedMember {
	cp := src
	cp.TTSForms = cloneStringMap(src.TTSForms)
	if len(src.STTAliases) > 0 {
		cp.STTAliases = append([]string(nil), src.STTAliases...)
	}
	if len(src.Centroid) > 0 {
		cp.Centroid = append([]float64(nil), src.Centroid...)
	}
	if len(src.Samples) > 0 {
		cp.Samples = make([]storedSample, len(src.Samples))
		for i, sample := range src.Samples {
			sc := sample
			if len(sample.Embedding) > 0 {
				sc.Embedding = append([]float64(nil), sample.Embedding...)
			}
			cp.Samples[i] = sc
		}
	}
	return cp
}

func toPublicMember(m storedMember) runtime.HouseholdMember {
	samples := make([]runtime.HouseholdVoiceSample, 0, len(m.Samples))
	for _, sample := range m.Samples {
		samples = append(samples, runtime.HouseholdVoiceSample{
			ID:          sample.ID,
			Filename:    sample.Filename,
			URL:         sampleURL(m.ID, sample.ID),
			DurationSec: sample.DurationSec,
			Engine:      sample.Engine,
			CreatedAt:   sample.CreatedAt,
		})
	}
	return runtime.HouseholdMember{
		ID:            m.ID,
		Slug:          m.Slug,
		Name:          m.Name,
		Role:          m.Role,
		Pronunciation: m.Pronunciation,
		TTSPhonetic:   m.TTSPhonetic,
		TTSForms:      cloneStringMap(m.TTSForms),
		STTAliases:    append([]string(nil), m.STTAliases...),
		MovieNotes:    m.MovieNotes,
		Enrolled:      len(m.Centroid) > 0 && len(m.Samples) > 0,
		SampleCount:   len(m.Samples),
		Samples:       samples,
	}
}

func sampleURL(memberID, sampleID string) string {
	return "/admin/household/" + url.PathEscape(memberID) + "/samples/" + url.PathEscape(sampleID)
}

func cloneStringMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func cleanFormsMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		ck := strings.ToLower(strings.TrimSpace(k))
		cv := strings.TrimSpace(v)
		if ck != "" && cv != "" {
			out[ck] = cv
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func cleanStringSlice(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	seen := make(map[string]struct{}, len(in))
	for _, item := range in {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, trimmed)
	}
	return out
}
