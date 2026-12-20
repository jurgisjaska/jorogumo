package message

import (
	"database/sql"
	"slices"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

const (
	RoleSystem    = "system"
	RoleUser      = "user"
	RoleAssistant = "assistant"
	RoleTool      = "tool"
)

type (
	// ToolCall represents a single row in message_tool_calls.
	ToolCall struct {
		ID        uint64     `db:"id" json:"id"`
		MessageID uint64     `db:"message_id" json:"message_id"`
		ToolName  string     `db:"tool_name" json:"tool_name"`
		CallOrder int        `db:"call_order" json:"call_order"`
		CreatedAt time.Time  `db:"created_at" json:"created_at"`
		UpdatedAt *time.Time `db:"updated_at" json:"updated_at,omitempty"`
		DeletedAt *time.Time `db:"deleted_at" json:"deleted_at,omitempty"`
	}

	// Message represents a single persisted turn inside a conversation with typed telemetry columns.
	Message struct {
		ID             uint64     `db:"id" json:"id"`
		ConversationID uint64     `db:"conversation_id" json:"conversation_id"`
		Role           string     `db:"role" json:"role"`
		Content        string     `db:"content" json:"content"`
		DeviceLabel    string     `db:"device_label" json:"device_label,omitempty"`
		Expression     string     `db:"expression" json:"expression,omitempty"`
		Provider       string     `db:"provider" json:"provider,omitempty"`
		ModelName      string     `db:"model_name" json:"model_name,omitempty"`
		LatencyMs      int64      `db:"latency_ms" json:"latency_ms,omitempty"`
		PromptChars    int        `db:"prompt_chars" json:"prompt_chars,omitempty"`
		ErrorMessage   *string    `db:"error_message" json:"error_message,omitempty"`
		CreatedAt      time.Time  `db:"created_at" json:"created_at"`
		UpdatedAt      *time.Time `db:"updated_at" json:"updated_at,omitempty"`
		DeletedAt      *time.Time `db:"deleted_at" json:"deleted_at,omitempty"`
		ToolsUsed      []string   `db:"-" json:"tools_used,omitempty"`
	}

	// Messages is a collection of Message entities.
	Messages []Message

	// MessageRepository defines persistence operations for Message entities.
	MessageRepository interface {
		Find(id uint64) (*Message, error)
		FindManyByConversationID(conversationID uint64, limit int) (Messages, error)
		FindRecentByConversationID(conversationID uint64, limit int) (Messages, error)
		Create(entity *Message) error
		Update(entity *Message) error
	}

	// Repository manages Message and message_tool_calls data in MariaDB.
	Repository struct {
		database *sqlx.DB
	}
)

// CreateMessage creates a new Repository instance for messages.
func CreateMessage(d *sqlx.DB) *Repository {
	return &Repository{database: d}
}

const messageSelectColumns = `
	id, conversation_id, role, content,
	device_label, expression, provider, model_name,
	latency_ms, prompt_chars, error_message,
	created_at, updated_at, deleted_at
`

// Find fetches a single non-deleted Message by ID along with its tool calls.
func (r *Repository) Find(id uint64) (*Message, error) {
	var item Message
	err := r.database.Get(&item, `SELECT `+messageSelectColumns+` FROM messages WHERE id = ? AND deleted_at IS NULL`, id)
	if err != nil {
		return nil, err
	}
	items := Messages{item}
	if err := r.hydrateToolCalls(items); err != nil {
		return nil, err
	}
	return &items[0], nil
}

// FindManyByConversationID fetches non-deleted messages for a conversation in chronological order.
func (r *Repository) FindManyByConversationID(conversationID uint64, limit int) (Messages, error) {
	var items Messages
	var err error
	if limit > 0 {
		err = r.database.Select(&items, `
			SELECT `+messageSelectColumns+`
			FROM messages
			WHERE conversation_id = ? AND deleted_at IS NULL
			ORDER BY created_at ASC, id ASC
			LIMIT ?
		`, conversationID, limit)
	} else {
		err = r.database.Select(&items, `
			SELECT `+messageSelectColumns+`
			FROM messages
			WHERE conversation_id = ? AND deleted_at IS NULL
			ORDER BY created_at ASC, id ASC
		`, conversationID)
	}
	if err != nil {
		return nil, err
	}
	if err := r.hydrateToolCalls(items); err != nil {
		return nil, err
	}
	return items, nil
}

// FindRecentByConversationID returns the most recent N messages for a conversation in chronological order.
func (r *Repository) FindRecentByConversationID(conversationID uint64, limit int) (Messages, error) {
	if limit <= 0 {
		return r.FindManyByConversationID(conversationID, 0)
	}
	var items Messages
	err := r.database.Select(&items, `
		SELECT `+messageSelectColumns+`
		FROM messages
		WHERE conversation_id = ? AND deleted_at IS NULL
		ORDER BY created_at DESC, id DESC
		LIMIT ?
	`, conversationID, limit)
	if err != nil {
		return nil, err
	}
	slices.Reverse(items)
	if err := r.hydrateToolCalls(items); err != nil {
		return nil, err
	}
	return items, nil
}

// Create persists a new Message and its tool calls in a transaction.
func (r *Repository) Create(entity *Message) error {
	if entity.CreatedAt.IsZero() {
		entity.CreatedAt = time.Now().UTC()
	}

	tx, err := r.database.Beginx()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var res sql.Result
	if entity.ID > 0 {
		res, err = tx.NamedExec(`
			INSERT INTO messages (
				id, conversation_id, role, content,
				device_label, expression, provider, model_name,
				latency_ms, prompt_chars, error_message, created_at
			) VALUES (
				:id, :conversation_id, :role, :content,
				:device_label, :expression, :provider, :model_name,
				:latency_ms, :prompt_chars, :error_message, :created_at
			)
		`, entity)
	} else {
		res, err = tx.NamedExec(`
			INSERT INTO messages (
				conversation_id, role, content,
				device_label, expression, provider, model_name,
				latency_ms, prompt_chars, error_message, created_at
			) VALUES (
				:conversation_id, :role, :content,
				:device_label, :expression, :provider, :model_name,
				:latency_ms, :prompt_chars, :error_message, :created_at
			)
		`, entity)
	}
	if err != nil {
		return err
	}
	if entity.ID == 0 {
		if id, idErr := res.LastInsertId(); idErr == nil && id > 0 {
			entity.ID = uint64(id)
		}
	}

	if err := replaceToolCallsTx(tx, entity.ID, entity.ToolsUsed, entity.CreatedAt); err != nil {
		return err
	}

	return tx.Commit()
}

// Update persists changes to an existing Message and its tool calls in a transaction.
func (r *Repository) Update(entity *Message) error {
	now := time.Now().UTC()
	entity.UpdatedAt = &now

	tx, err := r.database.Beginx()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.NamedExec(`
		UPDATE messages
		SET role = :role,
		    content = :content,
		    device_label = :device_label,
		    expression = :expression,
		    provider = :provider,
		    model_name = :model_name,
		    latency_ms = :latency_ms,
		    prompt_chars = :prompt_chars,
		    error_message = :error_message,
		    updated_at = :updated_at
		WHERE id = :id AND deleted_at IS NULL
	`, entity)
	if err != nil {
		return err
	}

	if err := replaceToolCallsTx(tx, entity.ID, entity.ToolsUsed, now); err != nil {
		return err
	}

	return tx.Commit()
}

func (r *Repository) hydrateToolCalls(items Messages) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]uint64, 0, len(items))
	for _, m := range items {
		ids = append(ids, m.ID)
	}
	query, args, err := sqlx.In(`
		SELECT id, message_id, tool_name, call_order, created_at, updated_at, deleted_at
		FROM message_tool_calls
		WHERE message_id IN (?) AND deleted_at IS NULL
		ORDER BY call_order ASC, created_at ASC
	`, ids)
	if err != nil {
		return err
	}
	query = r.database.Rebind(query)

	var calls []ToolCall
	if err := r.database.Select(&calls, query, args...); err != nil {
		return err
	}
	byMsg := make(map[uint64][]string, len(calls))
	for _, c := range calls {
		byMsg[c.MessageID] = append(byMsg[c.MessageID], c.ToolName)
	}
	for i := range items {
		if tools := byMsg[items[i].ID]; len(tools) > 0 {
			items[i].ToolsUsed = tools
		}
	}
	return nil
}

func replaceToolCallsTx(tx *sqlx.Tx, messageID uint64, tools []string, now time.Time) error {
	if _, err := tx.Exec(`DELETE FROM message_tool_calls WHERE message_id = ?`, messageID); err != nil {
		return err
	}
	for idx, rawName := range tools {
		name := strings.TrimSpace(rawName)
		if name == "" {
			continue
		}
		_, err := tx.Exec(`
			INSERT INTO message_tool_calls (message_id, tool_name, call_order, created_at)
			VALUES (?, ?, ?, ?)
		`, messageID, name, idx, now)
		if err != nil {
			return err
		}
	}
	return nil
}
