package command

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

const (
	ActionStopConversation = "stop_conversation"
	ActionPlayDemo         = "play_demo"
	ActionSwitchCharacter  = "switch_character"
	ActionSpeak            = "speak"
	ActionSetExpression    = "set_expression"
	ActionRunTool          = "run_tool"

	MatchExact    = "exact"
	MatchPrefix   = "prefix"
	MatchContains = "contains"
)

type (
	// Phrase represents a single trigger phrase row in command_phrases.
	Phrase struct {
		ID        uint64     `db:"id" json:"id"`
		CommandID uint64     `db:"command_id" json:"command_id"`
		Phrase    string     `db:"phrase" json:"phrase"`
		MatchMode string     `db:"match_mode" json:"match_mode"`
		Order     int        `db:"phrase_order" json:"order"`
		CreatedAt time.Time  `db:"created_at" json:"created_at"`
		UpdatedAt *time.Time `db:"updated_at" json:"updated_at,omitempty"`
		DeletedAt *time.Time `db:"deleted_at" json:"deleted_at,omitempty"`
	}

	// Command represents an instant pre-LLM voice/text command and its trigger phrases.
	Command struct {
		ID               uint64     `db:"id" json:"id"`
		Name             string     `db:"name" json:"name"`
		DisplayName      string     `db:"display_name" json:"display_name"`
		Description      string     `db:"description" json:"description"`
		ActionType       string     `db:"action_type" json:"action_type"`
		IsBuiltin        bool       `db:"is_builtin" json:"is_builtin"`
		IsEnabled        bool       `db:"is_enabled" json:"is_enabled"`
		ReplyTemplate    string     `db:"reply_template" json:"reply_template,omitempty"`
		TargetExpression string     `db:"target_expression" json:"target_expression,omitempty"`
		TargetToolName   string     `db:"target_tool_name" json:"target_tool_name,omitempty"`
		MatchCount       uint64     `db:"match_count" json:"match_count"`
		LastMatchedAt    *time.Time `db:"last_matched_at" json:"last_matched_at,omitempty"`
		CreatedAt        time.Time  `db:"created_at" json:"created_at"`
		UpdatedAt        *time.Time `db:"updated_at" json:"updated_at,omitempty"`
		DeletedAt        *time.Time `db:"deleted_at" json:"deleted_at,omitempty"`
		Phrases          []Phrase   `db:"-" json:"phrases,omitempty"`
	}

	// Commands is a collection of Command entities.
	Commands []Command

	// CommandRepository defines persistence operations for Command entities.
	CommandRepository interface {
		Find(id uint64) (*Command, error)
		FindByName(name string) (*Command, error)
		FindAll() (Commands, error)
		Create(entity *Command) error
		Update(entity *Command) error
		RecordMatch(id uint64, matchedAt time.Time) error
		Delete(id uint64) error
	}

	// Repository manages commands and command_phrases in MariaDB.
	Repository struct {
		database *sqlx.DB
	}
)

// CreateCommand creates a new Repository instance for commands.
func CreateCommand(d *sqlx.DB) *Repository {
	return &Repository{database: d}
}

const commandSelectColumns = `
	id, name, display_name, description, action_type,
	is_builtin, is_enabled, reply_template, target_expression, target_tool_name,
	match_count, last_matched_at, created_at, updated_at, deleted_at
`

// Find fetches a single non-deleted Command by ID along with its trigger phrases.
func (r *Repository) Find(id uint64) (*Command, error) {
	var item Command
	err := r.database.Get(&item, `SELECT `+commandSelectColumns+` FROM commands WHERE id = ? AND deleted_at IS NULL`, id)
	if err != nil {
		return nil, err
	}
	items := Commands{item}
	if err := r.hydratePhrases(items); err != nil {
		return nil, err
	}
	return &items[0], nil
}

// FindByName fetches a single non-deleted Command by unique name.
func (r *Repository) FindByName(name string) (*Command, error) {
	var item Command
	err := r.database.Get(&item, `SELECT `+commandSelectColumns+` FROM commands WHERE name = ? AND deleted_at IS NULL`, name)
	if err != nil {
		return nil, err
	}
	items := Commands{item}
	if err := r.hydratePhrases(items); err != nil {
		return nil, err
	}
	return &items[0], nil
}

// FindAll fetches all non-deleted Commands ordered with built-ins first, then alphabetically.
func (r *Repository) FindAll() (Commands, error) {
	var items Commands
	err := r.database.Select(&items, `
		SELECT `+commandSelectColumns+`
		FROM commands
		WHERE deleted_at IS NULL
		ORDER BY is_builtin DESC, name ASC
	`)
	if err != nil {
		return nil, err
	}
	if err := r.hydratePhrases(items); err != nil {
		return nil, err
	}
	return items, nil
}

// Create persists a new Command and its trigger phrases transactionally.
func (r *Repository) Create(entity *Command) error {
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
			INSERT INTO commands (
				id, name, display_name, description, action_type,
				is_builtin, is_enabled, reply_template, target_expression, target_tool_name,
				match_count, last_matched_at, created_at
			) VALUES (
				:id, :name, :display_name, :description, :action_type,
				:is_builtin, :is_enabled, :reply_template, :target_expression, :target_tool_name,
				:match_count, :last_matched_at, :created_at
			)
		`, entity)
	} else {
		res, err = tx.NamedExec(`
			INSERT INTO commands (
				name, display_name, description, action_type,
				is_builtin, is_enabled, reply_template, target_expression, target_tool_name,
				match_count, last_matched_at, created_at
			) VALUES (
				:name, :display_name, :description, :action_type,
				:is_builtin, :is_enabled, :reply_template, :target_expression, :target_tool_name,
				:match_count, :last_matched_at, :created_at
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

	if err := replacePhrasesTx(tx, entity); err != nil {
		return err
	}
	return tx.Commit()
}

// Update persists changes to an existing Command and its trigger phrases transactionally.
func (r *Repository) Update(entity *Command) error {
	now := time.Now().UTC()
	entity.UpdatedAt = &now

	tx, err := r.database.Beginx()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.NamedExec(`
		UPDATE commands
		SET name = :name,
		    display_name = :display_name,
		    description = :description,
		    action_type = :action_type,
		    is_enabled = :is_enabled,
		    reply_template = :reply_template,
		    target_expression = :target_expression,
		    target_tool_name = :target_tool_name,
		    updated_at = :updated_at
		WHERE id = :id AND deleted_at IS NULL
	`, entity)
	if err != nil {
		return err
	}
	if rows, rowsErr := res.RowsAffected(); rowsErr == nil && rows == 0 {
		var exists int
		if checkErr := tx.Get(&exists, `SELECT COUNT(1) FROM commands WHERE id = ? AND deleted_at IS NULL`, entity.ID); checkErr != nil || exists == 0 {
			_ = tx.Rollback()
			return r.Create(entity)
		}
	}

	if err := replacePhrasesTx(tx, entity); err != nil {
		return err
	}
	return tx.Commit()
}

// RecordMatch increments match_count and updates last_matched_at for a matched command.
func (r *Repository) RecordMatch(id uint64, matchedAt time.Time) error {
	if matchedAt.IsZero() {
		matchedAt = time.Now().UTC()
	}
	_, err := r.database.Exec(`
		UPDATE commands
		SET match_count = match_count + 1,
		    last_matched_at = ?,
		    updated_at = ?
		WHERE id = ? AND deleted_at IS NULL
	`, matchedAt, matchedAt, id)
	return err
}

// Delete soft-deletes a non-builtin command and frees its unique name.
func (r *Repository) Delete(id uint64) error {
	now := time.Now().UTC()
	suffix := fmt.Sprintf("-deleted-%d", id)
	_, err := r.database.Exec(`
		UPDATE commands
		SET is_enabled = 0,
		    name = CONCAT(LEFT(name, 100), ?),
		    deleted_at = ?,
		    updated_at = ?
		WHERE id = ? AND deleted_at IS NULL
	`, suffix, now, now, id)
	return err
}

func (r *Repository) hydratePhrases(items Commands) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]uint64, 0, len(items))
	for _, c := range items {
		ids = append(ids, c.ID)
	}

	query, args, err := sqlx.In(`
		SELECT id, command_id, phrase, match_mode, phrase_order, created_at, updated_at, deleted_at
		FROM command_phrases
		WHERE command_id IN (?) AND deleted_at IS NULL
		ORDER BY phrase_order ASC, phrase ASC
	`, ids)
	if err != nil {
		return err
	}
	var phrases []Phrase
	if err := r.database.Select(&phrases, r.database.Rebind(query), args...); err != nil {
		return err
	}
	byCmd := make(map[uint64][]Phrase)
	for _, p := range phrases {
		byCmd[p.CommandID] = append(byCmd[p.CommandID], p)
	}
	for i := range items {
		if ps := byCmd[items[i].ID]; len(ps) > 0 {
			items[i].Phrases = ps
		}
	}
	return nil
}

func replacePhrasesTx(tx *sqlx.Tx, entity *Command) error {
	now := time.Now().UTC()

	if _, err := tx.Exec(`DELETE FROM command_phrases WHERE command_id = ?`, entity.ID); err != nil {
		return err
	}
	for idx, p := range entity.Phrases {
		clean := strings.TrimSpace(p.Phrase)
		if clean == "" {
			continue
		}
		mode := strings.ToLower(strings.TrimSpace(p.MatchMode))
		if mode == "" {
			mode = MatchExact
		}
		_, err := tx.Exec(`
			INSERT INTO command_phrases (command_id, phrase, match_mode, phrase_order, created_at)
			VALUES (?, ?, ?, ?, ?)
		`, entity.ID, clean, mode, idx, now)
		if err != nil {
			return err
		}
	}
	return nil
}
