package prompt

import (
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type (
	// Prompt represents a modular, editable prompt fragment associated with a character in character_prompts.
	Prompt struct {
		ID          uuid.UUID  `db:"id" json:"id"`
		CharacterID uuid.UUID  `db:"character_id" json:"character_id"`
		Name        string     `db:"name" json:"name"`
		Key         string     `db:"prompt_key" json:"prompt_key"`
		Content     string     `db:"content" json:"content"`
		IsActive    bool       `db:"is_active" json:"is_active"`
		CreatedAt   time.Time  `db:"created_at" json:"created_at"`
		UpdatedAt   *time.Time `db:"updated_at" json:"updated_at,omitempty"`
		DeletedAt   *time.Time `db:"deleted_at" json:"deleted_at,omitempty"`
	}

	// Prompts is a collection of Prompt entities.
	Prompts []Prompt

	// PromptRepository defines persistence operations for Prompt entities.
	PromptRepository interface {
		Find(id uuid.UUID) (*Prompt, error)
		FindManyByCharacterID(characterID uuid.UUID) (Prompts, error)
		Create(entity *Prompt) error
		Update(entity *Prompt) error
		UpsertByKey(characterID uuid.UUID, key, name, content string) error
	}

	// Repository manages Prompt data in MariaDB.
	Repository struct {
		database *sqlx.DB
	}
)

// CreatePrompt creates a new Repository instance for character_prompts.
func CreatePrompt(d *sqlx.DB) *Repository {
	return &Repository{database: d}
}

// Find fetches a single non-deleted Prompt by UUID.
func (r *Repository) Find(id uuid.UUID) (*Prompt, error) {
	var p Prompt
	err := r.database.Get(&p, `SELECT * FROM character_prompts WHERE id = ? AND deleted_at IS NULL`, id)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// FindManyByCharacterID fetches all non-deleted prompts for a given character.
func (r *Repository) FindManyByCharacterID(characterID uuid.UUID) (Prompts, error) {
	var items Prompts
	err := r.database.Select(&items, `SELECT * FROM character_prompts WHERE character_id = ? AND deleted_at IS NULL ORDER BY created_at ASC`, characterID)
	if err != nil {
		return nil, err
	}
	return items, nil
}

// Create persists a new Prompt in the database.
func (r *Repository) Create(entity *Prompt) error {
	if entity.ID == uuid.Nil {
		entity.ID = uuid.New()
	}
	if entity.CreatedAt.IsZero() {
		entity.CreatedAt = time.Now().UTC()
	}

	_, err := r.database.NamedExec(`
		INSERT INTO character_prompts (id, character_id, name, prompt_key, content, is_active, created_at)
		VALUES (:id, :character_id, :name, :prompt_key, :content, :is_active, :created_at)
	`, entity)
	return err
}

// Update persists changes to an existing Prompt in the database.
func (r *Repository) Update(entity *Prompt) error {
	now := time.Now().UTC()
	entity.UpdatedAt = &now

	_, err := r.database.NamedExec(`
		UPDATE character_prompts
		SET name = :name,
		    prompt_key = :prompt_key,
		    content = :content,
		    is_active = :is_active,
		    updated_at = :updated_at
		WHERE id = :id AND deleted_at IS NULL
	`, entity)
	return err
}

// UpsertByKey creates or updates a prompt fragment for a character keyed by prompt_key.
func (r *Repository) UpsertByKey(characterID uuid.UUID, key, name, content string) error {
	now := time.Now().UTC()
	if name == "" {
		name = key
	}

	_, err := r.database.Exec(`
		INSERT INTO character_prompts (id, character_id, name, prompt_key, content, is_active, created_at)
		VALUES (?, ?, ?, ?, ?, 1, ?)
		ON DUPLICATE KEY UPDATE
			name = VALUES(name),
			content = VALUES(content),
			is_active = 1,
			deleted_at = NULL,
			updated_at = ?
	`, uuid.New(), characterID, name, key, content, now, now)
	return err
}
