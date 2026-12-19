package conversation

import (
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type (
	// Conversation represents a persisted multi-turn dialogue session with a character.
	Conversation struct {
		ID               uuid.UUID  `db:"id" json:"id"`
		CharacterID      uuid.UUID  `db:"character_id" json:"character_id"`
		DeviceID         *uuid.UUID `db:"device_id" json:"device_id,omitempty"`
		DeviceLabel      string     `db:"device_label" json:"device_label,omitempty"`
		Title            *string    `db:"title" json:"title,omitempty"`
		EndedAt          *time.Time `db:"ended_at" json:"ended_at,omitempty"`
		EndedByInput     *string    `db:"ended_by_input" json:"ended_by_input,omitempty"`
		EndedDeviceLabel *string    `db:"ended_device_label" json:"ended_device_label,omitempty"`
		CreatedAt        time.Time  `db:"created_at" json:"created_at"`
		UpdatedAt        *time.Time `db:"updated_at" json:"updated_at,omitempty"`
		DeletedAt        *time.Time `db:"deleted_at" json:"deleted_at,omitempty"`
	}

	// Conversations is a collection of Conversation entities.
	Conversations []Conversation

	// ConversationRepository defines persistence operations for Conversation entities.
	ConversationRepository interface {
		Find(id uuid.UUID) (*Conversation, error)
		FindLatestByCharacterID(characterID uuid.UUID) (*Conversation, error)
		FindMany(limit int) (Conversations, error)
		FindManyByCharacterID(characterID uuid.UUID, limit int) (Conversations, error)
		Create(entity *Conversation) error
		Update(entity *Conversation) error
		Touch(id uuid.UUID) error
		End(id uuid.UUID, endedAt time.Time, deviceLabel, userInput string) error
		Delete(id uuid.UUID) error
	}

	// Repository manages Conversation data in MariaDB.
	Repository struct {
		database *sqlx.DB
	}
)

// CreateConversation creates a new Repository instance for conversations.
func CreateConversation(d *sqlx.DB) *Repository {
	return &Repository{database: d}
}

// Find fetches a single non-deleted Conversation by UUID.
func (r *Repository) Find(id uuid.UUID) (*Conversation, error) {
	var item Conversation
	err := r.database.Get(&item, `SELECT * FROM conversations WHERE id = ? AND deleted_at IS NULL`, id)
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// FindLatestByCharacterID returns the most recently active non-deleted Conversation for a character,
// or (nil, nil) if none exist yet.
func (r *Repository) FindLatestByCharacterID(characterID uuid.UUID) (*Conversation, error) {
	var item Conversation
	err := r.database.Get(&item, `
		SELECT *
		FROM conversations
		WHERE character_id = ? AND deleted_at IS NULL
		ORDER BY COALESCE(updated_at, created_at) DESC, created_at DESC
		LIMIT 1
	`, characterID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// FindMany fetches recent non-deleted conversations ordered by most recent activity first.
func (r *Repository) FindMany(limit int) (Conversations, error) {
	if limit <= 0 {
		limit = 50
	}
	var items Conversations
	err := r.database.Select(&items, `
		SELECT *
		FROM conversations
		WHERE deleted_at IS NULL
		ORDER BY COALESCE(updated_at, created_at) DESC, created_at DESC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	return items, nil
}

// FindManyByCharacterID fetches recent non-deleted conversations for a specific character.
func (r *Repository) FindManyByCharacterID(characterID uuid.UUID, limit int) (Conversations, error) {
	if limit <= 0 {
		limit = 50
	}
	var items Conversations
	err := r.database.Select(&items, `
		SELECT *
		FROM conversations
		WHERE character_id = ? AND deleted_at IS NULL
		ORDER BY COALESCE(updated_at, created_at) DESC, created_at DESC
		LIMIT ?
	`, characterID, limit)
	if err != nil {
		return nil, err
	}
	return items, nil
}

// Create persists a new Conversation in the database.
func (r *Repository) Create(entity *Conversation) error {
	if entity.ID == uuid.Nil {
		if id, err := uuid.NewV7(); err == nil {
			entity.ID = id
		} else {
			entity.ID = uuid.New()
		}
	}
	if entity.CreatedAt.IsZero() {
		entity.CreatedAt = time.Now().UTC()
	}

	_, err := r.database.NamedExec(`
		INSERT INTO conversations (
			id, character_id, device_id, device_label, title,
			ended_at, ended_by_input, ended_device_label,
			created_at, updated_at
		)
		VALUES (
			:id, :character_id, :device_id, :device_label, :title,
			:ended_at, :ended_by_input, :ended_device_label,
			:created_at, :updated_at
		)
	`, entity)
	return err
}

// Update persists changes to an existing Conversation in the database.
func (r *Repository) Update(entity *Conversation) error {
	now := time.Now().UTC()
	entity.UpdatedAt = &now

	_, err := r.database.NamedExec(`
		UPDATE conversations
		SET title = :title,
		    device_id = :device_id,
		    device_label = :device_label,
		    ended_at = :ended_at,
		    ended_by_input = :ended_by_input,
		    ended_device_label = :ended_device_label,
		    updated_at = :updated_at
		WHERE id = :id AND deleted_at IS NULL
	`, entity)
	return err
}

// Touch refreshes a conversation's updated_at timestamp.
func (r *Repository) Touch(id uuid.UUID) error {
	now := time.Now().UTC()
	_, err := r.database.Exec(`
		UPDATE conversations
		SET updated_at = ?
		WHERE id = ? AND deleted_at IS NULL
	`, now, id)
	return err
}

// End marks a conversation as ended without writing a synthetic message row.
func (r *Repository) End(id uuid.UUID, endedAt time.Time, deviceLabel, userInput string) error {
	if endedAt.IsZero() {
		endedAt = time.Now().UTC()
	}
	var inputPtr, devPtr *string
	if userInput != "" {
		inputPtr = &userInput
	}
	if deviceLabel != "" {
		devPtr = &deviceLabel
	}
	_, err := r.database.Exec(`
		UPDATE conversations
		SET ended_at = ?,
		    ended_by_input = ?,
		    ended_device_label = ?,
		    updated_at = ?
		WHERE id = ? AND deleted_at IS NULL
	`, endedAt, inputPtr, devPtr, endedAt, id)
	return err
}

// Delete soft-deletes a conversation.
func (r *Repository) Delete(id uuid.UUID) error {
	now := time.Now().UTC()
	_, err := r.database.Exec(`
		UPDATE conversations
		SET deleted_at = ?, updated_at = ?
		WHERE id = ? AND deleted_at IS NULL
	`, now, now, id)
	return err
}
