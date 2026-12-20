package characters

import (
	"context"
	"testing"

	"github.com/jurgisjaska/jorogumo/internal/database/character"
	"github.com/jurgisjaska/jorogumo/internal/database/prompt"
	"github.com/jurgisjaska/jorogumo/internal/hardware"
	"github.com/jurgisjaska/jorogumo/internal/runtime"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubCharRepo struct {
	items  map[uint64]character.Character
	order  []uint64
	nextID uint64
}

func newStubCharRepo() *stubCharRepo {
	return &stubCharRepo{items: make(map[uint64]character.Character)}
}

func (r *stubCharRepo) Find(id uint64) (*character.Character, error) {
	c, ok := r.items[id]
	if !ok {
		return nil, runtime.ErrCharacterNotFound
	}
	return &c, nil
}

func (r *stubCharRepo) FindBySlug(slug string) (*character.Character, error) {
	for _, c := range r.items {
		if c.Slug == slug {
			cp := c
			return &cp, nil
		}
	}
	return nil, runtime.ErrCharacterNotFound
}

func (r *stubCharRepo) FindActive() (*character.Character, error) {
	for _, c := range r.items {
		if c.IsActive {
			cp := c
			return &cp, nil
		}
	}
	return nil, runtime.ErrCharacterNotFound
}

func (r *stubCharRepo) FindAll() (character.Characters, error) {
	out := make(character.Characters, 0, len(r.order))
	for _, id := range r.order {
		if c, ok := r.items[id]; ok {
			out = append(out, c)
		}
	}
	return out, nil
}

func (r *stubCharRepo) Create(entity *character.Character) error {
	if entity.ID == 0 {
		r.nextID++
		entity.ID = r.nextID
	} else if entity.ID > r.nextID {
		r.nextID = entity.ID
	}
	if _, exists := r.items[entity.ID]; !exists {
		r.order = append(r.order, entity.ID)
	}
	r.items[entity.ID] = *entity
	return nil
}

func (r *stubCharRepo) Update(entity *character.Character) error {
	r.items[entity.ID] = *entity
	return nil
}

func (r *stubCharRepo) SetActive(id uint64) error {
	for k, c := range r.items {
		c.IsActive = k == id
		r.items[k] = c
	}
	return nil
}

func (r *stubCharRepo) Delete(id uint64) error {
	delete(r.items, id)
	return nil
}

type stubPromptRepo struct {
	items  map[uint64]map[string]prompt.Prompt
	nextID uint64
}

func newStubPromptRepo() *stubPromptRepo {
	return &stubPromptRepo{items: make(map[uint64]map[string]prompt.Prompt)}
}

func (r *stubPromptRepo) Find(id uint64) (*prompt.Prompt, error) { return nil, nil }

func (r *stubPromptRepo) FindManyByCharacterID(characterID uint64) (prompt.Prompts, error) {
	m := r.items[characterID]
	out := make(prompt.Prompts, 0, len(m))
	for _, p := range m {
		out = append(out, p)
	}
	return out, nil
}

func (r *stubPromptRepo) Create(entity *prompt.Prompt) error { return nil }
func (r *stubPromptRepo) Update(entity *prompt.Prompt) error { return nil }

func (r *stubPromptRepo) UpsertByKey(characterID uint64, key, name, content string) error {
	if r.items[characterID] == nil {
		r.items[characterID] = make(map[string]prompt.Prompt)
	}
	r.nextID++
	r.items[characterID][key] = prompt.Prompt{
		ID:          r.nextID,
		CharacterID: characterID,
		Name:        name,
		Key:         key,
		Content:     content,
		IsActive:    true,
	}
	return nil
}

func TestServiceBootstrapPersistenceAndActivation(t *testing.T) {
	charRepo := newStubCharRepo()
	promptRepo := newStubPromptRepo()
	hw := hardware.CreateMockController("test", hardware.Capabilities{Display: true, AudioOut: true})
	state := runtime.CreateState("local-mock")

	svc := CreateService(state, charRepo, promptRepo, hw)
	require.NoError(t, svc.Bootstrap())

	// Empty DB was seeded with Rocky, TARS, and J.A.R.V.I.S.
	rows, err := charRepo.FindAll()
	require.NoError(t, err)
	require.Len(t, rows, 3)

	// Activate J.A.R.V.I.S. with greeting enabled.
	active, err := svc.Activate(context.Background(), "jarvis", ActivateOptions{
		Greet:          true,
		TargetDeviceID: "android-kiosk-1",
	})
	require.NoError(t, err)
	assert.Equal(t, "J.A.R.V.I.S.", active.Name)
	assert.Equal(t, hardware.ExpressionProud, hw.State().Expression)
	assert.Contains(t, hw.State().LastUtterance, "Good day, sir")

	snap := state.Snapshot()
	require.Len(t, snap.Speech.Utterances, 1)
	assert.Equal(t, "character-switch", snap.Speech.Utterances[0].Source)
	assert.Equal(t, "android-kiosk-1", snap.Speech.Utterances[0].TargetDeviceID)
	require.NotNil(t, snap.Speech.Utterances[0].Voice)
	assert.Equal(t, "en-GB", snap.Speech.Utterances[0].Voice.Lang)

	// Reload into a fresh runtime.State from the same persisted repositories.
	freshState := runtime.CreateState("local-mock")
	freshSvc := CreateService(freshState, charRepo, promptRepo, hw)
	require.NoError(t, freshSvc.Bootstrap())

	assert.Equal(t, "J.A.R.V.I.S.", freshState.Character().Name)
	assert.Equal(t, "en-GB", freshState.Character().Voice.Lang)
	assert.Equal(t, "jarvis", freshState.Character().Voice.FX.Preset)
	require.NotNil(t, freshState.Character().Emotion)
	assert.Equal(t, "skeptical", freshState.Character().Emotion.Remap["angry"])
	assert.Contains(t, freshState.Character().Prompts["greeting"], "Good day, sir")

	// Voice cloning ref_audio and ref_text persist across simulated Brain restarts.
	rocky, ok := freshSvc.Get("rocky")
	require.True(t, ok)
	rocky.Voice.Engine = runtime.VoiceEngineTTS
	rocky.Voice.RefAudio = "rockyvoice-james.wav"
	rocky.Voice.RefText = "Amaze, amaze, amaze!"
	_, err = freshSvc.Update(rocky.ID, rocky)
	require.NoError(t, err)

	restartedState := runtime.CreateState("local-mock")
	restartedSvc := CreateService(restartedState, charRepo, promptRepo, hw)
	require.NoError(t, restartedSvc.Bootstrap())
	reloadedRocky, ok := restartedSvc.Get("rocky")
	require.True(t, ok)
	require.NotNil(t, reloadedRocky.Voice)
	assert.Equal(t, "rockyvoice-james.wav", reloadedRocky.Voice.RefAudio)
	assert.Equal(t, "Amaze, amaze, amaze!", reloadedRocky.Voice.RefText)

	// Create, duplicate, update, and delete persist cleanly.
	created, err := freshSvc.Create(context.Background(), runtime.CharacterConfig{
		Name:         "Baymax",
		Persona:      "Gentle healthcare companion.",
		SystemPrompt: "Answer with calm, caring clarity.",
		Voice:        &runtime.VoiceConfig{Enabled: true, Rate: 0.9, Pitch: 0.95, Lang: "en-US"},
		Prompts:      map[string]string{"greeting": "Hello. I am Baymax."},
	})
	require.NoError(t, err)
	assert.Len(t, freshSvc.List(), 4)

	dup, err := freshSvc.Duplicate(created.ID)
	require.NoError(t, err)
	assert.Equal(t, "Baymax Copy", dup.Name)
	assert.Len(t, freshSvc.List(), 5)

	updated, err := freshSvc.Update(dup.ID, runtime.CharacterConfig{Name: "CASE"})
	require.NoError(t, err)
	assert.Equal(t, "CASE", updated.Name)

	_, err = freshSvc.Delete(context.Background(), dup.ID)
	require.NoError(t, err)
	assert.Len(t, freshSvc.List(), 4)
}
