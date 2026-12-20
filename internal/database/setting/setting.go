package setting

import (
	"database/sql"
	"time"

	"github.com/jmoiron/sqlx"
)

type (
	// Setting represents a runtime configuration entry modifiable from the admin dashboard.
	Setting struct {
		ID          uint64     `db:"id" json:"id"`
		Key         string     `db:"setting_key" json:"setting_key"`
		Value       string     `db:"setting_value" json:"setting_value"`
		Description string     `db:"description" json:"description"`
		CreatedAt   time.Time  `db:"created_at" json:"created_at"`
		UpdatedAt   *time.Time `db:"updated_at" json:"updated_at"`
		DeletedAt   *time.Time `db:"deleted_at" json:"deleted_at"`
	}

	// Settings is a collection of Setting entities.
	Settings []Setting

	// SettingRepository defines persistence operations for Setting entities.
	SettingRepository interface {
		Find(id uint64) (*Setting, error)
		FindByKey(key string) (*Setting, error)
		Create(entity *Setting) error
		Update(entity *Setting) error
		UpsertByKey(key, value, description string) error
	}

	// Repository manages Setting data in MariaDB.
	Repository struct {
		database *sqlx.DB
	}
)

// CreateSetting creates a new Repository instance for settings.
func CreateSetting(d *sqlx.DB) *Repository {
	return &Repository{database: d}
}

const settingSelectColumns = `
	id, setting_key, setting_value,
	COALESCE(description, '') AS description,
	created_at, updated_at, deleted_at
`

// Find fetches a single non-deleted Setting by ID.
func (r *Repository) Find(id uint64) (*Setting, error) {
	var item Setting
	err := r.database.Get(&item, `SELECT `+settingSelectColumns+` FROM settings WHERE id = ? AND deleted_at IS NULL`, id)
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// FindByKey fetches a single non-deleted Setting by key.
func (r *Repository) FindByKey(key string) (*Setting, error) {
	var item Setting
	err := r.database.Get(&item, `SELECT `+settingSelectColumns+` FROM settings WHERE setting_key = ? AND deleted_at IS NULL`, key)
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// Create persists a new Setting in the database.
func (r *Repository) Create(entity *Setting) error {
	if entity.CreatedAt.IsZero() {
		entity.CreatedAt = time.Now().UTC()
	}

	var (
		res sql.Result
		err error
	)
	if entity.ID > 0 {
		res, err = r.database.NamedExec(`
			INSERT INTO settings (id, setting_key, setting_value, description, created_at)
			VALUES (:id, :setting_key, :setting_value, :description, :created_at)
		`, entity)
	} else {
		res, err = r.database.NamedExec(`
			INSERT INTO settings (setting_key, setting_value, description, created_at)
			VALUES (:setting_key, :setting_value, :description, :created_at)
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
	return nil
}

// Update persists changes to an existing Setting in the database.
func (r *Repository) Update(entity *Setting) error {
	now := time.Now().UTC()
	entity.UpdatedAt = &now

	_, err := r.database.NamedExec(`
		UPDATE settings
		SET setting_value = :setting_value,
		    description = :description,
		    updated_at = :updated_at
		WHERE id = :id AND deleted_at IS NULL
	`, entity)
	return err
}

// UpsertByKey creates or updates a setting keyed by setting_key.
func (r *Repository) UpsertByKey(key, value, description string) error {
	now := time.Now().UTC()
	_, err := r.database.Exec(`
		INSERT INTO settings (setting_key, setting_value, description, created_at)
		VALUES (?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
			setting_value = VALUES(setting_value),
			description = VALUES(description),
			deleted_at = NULL,
			updated_at = ?
	`, key, value, description, now, now)
	return err
}
