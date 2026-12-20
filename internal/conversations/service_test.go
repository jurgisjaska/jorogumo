package conversations

import (
	"slices"
	"testing"
	"time"

	"github.com/jurgisjaska/jorogumo/internal/ai"
	"github.com/jurgisjaska/jorogumo/internal/database/conversation"
	"github.com/jurgisjaska/jorogumo/internal/database/message"
	"github.com/jurgisjaska/jorogumo/internal/database/speech"
	"github.com/jurgisjaska/jorogumo/internal/runtime"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubConvRepo struct {
	items  map[uint64]conversation.Conversation
	order  []uint64
	nextID uint64
}

func newStubConvRepo() *stubConvRepo {
	return &stubConvRepo{items: make(map[uint64]conversation.Conversation)}
}

func (r *stubConvRepo) Find(id uint64) (*conversation.Conversation, error) {
	c, ok := r.items[id]
	if !ok || c.DeletedAt != nil {
		return nil, ErrConversationNotFound
	}
	return &c, nil
}

func (r *stubConvRepo) FindLatestByCharacterID(characterID uint64) (*conversation.Conversation, error) {
	items, err := r.FindManyByCharacterID(characterID, 1)
	if err != nil || len(items) == 0 {
		return nil, err
	}
	return &items[0], nil
}

func (r *stubConvRepo) FindMany(limit int) (conversation.Conversations, error) {
	out := make(conversation.Conversations, 0, len(r.order))
	for i := len(r.order) - 1; i >= 0; i-- {
		c := r.items[r.order[i]]
		if c.DeletedAt != nil {
			continue
		}
		out = append(out, c)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, nil
}

func (r *stubConvRepo) FindManyByCharacterID(characterID uint64, limit int) (conversation.Conversations, error) {
	all, err := r.FindMany(0)
	if err != nil {
		return nil, err
	}
	out := make(conversation.Conversations, 0, len(all))
	for _, c := range all {
		if c.CharacterID == characterID {
			out = append(out, c)
			if limit > 0 && len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

func (r *stubConvRepo) Create(entity *conversation.Conversation) error {
	if entity.ID == 0 {
		r.nextID++
		entity.ID = r.nextID
	} else if entity.ID > r.nextID {
		r.nextID = entity.ID
	}
	r.items[entity.ID] = *entity
	r.order = append(r.order, entity.ID)
	return nil
}

func (r *stubConvRepo) Update(entity *conversation.Conversation) error {
	r.items[entity.ID] = *entity
	return nil
}

func (r *stubConvRepo) Touch(id uint64) error {
	c, ok := r.items[id]
	if !ok {
		return nil
	}
	now := time.Now().UTC()
	c.UpdatedAt = &now
	r.items[id] = c
	return nil
}

func (r *stubConvRepo) End(id uint64, endedAt time.Time, deviceLabel, userInput string) error {
	c, ok := r.items[id]
	if !ok {
		return nil
	}
	c.EndedAt = &endedAt
	if userInput != "" {
		c.EndedByInput = &userInput
	}
	if deviceLabel != "" {
		c.EndedDeviceLabel = &deviceLabel
	}
	c.UpdatedAt = &endedAt
	r.items[id] = c
	return nil
}

func (r *stubConvRepo) Delete(id uint64) error {
	c, ok := r.items[id]
	if !ok {
		return ErrConversationNotFound
	}
	now := time.Now().UTC()
	c.DeletedAt = &now
	r.items[id] = c
	return nil
}

type stubMsgRepo struct {
	items  map[uint64]message.Messages
	nextID uint64
}

func newStubMsgRepo() *stubMsgRepo {
	return &stubMsgRepo{items: make(map[uint64]message.Messages)}
}

func (r *stubMsgRepo) Find(id uint64) (*message.Message, error) {
	for _, list := range r.items {
		for _, m := range list {
			if m.ID == id {
				cp := m
				return &cp, nil
			}
		}
	}
	return nil, ErrConversationNotFound
}

func (r *stubMsgRepo) FindManyByConversationID(conversationID uint64, limit int) (message.Messages, error) {
	list := append(message.Messages(nil), r.items[conversationID]...)
	if limit > 0 && len(list) > limit {
		list = list[:limit]
	}
	return list, nil
}

func (r *stubMsgRepo) FindRecentByConversationID(conversationID uint64, limit int) (message.Messages, error) {
	list := append(message.Messages(nil), r.items[conversationID]...)
	if limit > 0 && len(list) > limit {
		list = list[len(list)-limit:]
	}
	return list, nil
}

func (r *stubMsgRepo) Create(entity *message.Message) error {
	if entity.ID == 0 {
		r.nextID++
		entity.ID = r.nextID
	} else if entity.ID > r.nextID {
		r.nextID = entity.ID
	}
	r.items[entity.ConversationID] = append(r.items[entity.ConversationID], *entity)
	return nil
}

func (r *stubMsgRepo) Update(entity *message.Message) error {
	list := r.items[entity.ConversationID]
	for i := range list {
		if list[i].ID == entity.ID {
			list[i] = *entity
			break
		}
	}
	r.items[entity.ConversationID] = list
	return nil
}

type stubSpeechRepo struct {
	items  speech.Utterances
	seq    uint64
	nextID uint64
}

func (r *stubSpeechRepo) Find(id uint64) (*speech.Utterance, error) {
	for i := range r.items {
		if r.items[i].ID == id {
			cp := r.items[i]
			return &cp, nil
		}
	}
	return nil, ErrConversationNotFound
}

func (r *stubSpeechRepo) FindRecent(limit int) (speech.Utterances, error) {
	list := append(speech.Utterances(nil), r.items...)
	if limit > 0 && len(list) > limit {
		list = list[len(list)-limit:]
	}
	return list, nil
}

func (r *stubSpeechRepo) Create(entity *speech.Utterance) error {
	if entity.ID == 0 {
		r.nextID++
		entity.ID = r.nextID
	} else if entity.ID > r.nextID {
		r.nextID = entity.ID
	}
	if entity.SequenceNo <= r.seq {
		r.seq++
		entity.SequenceNo = r.seq
	} else {
		r.seq = entity.SequenceNo
	}
	r.items = append(r.items, *entity)
	return nil
}

func TestConversationServicePersistenceLifecycle(t *testing.T) {
	convRepo := newStubConvRepo()
	msgRepo := newStubMsgRepo()
	svc := CreateService(convRepo, msgRepo)

	rockyID := runtime.StarterRockyID
	t0 := time.Now().UTC().Add(-2 * time.Minute)

	// 1. Record first turn creates a new conversation with derived title and typed message columns.
	convID, err := svc.RecordTurn(rockyID, "", TurnRecord{
		DeviceID:    "android-kiosk-1",
		UserInput:   "My name is Jurgis and I live in Lithuania.",
		Response:    "Amaze! Nice to meet you, Jurgis!",
		Expression:  "happy",
		Provider:    "gemini",
		Model:       "gemini-3.5-flash-lite",
		ToolsUsed:   []string{"system_info"},
		LatencyMs:   620,
		PromptChars: 800,
		Timestamp:   t0,
	})
	require.NoError(t, err)
	require.NotEmpty(t, convID)

	// 2. Record second turn appends to the same conversation.
	convID2, err := svc.RecordTurn(rockyID, convID, TurnRecord{
		DeviceID:   "android-kiosk-1",
		UserInput:  "What is my name?",
		Response:   "Your name is Jurgis, friend!",
		Expression: "proud",
		Provider:   "gemini",
		Model:      "gemini-3.5-flash-lite",
		LatencyMs:  510,
		Timestamp:  t0.Add(10 * time.Second),
	})
	require.NoError(t, err)
	assert.Equal(t, convID, convID2)

	// 3. Simulated Brain restart: ActiveConversation restores the conversation & LLM history.
	restoredID, history, err := svc.ActiveConversation(rockyID, 10)
	require.NoError(t, err)
	assert.Equal(t, convID, restoredID)
	require.Len(t, history, 4)
	assert.Equal(t, ai.RoleUser, history[0].Role)
	assert.Equal(t, "My name is Jurgis and I live in Lithuania.", history[0].Content)
	assert.Equal(t, ai.RoleAssistant, history[3].Role)
	assert.Equal(t, "Your name is Jurgis, friend!", history[3].Content)

	// 4. LoadRecentInteractions reconstructs Admin Dashboard Assistant Log entries from typed columns.
	interactions, err := svc.LoadRecentInteractions(50)
	require.NoError(t, err)
	require.Len(t, interactions, 2)
	assert.Equal(t, rockyID, interactions[0].CharacterID)
	assert.Equal(t, "My name is Jurgis and I live in Lithuania.", interactions[0].UserInput)
	assert.Equal(t, "Amaze! Nice to meet you, Jurgis!", interactions[0].Response)
	assert.Equal(t, "android-kiosk-1", interactions[0].DeviceID)
	assert.Equal(t, "gemini-3.5-flash-lite", interactions[0].Model)
	assert.Equal(t, []string{"system_info"}, interactions[0].ToolsUsed)
	assert.Equal(t, rockyID, interactions[1].CharacterID)
	assert.Equal(t, "What is my name?", interactions[1].UserInput)

	// 5. Ending conversation sets conversations.ended_at (no synthetic system message row).
	require.NoError(t, svc.EndConversation(rockyID, convID, "android-kiosk-1", "stop"))

	afterEndID, afterEndHistory, err := svc.ActiveConversation(rockyID, 10)
	require.NoError(t, err)
	assert.Empty(t, afterEndID)
	assert.Empty(t, afterEndHistory)

	// 6. List and Get expose the persisted ended conversation with its real messages.
	list, err := svc.List(rockyID, 20)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, convID, list[0].ID)
	assert.True(t, list[0].Ended)
	assert.NotNil(t, list[0].EndedAt)
	assert.Equal(t, 4, list[0].MessageCount)

	detail, err := svc.Get(convID)
	require.NoError(t, err)
	require.Len(t, detail.Messages, 4) // 2 user + 2 assistant, zero fake system marker rows
	assert.Equal(t, []string{"system_info"}, detail.Messages[1].ToolsUsed)

	// 7. New turn after "stop" creates a brand-new conversation row.
	nextConvID, err := svc.RecordTurn(rockyID, "", TurnRecord{
		DeviceID:  "android-kiosk-1",
		UserInput: "Fresh start!",
		Response:  "Ready!",
	})
	require.NoError(t, err)
	assert.NotEqual(t, convID, nextConvID)

	listAfter, err := svc.List(rockyID, 20)
	require.NoError(t, err)
	require.Len(t, listAfter, 2)
	assert.True(t, slices.ContainsFunc(listAfter, func(s Summary) bool { return s.ID == nextConvID && !s.Ended }))

	// 8. Soft-delete removes it from List.
	require.NoError(t, svc.Delete(convID))
	listPostDel, err := svc.List(rockyID, 20)
	require.NoError(t, err)
	require.Len(t, listPostDel, 1)
	assert.Equal(t, nextConvID, listPostDel[0].ID)

	// 9. Speech history persists cleanly in dedicated speech_utterances + speech_segments tables.
	speechRepo := &stubSpeechRepo{}
	svc.SetSpeechRepository(speechRepo)

	// Before any rows exist in speech_utterances, LoadSpeechHistory falls back to recent interactions.
	fallbackSpeech, err := svc.LoadSpeechHistory(25)
	require.NoError(t, err)
	require.Len(t, fallbackSpeech, 1)
	assert.Equal(t, "Ready!", fallbackSpeech[0].Text)

	// RecordSpeech persists individual utterances + segments across all sources.
	require.NoError(t, svc.RecordSpeech(rockyID, runtime.SpeechUtterance{
		ID:         1,
		Text:       "Hello from Admin!",
		Expression: "happy",
		Source:     "admin",
	}))
	require.NoError(t, svc.RecordSpeech(rockyID, runtime.SpeechUtterance{
		ID:         2,
		Text:       "Amaze! Ready!",
		Expression: "excited",
		Source:     "assistant",
		Heard:      "Hi Rocky",
		Segments: []runtime.SpeechSegment{
			{Text: "Amaze!", Expression: "excited"},
			{Text: "Ready!", Expression: "curious"},
		},
	}))

	loadedSpeech, err := svc.LoadSpeechHistory(25)
	require.NoError(t, err)
	require.Len(t, loadedSpeech, 2)
	assert.Equal(t, "Hello from Admin!", loadedSpeech[0].Text)
	assert.Equal(t, "admin", loadedSpeech[0].Source)
	assert.Equal(t, "Hi Rocky", loadedSpeech[1].Heard)
	require.Len(t, loadedSpeech[1].Segments, 2)
	assert.Equal(t, "Amaze!", loadedSpeech[1].Segments[0].Text)
	assert.Equal(t, "curious", loadedSpeech[1].Segments[1].Expression)
}
