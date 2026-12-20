package household

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

type (
	// VoiceSample stores an enrolled reference audio clip and speaker embedding in household_voice_samples.
	VoiceSample struct {
		ID            uint64     `db:"id" json:"id"`
		MemberID      uint64     `db:"member_id" json:"member_id"`
		Filename      string     `db:"filename" json:"filename"`
		DurationSec   float64    `db:"duration_sec" json:"duration_sec"`
		Engine        string     `db:"engine" json:"engine"`
		EmbeddingJSON *string    `db:"embedding_json" json:"embedding_json,omitempty"`
		CreatedAt     time.Time  `db:"created_at" json:"created_at"`
		UpdatedAt     *time.Time `db:"updated_at" json:"updated_at,omitempty"`
		DeletedAt     *time.Time `db:"deleted_at" json:"deleted_at,omitempty"`
	}

	// Member represents a persisted family/household profile and its enrolled voice samples.
	Member struct {
		ID             uint64        `db:"id" json:"id"`
		Slug           string        `db:"slug" json:"slug"`
		Name           string        `db:"name" json:"name"`
		Role           string        `db:"role" json:"role"`
		Pronunciation  string        `db:"pronunciation" json:"pronunciation,omitempty"`
		TTSPhonetic    string        `db:"tts_phonetic" json:"tts_phonetic,omitempty"`
		TTSFormsJSON   string        `db:"tts_forms_json" json:"tts_forms_json,omitempty"`
		STTAliasesJSON string        `db:"stt_aliases_json" json:"stt_aliases_json,omitempty"`
		MovieNotes     string        `db:"movie_notes" json:"movie_notes,omitempty"`
		SpeakerEngine  string        `db:"speaker_engine" json:"speaker_engine,omitempty"`
		CentroidJSON   *string       `db:"centroid_json" json:"centroid_json,omitempty"`
		Order          int           `db:"member_order" json:"order"`
		CreatedAt      time.Time     `db:"created_at" json:"created_at"`
		UpdatedAt      *time.Time    `db:"updated_at" json:"updated_at,omitempty"`
		DeletedAt      *time.Time    `db:"deleted_at" json:"deleted_at,omitempty"`
		Samples        []VoiceSample `db:"-" json:"samples,omitempty"`
	}

	// Members is a collection of Member entities.
	Members []Member

	// HouseholdRepository defines persistence operations for household members and voice samples.
	HouseholdRepository interface {
		EnsureSchema() error
		Find(id uint64) (*Member, error)
		FindBySlug(slug string) (*Member, error)
		FindAll() (Members, error)
		Save(entity *Member) error
		Create(entity *Member) error
		Update(entity *Member) error
		Delete(id uint64) error
	}

	// Repository manages household_members and household_voice_samples in MariaDB.
	Repository struct {
		database *sqlx.DB
	}
)

// CreateHousehold creates a new Repository instance for household members.
func CreateHousehold(d *sqlx.DB) *Repository {
	return &Repository{database: d}
}

const memberSelectColumns = `
	id, slug, name, role, pronunciation, tts_phonetic,
	tts_forms_json, stt_aliases_json, movie_notes,
	speaker_engine, centroid_json, member_order,
	created_at, updated_at, deleted_at
`

// EnsureSchema creates household_members and household_voice_samples tables if they do not exist yet.
func (r *Repository) EnsureSchema() error {
	if _, err := r.database.Exec(`
		CREATE TABLE IF NOT EXISTS household_members
		(
			id               INT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
			slug             VARCHAR(128) NOT NULL,
			name             VARCHAR(128) NOT NULL,
			role             VARCHAR(255) NOT NULL DEFAULT '',
			pronunciation    VARCHAR(128) NOT NULL DEFAULT '',
			tts_phonetic     VARCHAR(128) NOT NULL DEFAULT '',
			tts_forms_json   LONGTEXT     NOT NULL DEFAULT '{}',
			stt_aliases_json TEXT         NOT NULL DEFAULT '[]',
			movie_notes      TEXT         NOT NULL DEFAULT '',
			speaker_engine   VARCHAR(64)  NOT NULL DEFAULT '',
			centroid_json    LONGTEXT     NULL,
			member_order     INT          NOT NULL DEFAULT 0,
			created_at       TIMESTAMP    NOT NULL,
			updated_at       TIMESTAMP    NULL ON UPDATE CURRENT_TIMESTAMP(),
			deleted_at       TIMESTAMP    NULL,
			CONSTRAINT household_members_slug_uindex
				UNIQUE (slug)
		)
	`); err != nil {
		return err
	}

	_, err := r.database.Exec(`
		CREATE TABLE IF NOT EXISTS household_voice_samples
		(
			id             INT UNSIGNED  NOT NULL AUTO_INCREMENT PRIMARY KEY,
			member_id      INT UNSIGNED  NOT NULL,
			filename       VARCHAR(255)  NOT NULL,
			duration_sec   DECIMAL(8, 3) NOT NULL DEFAULT 0.000,
			engine         VARCHAR(64)   NOT NULL DEFAULT '',
			embedding_json LONGTEXT      NULL,
			created_at     TIMESTAMP     NOT NULL,
			updated_at     TIMESTAMP     NULL ON UPDATE CURRENT_TIMESTAMP(),
			deleted_at     TIMESTAMP     NULL,
			INDEX household_voice_samples_member_idx (member_id, created_at),
			CONSTRAINT household_voice_samples_member_fk
				FOREIGN KEY (member_id) REFERENCES household_members (id) ON DELETE CASCADE
		)
	`)
	return err
}

// Find fetches a single non-deleted Member by ID along with its voice samples.
func (r *Repository) Find(id uint64) (*Member, error) {
	var item Member
	err := r.database.Get(&item, `SELECT `+memberSelectColumns+` FROM household_members WHERE id = ? AND deleted_at IS NULL`, id)
	if err != nil {
		return nil, err
	}
	items := Members{item}
	if err := r.hydrateSamples(items); err != nil {
		return nil, err
	}
	return &items[0], nil
}

// FindBySlug fetches a single non-deleted Member by unique slug along with its voice samples.
func (r *Repository) FindBySlug(slug string) (*Member, error) {
	var item Member
	err := r.database.Get(&item, `SELECT `+memberSelectColumns+` FROM household_members WHERE slug = ? AND deleted_at IS NULL`, strings.TrimSpace(slug))
	if err != nil {
		return nil, err
	}
	items := Members{item}
	if err := r.hydrateSamples(items); err != nil {
		return nil, err
	}
	return &items[0], nil
}

// FindAll fetches all non-deleted household members ordered by member_order, created_at, and name.
func (r *Repository) FindAll() (Members, error) {
	var items Members
	err := r.database.Select(&items, `
		SELECT `+memberSelectColumns+`
		FROM household_members
		WHERE deleted_at IS NULL
		ORDER BY member_order ASC, created_at ASC, id ASC
	`)
	if err != nil {
		return nil, err
	}
	if err := r.hydrateSamples(items); err != nil {
		return nil, err
	}
	return items, nil
}

// Save creates or updates a Member and its voice samples.
func (r *Repository) Save(entity *Member) error {
	if entity.ID == 0 {
		return r.Create(entity)
	}
	return r.Update(entity)
}

// Create persists a new Member and its voice samples transactionally.
func (r *Repository) Create(entity *Member) error {
	if entity.CreatedAt.IsZero() {
		entity.CreatedAt = time.Now().UTC()
	}
	normalizeJSONDefaults(entity)

	tx, err := r.database.Beginx()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var res sql.Result
	if entity.ID > 0 {
		res, err = tx.NamedExec(`
			INSERT INTO household_members (
				id, slug, name, role, pronunciation, tts_phonetic,
				tts_forms_json, stt_aliases_json, movie_notes,
				speaker_engine, centroid_json, member_order, created_at
			) VALUES (
				:id, :slug, :name, :role, :pronunciation, :tts_phonetic,
				:tts_forms_json, :stt_aliases_json, :movie_notes,
				:speaker_engine, :centroid_json, :member_order, :created_at
			)
		`, entity)
	} else {
		res, err = tx.NamedExec(`
			INSERT INTO household_members (
				slug, name, role, pronunciation, tts_phonetic,
				tts_forms_json, stt_aliases_json, movie_notes,
				speaker_engine, centroid_json, member_order, created_at
			) VALUES (
				:slug, :name, :role, :pronunciation, :tts_phonetic,
				:tts_forms_json, :stt_aliases_json, :movie_notes,
				:speaker_engine, :centroid_json, :member_order, :created_at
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

	if err := replaceSamplesTx(tx, entity); err != nil {
		return err
	}

	return tx.Commit()
}

// Update persists changes to an existing Member and its voice samples transactionally.
// If no matching row exists yet, it inserts the member so updates are never silently lost.
func (r *Repository) Update(entity *Member) error {
	now := time.Now().UTC()
	entity.UpdatedAt = &now
	normalizeJSONDefaults(entity)

	tx, err := r.database.Beginx()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.NamedExec(`
		UPDATE household_members
		SET slug = :slug,
		    name = :name,
		    role = :role,
		    pronunciation = :pronunciation,
		    tts_phonetic = :tts_phonetic,
		    tts_forms_json = :tts_forms_json,
		    stt_aliases_json = :stt_aliases_json,
		    movie_notes = :movie_notes,
		    speaker_engine = :speaker_engine,
		    centroid_json = :centroid_json,
		    member_order = :member_order,
		    updated_at = :updated_at
		WHERE id = :id AND deleted_at IS NULL
	`, entity)
	if err != nil {
		return err
	}
	if rows, rowsErr := res.RowsAffected(); rowsErr == nil && rows == 0 {
		var exists int
		if checkErr := tx.Get(&exists, `SELECT COUNT(1) FROM household_members WHERE id = ? AND deleted_at IS NULL`, entity.ID); checkErr != nil || exists == 0 {
			_ = tx.Rollback()
			return r.Create(entity)
		}
	}

	if err := replaceSamplesTx(tx, entity); err != nil {
		return err
	}

	return tx.Commit()
}

// Delete soft-deletes a household member, frees its slug for reuse, and soft-deletes its voice samples.
func (r *Repository) Delete(id uint64) error {
	now := time.Now().UTC()
	suffix := fmt.Sprintf("-deleted-%d", id)

	tx, err := r.database.Beginx()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(`
		UPDATE household_voice_samples
		SET deleted_at = ?, updated_at = ?
		WHERE member_id = ? AND deleted_at IS NULL
	`, now, now, id); err != nil {
		return err
	}

	if _, err := tx.Exec(`
		UPDATE household_members
		SET slug = CONCAT(LEFT(slug, 100), ?),
		    deleted_at = ?,
		    updated_at = ?
		WHERE id = ? AND deleted_at IS NULL
	`, suffix, now, now, id); err != nil {
		return err
	}

	return tx.Commit()
}

func (r *Repository) hydrateSamples(items Members) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]uint64, 0, len(items))
	for _, m := range items {
		ids = append(ids, m.ID)
	}

	query, args, err := sqlx.In(`
		SELECT id, member_id, filename, duration_sec, engine, embedding_json, created_at, updated_at, deleted_at
		FROM household_voice_samples
		WHERE member_id IN (?) AND deleted_at IS NULL
		ORDER BY created_at ASC, id ASC
	`, ids)
	if err != nil {
		return err
	}
	var samples []VoiceSample
	if err := r.database.Select(&samples, r.database.Rebind(query), args...); err != nil {
		return err
	}
	byMember := make(map[uint64][]VoiceSample)
	for _, s := range samples {
		byMember[s.MemberID] = append(byMember[s.MemberID], s)
	}
	for i := range items {
		if list := byMember[items[i].ID]; len(list) > 0 {
			items[i].Samples = list
		}
	}
	return nil
}

func replaceSamplesTx(tx *sqlx.Tx, entity *Member) error {
	if _, err := tx.Exec(`DELETE FROM household_voice_samples WHERE member_id = ?`, entity.ID); err != nil {
		return err
	}
	now := time.Now().UTC()
	for i := range entity.Samples {
		s := &entity.Samples[i]
		filename := strings.TrimSpace(s.Filename)
		if filename == "" {
			continue
		}
		createdAt := s.CreatedAt
		if createdAt.IsZero() {
			createdAt = now
		}
		var (
			res sql.Result
			err error
		)
		if s.ID > 0 {
			res, err = tx.Exec(`
				INSERT INTO household_voice_samples (id, member_id, filename, duration_sec, engine, embedding_json, created_at)
				VALUES (?, ?, ?, ?, ?, ?, ?)
			`, s.ID, entity.ID, filename, s.DurationSec, strings.TrimSpace(s.Engine), s.EmbeddingJSON, createdAt)
		} else {
			res, err = tx.Exec(`
				INSERT INTO household_voice_samples (member_id, filename, duration_sec, engine, embedding_json, created_at)
				VALUES (?, ?, ?, ?, ?, ?)
			`, entity.ID, filename, s.DurationSec, strings.TrimSpace(s.Engine), s.EmbeddingJSON, createdAt)
		}
		if err != nil {
			return err
		}
		if s.ID == 0 {
			if id, idErr := res.LastInsertId(); idErr == nil && id > 0 {
				s.ID = uint64(id)
			}
		}
	}
	return nil
}

func normalizeJSONDefaults(entity *Member) {
	if strings.TrimSpace(entity.TTSFormsJSON) == "" {
		entity.TTSFormsJSON = "{}"
	}
	if strings.TrimSpace(entity.STTAliasesJSON) == "" {
		entity.STTAliasesJSON = "[]"
	}
}
