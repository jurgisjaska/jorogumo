package household

import (
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"testing"

	dbhousehold "github.com/jurgisjaska/jorogumo/internal/database/household"
	"github.com/jurgisjaska/jorogumo/internal/runtime"
	"github.com/jurgisjaska/jorogumo/internal/speaker"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubHouseholdRepo struct {
	schemaEnsured bool
	items         map[uint64]dbhousehold.Member
	nextID        uint64
	nextSampleID  uint64
}

func newStubHouseholdRepo() *stubHouseholdRepo {
	return &stubHouseholdRepo{items: make(map[uint64]dbhousehold.Member)}
}

func (r *stubHouseholdRepo) EnsureSchema() error {
	r.schemaEnsured = true
	return nil
}

func (r *stubHouseholdRepo) Find(id uint64) (*dbhousehold.Member, error) {
	m, ok := r.items[id]
	if !ok {
		return nil, ErrMemberNotFound
	}
	return &m, nil
}

func (r *stubHouseholdRepo) FindBySlug(slug string) (*dbhousehold.Member, error) {
	for _, m := range r.items {
		if m.Slug == slug {
			cp := m
			return &cp, nil
		}
	}
	return nil, ErrMemberNotFound
}

func (r *stubHouseholdRepo) FindAll() (dbhousehold.Members, error) {
	out := make(dbhousehold.Members, 0, len(r.items))
	for _, m := range r.items {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Order != out[j].Order {
			return out[i].Order < out[j].Order
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func (r *stubHouseholdRepo) Save(entity *dbhousehold.Member) error {
	if entity.ID == 0 {
		return r.Create(entity)
	}
	return r.Update(entity)
}

func (r *stubHouseholdRepo) Create(entity *dbhousehold.Member) error {
	if entity.ID == 0 {
		r.nextID++
		entity.ID = r.nextID
	} else if entity.ID > r.nextID {
		r.nextID = entity.ID
	}
	for i := range entity.Samples {
		if entity.Samples[i].ID == 0 {
			r.nextSampleID++
			entity.Samples[i].ID = r.nextSampleID
		} else if entity.Samples[i].ID > r.nextSampleID {
			r.nextSampleID = entity.Samples[i].ID
		}
	}
	cp := *entity
	cp.Samples = append([]dbhousehold.VoiceSample(nil), entity.Samples...)
	r.items[cp.ID] = cp
	return nil
}

func (r *stubHouseholdRepo) Update(entity *dbhousehold.Member) error {
	for i := range entity.Samples {
		if entity.Samples[i].ID == 0 {
			r.nextSampleID++
			entity.Samples[i].ID = r.nextSampleID
		} else if entity.Samples[i].ID > r.nextSampleID {
			r.nextSampleID = entity.Samples[i].ID
		}
	}
	cp := *entity
	cp.Samples = append([]dbhousehold.VoiceSample(nil), entity.Samples...)
	r.items[cp.ID] = cp
	return nil
}

func (r *stubHouseholdRepo) Delete(id uint64) error {
	delete(r.items, id)
	return nil
}

func makeHouseholdTestWAV(sampleRate int, durationSec, baseFreqHz float64) []byte {
	n := int(float64(sampleRate) * durationSec)
	pcm := make([]byte, n*2)
	for i := 0; i < n; i++ {
		t := float64(i) / float64(sampleRate)
		s := 0.45*math.Sin(2*math.Pi*baseFreqHz*t) +
			0.25*math.Sin(2*math.Pi*baseFreqHz*2*t) +
			0.15*math.Sin(2*math.Pi*baseFreqHz*3*t)
		v := int16(math.Max(-1, math.Min(1, s)) * 30000)
		binary.LittleEndian.PutUint16(pcm[i*2:i*2+2], uint16(v))
	}
	buf := bytes.NewBuffer(make([]byte, 0, 44+len(pcm)))
	buf.WriteString("RIFF")
	_ = binary.Write(buf, binary.LittleEndian, uint32(36+len(pcm)))
	buf.WriteString("WAVE")
	buf.WriteString("fmt ")
	_ = binary.Write(buf, binary.LittleEndian, uint32(16))
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(buf, binary.LittleEndian, uint32(sampleRate))
	_ = binary.Write(buf, binary.LittleEndian, uint32(sampleRate*2))
	_ = binary.Write(buf, binary.LittleEndian, uint16(2))
	_ = binary.Write(buf, binary.LittleEndian, uint16(16))
	buf.WriteString("data")
	_ = binary.Write(buf, binary.LittleEndian, uint32(len(pcm)))
	buf.Write(pcm)
	return buf.Bytes()
}

func TestHouseholdPersistenceEnrollmentAndIdentification(t *testing.T) {
	tmp := t.TempDir()
	dataFile := filepath.Join(tmp, "household.json")
	samplesDir := filepath.Join(tmp, "family")

	state := runtime.CreateState("local-mock")
	spk := speaker.CreateService(speaker.Config{Enabled: false}) // pure-Go fallback for deterministic tests
	svc := CreateService(state, spk, dataFile, samplesDir)
	require.NoError(t, svc.Bootstrap())
	t.Cleanup(func() { runtime.SetLiveHousehold(nil) })

	members := svc.List()
	require.Len(t, members, 3)
	assert.Equal(t, "Jurgis", members[0].Name)
	assert.Equal(t, "jurgis", members[0].Slug)
	assert.False(t, svc.HasEnrolledSpeakers())

	// Update Jurgis's phonetic spelling live (by slug) and verify live pronunciation map updates.
	updated, err := svc.Update("jurgis", MemberInput{
		Name:        "Jurgis",
		Role:        members[0].Role,
		TTSPhonetic: "Yur-ghis",
	})
	require.NoError(t, err)
	assert.Equal(t, "Yur-ghis", updated.TTSPhonetic)
	assert.Equal(t, "Yur-ghis", runtime.HouseholdTTSPronunciations()["jurgis"])

	// Enroll voice samples for Jurgis and Ema.
	jurgisWAV := makeHouseholdTestWAV(16000, 0.9, 115.0)
	emaWAV := makeHouseholdTestWAV(16000, 0.9, 310.0)

	m1, sample1, err := svc.EnrollSample(context.Background(), "jurgis", "jurgis.wav", jurgisWAV)
	require.NoError(t, err)
	assert.True(t, m1.Enrolled)
	assert.Equal(t, 1, m1.SampleCount)
	assert.NotEmpty(t, sample1.URL)

	_, _, err = svc.EnrollSample(context.Background(), "ema", "ema.wav", emaWAV)
	require.NoError(t, err)
	assert.True(t, svc.HasEnrolledSpeakers())
	assert.True(t, state.Snapshot().VoiceIDReady)

	// Identify a probe clip from Jurgis.
	match, err := svc.Identify(context.Background(), makeHouseholdTestWAV(16000, 0.7, 118.0), "probe.wav")
	require.NoError(t, err)
	assert.True(t, match.Matched)
	assert.Equal(t, "Jurgis", match.Name)
	require.NotNil(t, state.ActiveSpeaker())
	assert.Equal(t, "Jurgis", state.ActiveSpeaker().Name)

	// Simulate Brain restart -> persisted file restores phonetic spelling & enrolled voiceprints.
	state2 := runtime.CreateState("local-mock")
	svc2 := CreateService(state2, spk, dataFile, samplesDir)
	require.NoError(t, svc2.Bootstrap())
	reloaded, ok := svc2.Get("jurgis")
	require.True(t, ok)
	assert.Equal(t, "Yur-ghis", reloaded.TTSPhonetic)
	assert.True(t, reloaded.Enrolled)
	assert.Equal(t, 1, reloaded.SampleCount)
}

func TestHouseholdDatabaseRepositoryAndLegacyMigration(t *testing.T) {
	tmp := t.TempDir()
	legacyFile := filepath.Join(tmp, "household.json")
	samplesDir := filepath.Join(tmp, "family")

	// Write a legacy var/household.json file with slug IDs and custom notes.
	legacyJSON := `{
		"version": 1,
		"members": [
			{
				"id": "jurgis",
				"name": "Jurgis",
				"role": "dad and creator",
				"tts_phonetic": "Yur-giss",
				"tts_forms": {"jurgis": "Yur-giss"},
				"stt_aliases": ["Jurgi"]
			},
			{
				"id": "ema",
				"name": "Ema",
				"role": "daughter",
				"tts_phonetic": "Emma",
				"movie_notes": "age 9"
			}
		]
	}`
	require.NoError(t, os.WriteFile(legacyFile, []byte(legacyJSON), 0o644))

	repo := newStubHouseholdRepo()
	state := runtime.CreateState("local-mock")
	spk := speaker.CreateService(speaker.Config{Enabled: false})

	svc := CreateService(state, spk, legacyFile, samplesDir).SetRepository(repo)
	require.NoError(t, svc.Bootstrap())
	t.Cleanup(func() { runtime.SetLiveHousehold(nil) })

	// EnsureSchema ran and legacy JSON was migrated into DB with simple numeric IDs & slugs.
	assert.True(t, repo.schemaEnsured)
	persisted, err := repo.FindAll()
	require.NoError(t, err)
	require.Len(t, persisted, 2)
	assert.Equal(t, runtime.StarterJurgisID, strconv.FormatUint(persisted[0].ID, 10))
	assert.Equal(t, "jurgis", persisted[0].Slug)
	assert.Equal(t, runtime.StarterEmaID, strconv.FormatUint(persisted[1].ID, 10))
	assert.Equal(t, "age 9", persisted[1].MovieNotes)

	// Create, update, enroll sample, and delete sample persist through MariaDB repo.
	created, err := svc.Create(MemberInput{
		Name:        "Danutė",
		Role:        "mom",
		TTSPhonetic: "Dah-noo-teh",
	})
	require.NoError(t, err)
	createdNum, parseErr := strconv.ParseUint(created.ID, 10, 64)
	require.NoError(t, parseErr)
	assert.Greater(t, createdNum, uint64(0))
	assert.Equal(t, "danute", created.Slug)

	enrolled, sample, err := svc.EnrollSample(context.Background(), created.ID, "danute.wav", makeHouseholdTestWAV(16000, 0.9, 230.0))
	require.NoError(t, err)
	assert.True(t, enrolled.Enrolled)
	assert.Equal(t, 1, enrolled.SampleCount)
	sampleNum, parseErr := strconv.ParseUint(sample.ID, 10, 64)
	require.NoError(t, parseErr)
	assert.Greater(t, sampleNum, uint64(0))

	// Restart with a fresh service backed by the same DB repo (no JSON file needed).
	state2 := runtime.CreateState("local-mock")
	svc2 := CreateService(state2, spk, filepath.Join(tmp, "nonexistent.json"), samplesDir).SetRepository(repo)
	require.NoError(t, svc2.Bootstrap())

	reloaded, ok := svc2.Get(created.ID)
	require.True(t, ok)
	assert.Equal(t, "Danutė", reloaded.Name)
	assert.True(t, reloaded.Enrolled)
	assert.Equal(t, 1, reloaded.SampleCount)

	// Delete sample and member persist through DB repo.
	afterDelSample, err := svc2.DeleteSample(created.ID, sample.ID)
	require.NoError(t, err)
	assert.False(t, afterDelSample.Enrolled)
	assert.Equal(t, 0, afterDelSample.SampleCount)

	require.NoError(t, svc2.Delete(created.ID))
	_, ok = svc2.Get(created.ID)
	assert.False(t, ok)
	remaining, err := repo.FindAll()
	require.NoError(t, err)
	assert.Len(t, remaining, 2)
}
