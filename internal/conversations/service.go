package conversations

import (
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jurgisjaska/jorogumo/internal/ai"
	"github.com/jurgisjaska/jorogumo/internal/database/conversation"
	"github.com/jurgisjaska/jorogumo/internal/database/message"
	"github.com/jurgisjaska/jorogumo/internal/database/speech"
	"github.com/jurgisjaska/jorogumo/internal/runtime"
)

const maxTitleRunes = 80

var (
	// ErrInvalidConversationID is returned when a requested conversation ID is not a valid UUID.
	ErrInvalidConversationID = errors.New("invalid conversation id")
	// ErrConversationNotFound is returned when a conversation cannot be found in storage.
	ErrConversationNotFound = errors.New("conversation not found")
)

type (
	// TurnRecord holds the user prompt, assistant reply, and telemetry to persist for one chat turn.
	TurnRecord struct {
		DeviceID    string
		UserInput   string
		Response    string
		Expression  string
		Provider    string
		Model       string
		ToolsUsed   []string
		LatencyMs   int64
		PromptChars int
		Error       string
		Timestamp   time.Time
	}

	// MessageView is the API-friendly representation of a persisted message.
	MessageView struct {
		ID             string    `json:"id"`
		ConversationID string    `json:"conversation_id"`
		Role           string    `json:"role"`
		Content        string    `json:"content"`
		DeviceID       string    `json:"device_id,omitempty"`
		Expression     string    `json:"expression,omitempty"`
		Provider       string    `json:"provider,omitempty"`
		Model          string    `json:"model,omitempty"`
		ToolsUsed      []string  `json:"tools_used,omitempty"`
		LatencyMs      int64     `json:"latency_ms,omitempty"`
		PromptChars    int       `json:"prompt_chars,omitempty"`
		Error          string    `json:"error,omitempty"`
		CreatedAt      time.Time `json:"created_at"`
	}

	// Summary summarizes a persisted conversation for listing endpoints.
	Summary struct {
		ID           string     `json:"id"`
		CharacterID  string     `json:"character_id"`
		Title        string     `json:"title"`
		MessageCount int        `json:"message_count"`
		Ended        bool       `json:"ended"`
		EndedAt      *time.Time `json:"ended_at,omitempty"`
		LastMessage  string     `json:"last_message,omitempty"`
		CreatedAt    time.Time  `json:"created_at"`
		UpdatedAt    time.Time  `json:"updated_at"`
	}

	// Detail holds a persisted conversation along with its chronological messages.
	Detail struct {
		Summary
		Messages []MessageView `json:"messages"`
	}

	// Service persists and restores conversation and speech history using normalized MariaDB repositories.
	// When repositories are nil, all operations safely no-op so in-memory mode remains unaffected.
	Service struct {
		conversations conversation.ConversationRepository
		messages      message.MessageRepository
		speech        speech.SpeechRepository
	}
)

// CreateService constructs a conversation persistence Service.
func CreateService(convRepo conversation.ConversationRepository, msgRepo message.MessageRepository) *Service {
	return &Service{
		conversations: convRepo,
		messages:      msgRepo,
	}
}

// SetSpeechRepository attaches the dedicated speech_utterances / speech_segments repository.
func (s *Service) SetSpeechRepository(repo speech.SpeechRepository) *Service {
	s.speech = repo
	return s
}

// RecordSpeech persists a single newly enqueued speech utterance and its segments into speech_utterances / speech_segments.
func (s *Service) RecordSpeech(characterID string, utterance runtime.SpeechUtterance) error {
	if s == nil || s.speech == nil {
		return nil
	}
	text := strings.TrimSpace(utterance.Text)
	if text == "" {
		return nil
	}

	var charPtr *uuid.UUID
	if parsed, err := uuid.Parse(strings.TrimSpace(characterID)); err == nil {
		charPtr = &parsed
	}

	createdAt := utterance.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}

	segments := make([]speech.Segment, 0, len(utterance.Segments))
	for idx, seg := range utterance.Segments {
		segText := strings.TrimSpace(seg.Text)
		if segText == "" {
			continue
		}
		segments = append(segments, speech.Segment{
			ID:           newOrderedUUID(),
			SegmentOrder: idx,
			Text:         segText,
			Expression:   strings.TrimSpace(seg.Expression),
			CreatedAt:    createdAt,
		})
	}

	entity := &speech.Utterance{
		ID:                newOrderedUUID(),
		SequenceNo:        utterance.ID,
		CharacterID:       charPtr,
		Text:              text,
		Expression:        strings.TrimSpace(utterance.Expression),
		Source:            strings.TrimSpace(utterance.Source),
		DeviceLabel:       strings.TrimSpace(utterance.DeviceID),
		TargetDeviceLabel: strings.TrimSpace(utterance.TargetDeviceID),
		Heard:             strings.TrimSpace(utterance.Heard),
		PromptChars:       utterance.PromptChars,
		Provider:          strings.TrimSpace(utterance.Provider),
		ModelName:         strings.TrimSpace(utterance.Model),
		LatencyMs:         utterance.LatencyMs,
		Interrupt:         utterance.Interrupt,
		ExpectFollowUp:    utterance.ExpectFollowUp,
		CreatedAt:         createdAt,
		Segments:          segments,
	}
	return s.speech.Create(entity)
}

// LoadSpeechHistory restores recent spoken utterances from speech_utterances and speech_segments.
// If no utterances exist yet, it falls back to synthesizing entries from recent assistant interactions.
func (s *Service) LoadSpeechHistory(limit int) ([]runtime.SpeechUtterance, error) {
	if s == nil {
		return nil, nil
	}
	if limit <= 0 {
		limit = 25
	}

	if s.speech != nil {
		rows, err := s.speech.FindRecent(limit)
		if err != nil {
			return nil, err
		}
		if len(rows) > 0 {
			out := make([]runtime.SpeechUtterance, 0, len(rows))
			for _, row := range rows {
				var segs []runtime.SpeechSegment
				if len(row.Segments) > 0 {
					segs = make([]runtime.SpeechSegment, 0, len(row.Segments))
					for _, seg := range row.Segments {
						segs = append(segs, runtime.SpeechSegment{
							Text:       seg.Text,
							Expression: seg.Expression,
						})
					}
				}
				out = append(out, runtime.SpeechUtterance{
					ID:             row.SequenceNo,
					Text:           row.Text,
					Expression:     row.Expression,
					Segments:       segs,
					Source:         row.Source,
					DeviceID:       row.DeviceLabel,
					TargetDeviceID: row.TargetDeviceLabel,
					Heard:          row.Heard,
					PromptChars:    row.PromptChars,
					Provider:       row.Provider,
					Model:          row.ModelName,
					LatencyMs:      row.LatencyMs,
					Interrupt:      row.Interrupt,
					ExpectFollowUp: row.ExpectFollowUp,
					CreatedAt:      row.CreatedAt,
				})
			}
			return out, nil
		}
	}

	// Fallback if conversations exist before speech_utterances has any rows.
	interactions, err := s.LoadRecentInteractions(limit)
	if err != nil || len(interactions) == 0 {
		return nil, err
	}
	out := make([]runtime.SpeechUtterance, 0, len(interactions))
	var seq uint64
	for _, item := range interactions {
		text := strings.TrimSpace(item.Response)
		if text == "" || text == "(conversation ended)" || strings.HasPrefix(text, "[error]") {
			continue
		}
		seq++
		out = append(out, runtime.SpeechUtterance{
			ID:          seq,
			Text:        text,
			Expression:  item.Expression,
			Source:      "assistant",
			DeviceID:    item.DeviceID,
			Heard:       item.UserInput,
			PromptChars: item.PromptChars,
			Provider:    item.Provider,
			Model:       item.Model,
			LatencyMs:   item.LatencyMs,
			CreatedAt:   item.Timestamp,
		})
	}
	return out, nil
}

// Enabled reports whether database repositories are attached.
func (s *Service) Enabled() bool {
	return s != nil && s.conversations != nil && s.messages != nil
}

// ActiveConversation returns the latest non-ended conversation ID and up to maxTurns pairs
// of user/assistant LLM context messages for the given character.
func (s *Service) ActiveConversation(characterID string, maxTurns int) (string, []ai.Message, error) {
	if !s.Enabled() {
		return "", nil, nil
	}

	charUUID, err := uuid.Parse(strings.TrimSpace(characterID))
	if err != nil {
		return "", nil, nil
	}

	latest, err := s.conversations.FindLatestByCharacterID(charUUID)
	if err != nil || latest == nil {
		return "", nil, err
	}

	// If the most recent conversation was ended with "stop", start fresh on the next turn.
	if latest.EndedAt != nil {
		return "", nil, nil
	}

	limit := maxTurns*2 + 4
	if limit < 10 {
		limit = 24
	}
	rows, err := s.messages.FindRecentByConversationID(latest.ID, limit)
	if err != nil {
		return "", nil, err
	}
	if len(rows) == 0 {
		return latest.ID.String(), nil, nil
	}

	history := make([]ai.Message, 0, len(rows))
	for _, row := range rows {
		if row.Role != message.RoleUser && row.Role != message.RoleAssistant {
			continue
		}
		if row.ErrorMessage != nil && strings.TrimSpace(*row.ErrorMessage) != "" {
			continue
		}
		content := strings.TrimSpace(row.Content)
		if content == "" {
			continue
		}
		history = append(history, ai.Message{
			Role:    row.Role,
			Content: content,
		})
	}

	maxMessages := maxTurns * 2
	if maxMessages > 0 && len(history) > maxMessages {
		history = history[len(history)-maxMessages:]
	}

	return latest.ID.String(), history, nil
}

// RecordTurn persists a user prompt and assistant response into the active conversation
// (creating a new conversation row if conversationID is empty).
func (s *Service) RecordTurn(characterID, conversationID string, turn TurnRecord) (string, error) {
	if !s.Enabled() {
		return conversationID, nil
	}

	charUUID, err := uuid.Parse(strings.TrimSpace(characterID))
	if err != nil {
		return conversationID, nil
	}

	now := turn.Timestamp
	if now.IsZero() {
		now = time.Now().UTC()
	}

	var convUUID uuid.UUID
	createdNew := false
	if trimmed := strings.TrimSpace(conversationID); trimmed != "" {
		if parsed, parseErr := uuid.Parse(trimmed); parseErr == nil {
			convUUID = parsed
		}
	}

	deviceLabel := strings.TrimSpace(turn.DeviceID)

	if convUUID == uuid.Nil {
		title := buildConversationTitle(turn.UserInput)
		conv := &conversation.Conversation{
			ID:          newOrderedUUID(),
			CharacterID: charUUID,
			DeviceLabel: deviceLabel,
			Title:       &title,
			CreatedAt:   now,
			UpdatedAt:   &now,
		}
		if err := s.conversations.Create(conv); err != nil {
			return "", err
		}
		convUUID = conv.ID
		createdNew = true
	}

	if userText := strings.TrimSpace(turn.UserInput); userText != "" {
		userMsg := &message.Message{
			ID:             newOrderedUUID(),
			ConversationID: convUUID,
			Role:           message.RoleUser,
			Content:        userText,
			DeviceLabel:    deviceLabel,
			CreatedAt:      now,
		}
		if err := s.messages.Create(userMsg); err != nil {
			return convUUID.String(), err
		}
	}

	assistantText := strings.TrimSpace(turn.Response)
	errText := strings.TrimSpace(turn.Error)
	if assistantText != "" || errText != "" {
		if assistantText == "" {
			assistantText = "[error] " + errText
		}
		var errPtr *string
		if errText != "" {
			errPtr = &errText
		}
		assistantMsg := &message.Message{
			ID:             newOrderedUUID(),
			ConversationID: convUUID,
			Role:           message.RoleAssistant,
			Content:        assistantText,
			DeviceLabel:    deviceLabel,
			Expression:     strings.TrimSpace(turn.Expression),
			Provider:       strings.TrimSpace(turn.Provider),
			ModelName:      strings.TrimSpace(turn.Model),
			ToolsUsed:      turn.ToolsUsed,
			LatencyMs:      turn.LatencyMs,
			PromptChars:    turn.PromptChars,
			ErrorMessage:   errPtr,
			CreatedAt:      now,
		}
		if err := s.messages.Create(assistantMsg); err != nil {
			return convUUID.String(), err
		}
	}

	if !createdNew {
		_ = s.conversations.Touch(convUUID)
	}

	return convUUID.String(), nil
}

// EndConversation marks the active conversation ended via conversations.ended_at so history remains
// stored cleanly while subsequent messages begin a new conversation session.
func (s *Service) EndConversation(characterID, conversationID, deviceID, userInput string) error {
	if !s.Enabled() {
		return nil
	}

	var convUUID uuid.UUID
	if trimmed := strings.TrimSpace(conversationID); trimmed != "" {
		if parsed, err := uuid.Parse(trimmed); err == nil {
			convUUID = parsed
		}
	}

	if convUUID == uuid.Nil {
		charUUID, err := uuid.Parse(strings.TrimSpace(characterID))
		if err != nil {
			return nil
		}
		latest, err := s.conversations.FindLatestByCharacterID(charUUID)
		if err != nil || latest == nil || latest.EndedAt != nil {
			return err
		}
		convUUID = latest.ID
	}

	return s.conversations.End(convUUID, time.Now().UTC(), strings.TrimSpace(deviceID), strings.TrimSpace(userInput))
}

// LoadRecentInteractions reconstructs recent InteractionLog rows from persisted conversations
// in chronological order so the Admin Dashboard Assistant Log survives Brain restarts.
func (s *Service) LoadRecentInteractions(limit int) ([]runtime.InteractionLog, error) {
	if !s.Enabled() {
		return nil, nil
	}
	if limit <= 0 {
		limit = 50
	}

	convs, err := s.conversations.FindMany(20)
	if err != nil || len(convs) == 0 {
		return nil, err
	}

	// Process oldest -> newest among recent conversations so entries stay chronological.
	slices.Reverse(convs)

	entries := make([]runtime.InteractionLog, 0, limit)
	for _, conv := range convs {
		rows, msgErr := s.messages.FindManyByConversationID(conv.ID, 0)
		if msgErr != nil {
			continue
		}

		var pendingUser *message.Message
		for i := range rows {
			row := rows[i]
			switch row.Role {
			case message.RoleUser:
				cp := row
				pendingUser = &cp

			case message.RoleAssistant:
				userInput := ""
				deviceID := row.DeviceLabel
				if pendingUser != nil {
					userInput = pendingUser.Content
					if deviceID == "" {
						deviceID = pendingUser.DeviceLabel
					}
					pendingUser = nil
				}
				if deviceID == "" {
					deviceID = conv.DeviceLabel
				}
				entries = append(entries, runtime.InteractionLog{
					Timestamp:   row.CreatedAt,
					DeviceID:    deviceID,
					UserInput:   userInput,
					Response:    row.Content,
					Expression:  row.Expression,
					ToolsUsed:   row.ToolsUsed,
					PromptChars: row.PromptChars,
					Provider:    row.Provider,
					Model:       row.ModelName,
					LatencyMs:   row.LatencyMs,
				})
			}
		}

		if conv.EndedAt != nil {
			endedInput := "stop"
			if conv.EndedByInput != nil && strings.TrimSpace(*conv.EndedByInput) != "" {
				endedInput = strings.TrimSpace(*conv.EndedByInput)
			}
			endedDevice := conv.DeviceLabel
			if conv.EndedDeviceLabel != nil && strings.TrimSpace(*conv.EndedDeviceLabel) != "" {
				endedDevice = strings.TrimSpace(*conv.EndedDeviceLabel)
			}
			entries = append(entries, runtime.InteractionLog{
				Timestamp:  *conv.EndedAt,
				DeviceID:   endedDevice,
				UserInput:  endedInput,
				Response:   "(conversation ended)",
				Expression: "idle",
				ToolsUsed:  []string{"dev_stop_conversation"},
				Provider:   "command",
				Model:      "dev-command",
			})
		}
	}

	if len(entries) > limit {
		entries = entries[len(entries)-limit:]
	}
	return entries, nil
}

// List returns summaries of persisted conversations (optionally filtered by characterID).
func (s *Service) List(characterID string, limit int) ([]Summary, error) {
	if !s.Enabled() {
		return []Summary{}, nil
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}

	var rows conversation.Conversations
	var err error
	if trimmed := strings.TrimSpace(characterID); trimmed != "" {
		charUUID, parseErr := uuid.Parse(trimmed)
		if parseErr != nil {
			return []Summary{}, nil
		}
		rows, err = s.conversations.FindManyByCharacterID(charUUID, limit)
	} else {
		rows, err = s.conversations.FindMany(limit)
	}
	if err != nil {
		return nil, err
	}

	out := make([]Summary, 0, len(rows))
	for _, conv := range rows {
		msgs, _ := s.messages.FindManyByConversationID(conv.ID, 0)
		out = append(out, buildSummary(conv, msgs))
	}
	return out, nil
}

// Get returns a single persisted conversation with its full message transcript.
func (s *Service) Get(conversationID string) (*Detail, error) {
	if !s.Enabled() {
		return nil, ErrConversationNotFound
	}
	convUUID, err := uuid.Parse(strings.TrimSpace(conversationID))
	if err != nil {
		return nil, ErrInvalidConversationID
	}

	conv, err := s.conversations.Find(convUUID)
	if err != nil || conv == nil {
		return nil, ErrConversationNotFound
	}
	msgs, err := s.messages.FindManyByConversationID(conv.ID, 0)
	if err != nil {
		return nil, err
	}

	views := make([]MessageView, 0, len(msgs))
	for _, m := range msgs {
		errMsg := ""
		if m.ErrorMessage != nil {
			errMsg = *m.ErrorMessage
		}
		views = append(views, MessageView{
			ID:             m.ID.String(),
			ConversationID: m.ConversationID.String(),
			Role:           m.Role,
			Content:        m.Content,
			DeviceID:       m.DeviceLabel,
			Expression:     m.Expression,
			Provider:       m.Provider,
			Model:          m.ModelName,
			ToolsUsed:      m.ToolsUsed,
			LatencyMs:      m.LatencyMs,
			PromptChars:    m.PromptChars,
			Error:          errMsg,
			CreatedAt:      m.CreatedAt,
		})
	}

	return &Detail{
		Summary:  buildSummary(*conv, msgs),
		Messages: views,
	}, nil
}

// Delete soft-deletes a persisted conversation.
func (s *Service) Delete(conversationID string) error {
	if !s.Enabled() {
		return ErrConversationNotFound
	}
	convUUID, err := uuid.Parse(strings.TrimSpace(conversationID))
	if err != nil {
		return ErrInvalidConversationID
	}
	return s.conversations.Delete(convUUID)
}

func buildSummary(conv conversation.Conversation, msgs message.Messages) Summary {
	title := ""
	if conv.Title != nil {
		title = strings.TrimSpace(*conv.Title)
	}
	updatedAt := conv.CreatedAt
	if conv.UpdatedAt != nil && !conv.UpdatedAt.IsZero() {
		updatedAt = *conv.UpdatedAt
	}

	lastMsg := ""
	userAssistantCount := 0
	for _, m := range msgs {
		if m.Role == message.RoleUser || m.Role == message.RoleAssistant {
			userAssistantCount++
			if strings.TrimSpace(m.Content) != "" {
				lastMsg = m.Content
			}
		}
	}

	return Summary{
		ID:           conv.ID.String(),
		CharacterID:  conv.CharacterID.String(),
		Title:        title,
		MessageCount: userAssistantCount,
		Ended:        conv.EndedAt != nil,
		EndedAt:      conv.EndedAt,
		LastMessage:  lastMsg,
		CreatedAt:    conv.CreatedAt,
		UpdatedAt:    updatedAt,
	}
}

func buildConversationTitle(firstMessage string) string {
	clean := strings.Join(strings.Fields(strings.TrimSpace(firstMessage)), " ")
	if clean == "" {
		return "Conversation"
	}
	if utf8.RuneCountInString(clean) <= maxTitleRunes {
		return clean
	}
	runes := []rune(clean)
	return strings.TrimSpace(string(runes[:maxTitleRunes-1])) + "…"
}

func newOrderedUUID() uuid.UUID {
	if id, err := uuid.NewV7(); err == nil {
		return id
	}
	return uuid.New()
}
