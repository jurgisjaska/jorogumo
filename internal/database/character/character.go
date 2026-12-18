package character

import (
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type (
	// Character represents an AI assistant persona configuration (e.g. Rocky-inspired companion).
	Character struct {
		ID                 uuid.UUID  `db:"id" json:"id"`
		Name               string     `db:"name" json:"name"`
		Slug               string     `db:"slug" json:"slug"`
		PersonaDescription string     `db:"persona_description" json:"persona_description"`
		SystemPrompt       string     `db:"system_prompt" json:"system_prompt"`
		VoiceConfig        string     `db:"voice_config" json:"voice_config"`
		ModelProvider      string     `db:"model_provider" json:"model_provider"`
		ModelName          string     `db:"model_name" json:"model_name"`
		Temperature        float64    `db:"temperature" json:"temperature"`
		IsActive           bool       `db:"is_active" json:"is_active"`
		CreatedAt          time.Time  `db:"created_at" json:"created_at"`
		UpdatedAt          *time.Time `db:"updated_at" json:"updated_at"`
		DeletedAt          *time.Time `db:"deleted_at" json:"deleted_at"`
	}

	// Characters is a collection of Character entities.
	Characters []Character

	// CharacterRepository defines persistence operations for Character entities.
	CharacterRepository interface {
		Find(id uuid.UUID) (*Character, error)
		FindBySlug(slug string) (*Character, error)
		FindActive() (*Character, error)
		FindAll() (Characters, error)
		Create(entity *Character) error
		Update(entity *Character) error
		SetActive(id uuid.UUID) error
		Delete(id uuid.UUID) error
	}

	// Repository manages Character data in MariaDB.
	Repository struct {
		database *sqlx.DB
	}
)

// CreateCharacter creates a new Repository instance for characters.
func CreateCharacter(d *sqlx.DB) *Repository {
	return &Repository{database: d}
}

const characterSelectColumns = `
	id, name, slug, persona_description, system_prompt,
	COALESCE(voice_config, '{}') AS voice_config,
	model_provider, model_name, temperature, is_active,
	created_at, updated_at, deleted_at
`

// Find fetches a single non-deleted Character by UUID.
func (r *Repository) Find(id uuid.UUID) (*Character, error) {
	var c Character
	err := r.database.Get(&c, `SELECT `+characterSelectColumns+` FROM characters WHERE id = ? AND deleted_at IS NULL`, id)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// FindBySlug fetches a single non-deleted Character by slug.
func (r *Repository) FindBySlug(slug string) (*Character, error) {
	var c Character
	err := r.database.Get(&c, `SELECT `+characterSelectColumns+` FROM characters WHERE slug = ? AND deleted_at IS NULL`, slug)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// FindActive fetches the currently active Character profile.
func (r *Repository) FindActive() (*Character, error) {
	var c Character
	err := r.database.Get(&c, `SELECT `+characterSelectColumns+` FROM characters WHERE is_active = 1 AND deleted_at IS NULL LIMIT 1`)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// FindAll fetches all non-deleted Character profiles ordered by creation time.
func (r *Repository) FindAll() (Characters, error) {
	var items Characters
	err := r.database.Select(&items, `SELECT `+characterSelectColumns+` FROM characters WHERE deleted_at IS NULL ORDER BY created_at ASC, name ASC`)
	if err != nil {
		return nil, err
	}
	return items, nil
}

// Create persists a new Character in the database.
func (r *Repository) Create(entity *Character) error {
	if entity.ID == uuid.Nil {
		entity.ID = uuid.New()
	}
	if entity.CreatedAt.IsZero() {
		entity.CreatedAt = time.Now().UTC()
	}

	_, err := r.database.NamedExec(`
		INSERT INTO characters (
			id, name, slug, persona_description, system_prompt, voice_config,
			model_provider, model_name, temperature, is_active, created_at
		) VALUES (
			:id, :name, :slug, :persona_description, :system_prompt, :voice_config,
			:model_provider, :model_name, :temperature, :is_active, :created_at
		)
	`, entity)
	return err
}

// Update persists changes to an existing Character in the database.
func (r *Repository) Update(entity *Character) error {
	now := time.Now().UTC()
	entity.UpdatedAt = &now

	_, err := r.database.NamedExec(`
		UPDATE characters
		SET name = :name,
		    slug = :slug,
		    persona_description = :persona_description,
		    system_prompt = :system_prompt,
		    voice_config = :voice_config,
		    model_provider = :model_provider,
		    model_name = :model_name,
		    temperature = :temperature,
		    is_active = :is_active,
		    updated_at = :updated_at
		WHERE id = :id AND deleted_at IS NULL
	`, entity)
	return err
}

// SetActive marks the given character as active and deactivates all other non-deleted characters.
func (r *Repository) SetActive(id uuid.UUID) error {
	tx, err := r.database.Beginx()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().UTC()
	if _, err := tx.Exec(`UPDATE characters SET is_active = 0, updated_at = ? WHERE deleted_at IS NULL`, now); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE characters SET is_active = 1, updated_at = ? WHERE id = ? AND deleted_at IS NULL`, now, id); err != nil {
		return err
	}

	return tx.Commit()
}

// Delete soft-deletes a character and frees its slug for future characters.
func (r *Repository) Delete(id uuid.UUID) error {
	now := time.Now().UTC()
	suffix := "-deleted-" + id.String()[:8]
	_, err := r.database.Exec(`
		UPDATE characters
		SET is_active = 0,
		    slug = CONCAT(LEFT(slug, 100), ?),
		    deleted_at = ?,
		    updated_at = ?
		WHERE id = ? AND deleted_at IS NULL
	`, suffix, now, now, id)
	return err
}
