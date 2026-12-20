package commands

import (
	"testing"
	"time"

	dbcmd "github.com/jurgisjaska/jorogumo/internal/database/command"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubCmdRepo struct {
	items  map[uint64]dbcmd.Command
	nextID uint64
}

func newStubCmdRepo() *stubCmdRepo {
	return &stubCmdRepo{items: make(map[uint64]dbcmd.Command)}
}

func (r *stubCmdRepo) Find(id uint64) (*dbcmd.Command, error) {
	c, ok := r.items[id]
	if !ok {
		return nil, ErrCommandNotFound
	}
	return &c, nil
}

func (r *stubCmdRepo) FindByName(name string) (*dbcmd.Command, error) {
	for _, c := range r.items {
		if c.Name == name {
			cp := c
			return &cp, nil
		}
	}
	return nil, ErrCommandNotFound
}

func (r *stubCmdRepo) FindAll() (dbcmd.Commands, error) {
	out := make(dbcmd.Commands, 0, len(r.items))
	for _, c := range r.items {
		out = append(out, c)
	}
	return out, nil
}

func (r *stubCmdRepo) Create(entity *dbcmd.Command) error {
	if entity.ID == 0 {
		r.nextID++
		entity.ID = r.nextID
	} else if entity.ID > r.nextID {
		r.nextID = entity.ID
	}
	r.items[entity.ID] = *entity
	return nil
}

func (r *stubCmdRepo) Update(entity *dbcmd.Command) error {
	r.items[entity.ID] = *entity
	return nil
}

func (r *stubCmdRepo) RecordMatch(id uint64, matchedAt time.Time) error {
	if c, ok := r.items[id]; ok {
		c.MatchCount++
		c.LastMatchedAt = &matchedAt
		r.items[id] = c
	}
	return nil
}

func (r *stubCmdRepo) Delete(id uint64) error {
	delete(r.items, id)
	return nil
}

func TestDefaultCommandRegistryMatchingAndPersistence(t *testing.T) {
	repo := newStubCmdRepo()
	reg := CreateDefaultRegistry().SetRepository(repo)
	require.NoError(t, reg.Bootstrap())

	// Seeded 3 built-in commands.
	assert.Len(t, reg.List(), 3)

	// Built-in stop matches both plain and character-addressed forms.
	res, ok := reg.Match("Hey Rocky, stop!", []string{"Rocky", "rocky"})
	require.True(t, ok)
	assert.Equal(t, ActionStopConversation, res.Command.ActionType)
	assert.Equal(t, uint64(1), res.Command.MatchCount)

	// Longest prefix match extracts clean character target.
	swRes := reg.TestMatch("Please change character to TARS", []string{"Rocky"})
	require.True(t, swRes.Matched)
	assert.Equal(t, ActionSwitchCharacter, swRes.Command.ActionType)
	assert.Equal(t, "change character to", swRes.MatchedPhrase)
	assert.Equal(t, "tars", swRes.Argument)

	// Character-addressed switch commands and chained voice fillers also match cleanly.
	addressedRes := reg.TestMatch("Hey Rocky, can you please switch to Taurus?", []string{"Rocky", "rocky"})
	require.True(t, addressedRes.Matched)
	assert.Equal(t, ActionSwitchCharacter, addressedRes.Command.ActionType)
	assert.Equal(t, "taurus", addressedRes.Argument)

	backRes := reg.TestMatch("Okay Rocky, switch back to TARS", []string{"Rocky"})
	require.True(t, backRes.Matched)
	assert.Equal(t, ActionSwitchCharacter, backRes.Command.ActionType)
	assert.Equal(t, "tars", backRes.Argument)

	// Adding custom trigger phrase to built-in stop_conversation persists across restart.
	stopCfg, ok := reg.Get("stop_conversation")
	require.True(t, ok)
	stopCfg.Phrases = append(stopCfg.Phrases, CommandPhrase{Phrase: "be quiet", MatchMode: MatchExact})
	_, err := reg.Update(stopCfg.ID, stopCfg)
	require.NoError(t, err)

	quietRes := reg.TestMatch("be quiet", nil)
	require.True(t, quietRes.Matched)
	assert.Equal(t, "stop_conversation", quietRes.Command.Name)

	// Disabling play_demo prevents matching.
	_, err = reg.SetEnabled("play_demo", false)
	require.NoError(t, err)
	assert.False(t, reg.TestMatch("play demo", nil).Matched)

	// Built-in commands cannot be deleted.
	_, err = reg.Delete("play_demo")
	assert.ErrorIs(t, err, ErrCannotDeleteBuiltin)

	// Create custom run_tool command and verify match + restart persistence + delete.
	created, err := reg.Create(CommandConfig{
		Name:           "check_disk",
		DisplayName:    "Check Disk Space",
		Description:    "Runs disk_usage instantly.",
		ActionType:     ActionRunTool,
		IsEnabled:      true,
		TargetToolName: "disk_usage",
		Phrases: []CommandPhrase{
			{Phrase: "check disk", MatchMode: MatchExact},
			{Phrase: "disk space", MatchMode: MatchContains},
		},
	})
	require.NoError(t, err)

	diskMatch, ok := reg.Match("How much disk space left?", nil)
	require.True(t, ok)
	assert.Equal(t, created.Name, diskMatch.Command.Name)
	assert.Equal(t, "disk_usage", diskMatch.Command.TargetToolName)

	// Simulated restart reloads custom phrase, disabled play_demo, and custom check_disk command.
	restarted := CreateDefaultRegistry().SetRepository(repo)
	require.NoError(t, restarted.Bootstrap())
	assert.True(t, restarted.TestMatch("be quiet", nil).Matched)
	assert.False(t, restarted.TestMatch("play demo", nil).Matched)
	assert.True(t, restarted.TestMatch("check disk", nil).Matched)

	deletedName, err := restarted.Delete(created.ID)
	require.NoError(t, err)
	assert.Equal(t, "check_disk", deletedName)
	assert.False(t, restarted.TestMatch("check disk", nil).Matched)
}
