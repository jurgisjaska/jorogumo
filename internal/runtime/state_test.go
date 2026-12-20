package runtime

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStateHotReloadAndTelemetry(t *testing.T) {
	state := CreateState("local-mock")

	updated := state.UpdateCharacter(CharacterConfig{
		Name:         "Rocky",
		SystemPrompt: "Respond like Rocky from Project Hail Mary.",
		Temperature:  0.4,
		Prompts:      map[string]string{"greeting": "Fist my bump!"},
	})

	assert.Equal(t, "Rocky", updated.Name)
	assert.Equal(t, 0.4, updated.Temperature)
	assert.Equal(t, "Fist my bump!", updated.Prompts["greeting"])

	state.UpsertDevice(DeviceHeartbeat{
		ID:           "android-kiosk-01",
		Name:         "Android Face Kiosk",
		Type:         "android",
		Capabilities: []string{"display", "audio_in", "audio_out"},
	})

	state.RecordInteraction(InteractionLog{
		DeviceID:   "android-kiosk-01",
		UserInput:  "Status report?",
		Response:   "All systems nominal.",
		Expression: "happy",
		LatencyMs:  12,
	})

	snap := state.Snapshot()
	assert.Equal(t, "Rocky", snap.Character.Name)
	require.NotNil(t, snap.Character.Voice)
	assert.True(t, snap.Character.Voice.Enabled)
	assert.Equal(t, 1.12, snap.Character.Voice.Rate)
	assert.Equal(t, 1.22, snap.Character.Voice.Pitch)
	assert.Equal(t, "en-US", snap.Character.Voice.Lang)
	require.Len(t, snap.Characters, 3)
	require.Len(t, snap.Devices, 1)
	assert.Equal(t, "online", snap.Devices[0].Status)
	require.Len(t, snap.Interactions, 1)
	assert.Equal(t, "Status report?", snap.Interactions[0].UserInput)
}

func TestStateCharacterLibraryCRUDAndVoices(t *testing.T) {
	state := CreateState("local-mock")

	// Seeded with Rocky (active), TARS, and J.A.R.V.I.S.
	chars := state.Characters()
	require.Len(t, chars, 3)
	assert.Equal(t, "Rocky", chars[0].Name)
	assert.True(t, chars[0].IsActive)
	assert.Equal(t, "TARS", chars[1].Name)
	assert.False(t, chars[1].IsActive)
	assert.Equal(t, "J.A.R.V.I.S.", chars[2].Name)
	assert.Equal(t, "en-GB", chars[2].Voice.Lang)

	// Activate TARS by slug.
	active, err := state.ActivateCharacter("tars")
	require.NoError(t, err)
	assert.Equal(t, "TARS", active.Name)
	assert.Equal(t, 0.76, active.Voice.Pitch)
	assert.Equal(t, "TARS", state.Character().Name)

	// Create custom character.
	created, err := state.CreateCharacter(CharacterConfig{
		Name:         "Baymax",
		Persona:      "Gentle healthcare companion who speaks calmly and kindly.",
		SystemPrompt: "Offer calm, reassuring help in simple sentences.",
		Temperature:  0.55,
		Voice: &VoiceConfig{
			Enabled: true,
			Rate:    0.92,
			Pitch:   0.98,
			Lang:    "en-US",
			Voice:   "Alex",
		},
		Prompts: map[string]string{
			"greeting": "Hello. I am Baymax, your personal companion.",
		},
	})
	require.NoError(t, err)
	assert.Equal(t, "baymax", created.Slug)
	assert.Equal(t, "Alex", created.Voice.Voice)
	require.Len(t, state.Characters(), 4)

	// Duplicate character generates unique slug and inactive copy.
	dup, err := state.DuplicateCharacter(created.ID)
	require.NoError(t, err)
	assert.Equal(t, "Baymax Copy", dup.Name)
	assert.Equal(t, "baymax-copy", dup.Slug)
	assert.False(t, dup.IsActive)
	require.Len(t, state.Characters(), 5)

	// Update library character by ID.
	updated, err := state.UpdateLibraryCharacter(dup.ID, CharacterConfig{
		Name: "CASE",
		Voice: &VoiceConfig{
			Enabled: true,
			Rate:    1.0,
			Pitch:   0.95,
			Lang:    "en-US",
		},
	})
	require.NoError(t, err)
	assert.Equal(t, "CASE", updated.Name)
	assert.Equal(t, 0.95, updated.Voice.Pitch)

	// Delete active character promotes first remaining entry.
	nextActive, err := state.DeleteCharacter("tars")
	require.NoError(t, err)
	assert.Equal(t, "Rocky", nextActive.Name)
	assert.Len(t, state.Characters(), 4)

	// Delete remaining down to 1, then verify deleting the last one is rejected.
	for _, c := range state.Characters()[1:] {
		_, delErr := state.DeleteCharacter(c.ID)
		require.NoError(t, delErr)
	}
	require.Len(t, state.Characters(), 1)
	_, err = state.DeleteCharacter(state.Characters()[0].ID)
	assert.ErrorIs(t, err, ErrCannotDeleteLastCharacter)

	// Device voices are stored and preserved across heartbeats omitting voices.
	state.UpsertDevice(DeviceHeartbeat{
		ID:   "android-kiosk-1",
		Name: "Android Face Kiosk",
		Type: "android",
		Voices: []DeviceVoice{
			{Name: "en-gb-x-rjs-local", Lang: "en-GB", Local: true},
			{Name: "en-us-x-sfg-local", Lang: "en-US", Local: true, Default: true},
		},
	})
	state.UpsertDevice(DeviceHeartbeat{
		ID:   "android-kiosk-1",
		Name: "Android Face Kiosk",
		Type: "android",
	})
	snap := state.Snapshot()
	require.Len(t, snap.Devices, 1)
	require.Len(t, snap.Devices[0].Voices, 2)
	assert.Equal(t, "en-gb-x-rjs-local", snap.Devices[0].Voices[0].Name)
}

func TestStateSpeechQueueVoiceAndSubscriptions(t *testing.T) {
	state := CreateState("local-mock")

	notifyCh, unsubscribe := state.Subscribe()
	defer unsubscribe()

	updated := state.UpdateCharacter(CharacterConfig{
		Voice: &VoiceConfig{
			Enabled: false,
			Rate:    3.5,
			Pitch:   0.2,
			Lang:    "en-GB",
			Voice:   "Daniel",
		},
	})
	require.NotNil(t, updated.Voice)
	assert.False(t, updated.Voice.Enabled)
	assert.Equal(t, 2.0, updated.Voice.Rate)
	assert.Equal(t, 0.5, updated.Voice.Pitch)
	assert.Equal(t, "en-GB", updated.Voice.Lang)
	assert.Equal(t, "Daniel", updated.Voice.Voice)

	select {
	case <-notifyCh:
	default:
		t.Fatal("expected subscriber notification on UpdateCharacter")
	}

	// Partial character update without Voice preserves existing voice config.
	afterNameOnly := state.UpdateCharacter(CharacterConfig{Name: "F.R.I.D.A.Y."})
	require.NotNil(t, afterNameOnly.Voice)
	assert.False(t, afterNameOnly.Voice.Enabled)
	assert.Equal(t, "en-GB", afterNameOnly.Voice.Lang)

	// Drain update notification.
	select {
	case <-notifyCh:
	default:
	}

	// Blank speech text is ignored.
	blank := state.EnqueueSpeech(SpeechUtterance{Text: "   "})
	assert.Equal(t, uint64(0), blank.ID)

	u1 := state.EnqueueSpeech(SpeechUtterance{
		Text:           "All systems nominal.",
		Expression:     "happy",
		Source:         "admin",
		TargetDeviceID: "android-kiosk-01",
		Interrupt:      true,
	})
	assert.Equal(t, uint64(1), u1.ID)
	assert.Equal(t, "All systems nominal.", u1.Text)
	assert.Equal(t, "happy", u1.Expression)
	assert.Equal(t, "android-kiosk-01", u1.TargetDeviceID)

	u2 := state.EnqueueSpeech(SpeechUtterance{
		Text:           "All devices ready.",
		TargetDeviceID: "ALL",
	})
	assert.Equal(t, uint64(2), u2.ID)
	assert.Equal(t, "", u2.TargetDeviceID)

	select {
	case <-notifyCh:
	default:
		t.Fatal("expected subscriber notification on EnqueueSpeech")
	}

	state.SetExpression("speaking")
	stopSeq := state.StopSpeech()
	assert.Equal(t, uint64(1), stopSeq)

	snap := state.Snapshot()
	assert.Equal(t, uint64(2), snap.Speech.LatestID)
	assert.Equal(t, uint64(1), snap.Speech.StopSeq)
	assert.Equal(t, "idle", snap.Character.Expression)
	require.Len(t, snap.Speech.Utterances, 2)
	assert.Equal(t, "All systems nominal.", snap.Speech.Utterances[0].Text)
	assert.Equal(t, "android-kiosk-01", snap.Speech.Utterances[0].TargetDeviceID)
	assert.Equal(t, "", snap.Speech.Utterances[1].TargetDeviceID)

	androidSnap := state.SnapshotForDevice("android-kiosk-01")
	require.Len(t, androidSnap.Speech.Utterances, 2)

	browserSnap := state.SnapshotForDevice("browser-02")
	require.Len(t, browserSnap.Speech.Utterances, 1)
	assert.Equal(t, "All devices ready.", browserSnap.Speech.Utterances[0].Text)

	// Hydrating speech history advances InitialID watermark and clears stale audio URLs.
	restarted := CreateState("local-mock")
	type persistedSpeech struct {
		characterID string
		utterance   SpeechUtterance
	}
	var persisted []persistedSpeech
	restarted.SetSpeechPersistence(func(characterID string, utterance SpeechUtterance) {
		persisted = append(persisted, persistedSpeech{characterID: characterID, utterance: utterance})
	})
	restarted.LoadSpeechHistory([]SpeechUtterance{
		{
			ID:         4,
			Text:       "Old utterance",
			AudioURL:   "/admin/tts/audio/stale-1",
			Expression: "happy",
			Segments:   []SpeechSegment{{Text: "Old utterance", Expression: "happy", AudioURL: "/admin/tts/audio/stale-seg"}},
		},
	})

	hydratedSnap := restarted.Snapshot()
	assert.Equal(t, uint64(4), hydratedSnap.Speech.InitialID)
	assert.Equal(t, uint64(4), hydratedSnap.Speech.LatestID)
	require.Len(t, hydratedSnap.Speech.Utterances, 1)
	assert.Empty(t, hydratedSnap.Speech.Utterances[0].AudioURL)
	assert.Empty(t, hydratedSnap.Speech.Utterances[0].Segments[0].AudioURL)
	assert.Empty(t, persisted)

	// New speech increments LatestID beyond InitialID and invokes persistence callback for that utterance.
	next := restarted.EnqueueSpeech(SpeechUtterance{Text: "Fresh utterance", AudioURL: "/admin/tts/audio/live-1"})
	assert.Equal(t, uint64(5), next.ID)
	assert.Equal(t, uint64(4), restarted.Snapshot().Speech.InitialID)
	assert.Equal(t, uint64(5), restarted.Snapshot().Speech.LatestID)
	require.Len(t, persisted, 1)
	assert.Equal(t, StarterRockyID, persisted[0].characterID)
	assert.Equal(t, uint64(5), persisted[0].utterance.ID)
	assert.Equal(t, "Fresh utterance", persisted[0].utterance.Text)
	assert.Empty(t, persisted[0].utterance.AudioURL)
}

func TestStateInteractionCharacterAttribution(t *testing.T) {
	state := CreateState("local-mock")

	// Activate J.A.R.V.I.S. and record an interaction without explicit character fields;
	// RecordInteraction should capture J.A.R.V.I.S., not the later-activated character.
	_, err := state.ActivateCharacter("jarvis")
	require.NoError(t, err)
	state.RecordInteraction(InteractionLog{
		UserInput: "Run diagnostics",
		Response:  "All systems nominal, sir.",
	})

	// Switch back to Rocky; previous interaction must retain J.A.R.V.I.S.
	_, err = state.ActivateCharacter("rocky")
	require.NoError(t, err)
	state.RecordInteraction(InteractionLog{
		UserInput: "Status?",
		Response:  "Good good good!",
	})

	snap := state.Snapshot()
	require.Len(t, snap.Interactions, 2)
	assert.Equal(t, StarterJarvisID, snap.Interactions[0].CharacterID)
	assert.Equal(t, "J.A.R.V.I.S.", snap.Interactions[0].CharacterName)
	assert.Equal(t, StarterRockyID, snap.Interactions[1].CharacterID)
	assert.Equal(t, "Rocky", snap.Interactions[1].CharacterName)

	// Hydrating persisted interactions with only CharacterID resolves CharacterName from the library.
	restarted := CreateState("local-mock")
	restarted.LoadInteractions([]InteractionLog{
		{CharacterID: StarterJarvisID, UserInput: "Hello", Response: "At your service, sir."},
		{CharacterID: StarterTARSID, UserInput: "Humor?", Response: "75 percent."},
	})
	hydrated := restarted.Snapshot()
	require.Len(t, hydrated.Interactions, 2)
	assert.Equal(t, "J.A.R.V.I.S.", hydrated.Interactions[0].CharacterName)
	assert.Equal(t, "TARS", hydrated.Interactions[1].CharacterName)
}
