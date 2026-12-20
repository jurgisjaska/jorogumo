package tool

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

const (
	KindBuiltin = "builtin"
	KindHTTP    = "http"
	KindCommand = "command"
)

type (
	// Parameter stores a typed tool input parameter in tool_parameters.
	Parameter struct {
		ID           uint64     `db:"id" json:"id"`
		ToolID       uint64     `db:"tool_id" json:"tool_id"`
		Name         string     `db:"param_name" json:"name"`
		Type         string     `db:"param_type" json:"type"`
		Description  string     `db:"description" json:"description"`
		Required     bool       `db:"is_required" json:"required"`
		DefaultValue string     `db:"default_value" json:"default_value,omitempty"`
		Order        int        `db:"param_order" json:"order"`
		CreatedAt    time.Time  `db:"created_at" json:"created_at"`
		UpdatedAt    *time.Time `db:"updated_at" json:"updated_at,omitempty"`
		DeletedAt    *time.Time `db:"deleted_at" json:"deleted_at,omitempty"`
	}

	// Header stores an HTTP header row in tool_headers for HTTP/webhook tools.
	Header struct {
		ID        uint64     `db:"id" json:"id"`
		ToolID    uint64     `db:"tool_id" json:"tool_id"`
		Name      string     `db:"header_name" json:"name"`
		Value     string     `db:"header_value" json:"value"`
		CreatedAt time.Time  `db:"created_at" json:"created_at"`
		UpdatedAt *time.Time `db:"updated_at" json:"updated_at,omitempty"`
		DeletedAt *time.Time `db:"deleted_at" json:"deleted_at,omitempty"`
	}

	// Tool represents a registered built-in or custom assistant tool and its normalized child rows.
	Tool struct {
		ID               uint64      `db:"id" json:"id"`
		Name             string      `db:"name" json:"name"`
		DisplayName      string      `db:"display_name" json:"display_name"`
		Description      string      `db:"description" json:"description"`
		Category         string      `db:"category" json:"category"`
		Kind             string      `db:"kind" json:"kind"`
		IsBuiltin        bool        `db:"is_builtin" json:"is_builtin"`
		IsEnabled        bool        `db:"is_enabled" json:"is_enabled"`
		HTTPMethod       string      `db:"http_method" json:"http_method,omitempty"`
		HTTPURL          string      `db:"http_url" json:"http_url,omitempty"`
		HTTPBodyTemplate string      `db:"http_body_template" json:"http_body_template,omitempty"`
		CommandTemplate  string      `db:"command_template" json:"command_template,omitempty"`
		TimeoutSeconds   int         `db:"timeout_seconds" json:"timeout_seconds"`
		CallCount        uint64      `db:"call_count" json:"call_count"`
		LastCalledAt     *time.Time  `db:"last_called_at" json:"last_called_at,omitempty"`
		LastError        *string     `db:"last_error" json:"last_error,omitempty"`
		CreatedAt        time.Time   `db:"created_at" json:"created_at"`
		UpdatedAt        *time.Time  `db:"updated_at" json:"updated_at,omitempty"`
		DeletedAt        *time.Time  `db:"deleted_at" json:"deleted_at,omitempty"`
		Parameters       []Parameter `db:"-" json:"parameters,omitempty"`
		Headers          []Header    `db:"-" json:"headers,omitempty"`
	}

	// Tools is a collection of Tool entities.
	Tools []Tool

	// ToolRepository defines persistence operations for Tool entities.
	ToolRepository interface {
		Find(id uint64) (*Tool, error)
		FindByName(name string) (*Tool, error)
		FindAll() (Tools, error)
		Create(entity *Tool) error
		Update(entity *Tool) error
		RecordExecution(id uint64, calledAt time.Time, errMsg string) error
		Delete(id uint64) error
	}

	// Repository manages tools, tool_parameters, and tool_headers in MariaDB.
	Repository struct {
		database *sqlx.DB
	}
)

// CreateTool creates a new Repository instance for tools.
func CreateTool(d *sqlx.DB) *Repository {
	return &Repository{database: d}
}

const toolSelectColumns = `
	id, name, display_name, description, category, kind,
	is_builtin, is_enabled, http_method, http_url, http_body_template,
	command_template, timeout_seconds, call_count, last_called_at, last_error,
	created_at, updated_at, deleted_at
`

// Find fetches a single non-deleted Tool by ID along with its parameters and headers.
func (r *Repository) Find(id uint64) (*Tool, error) {
	var item Tool
	err := r.database.Get(&item, `SELECT `+toolSelectColumns+` FROM tools WHERE id = ? AND deleted_at IS NULL`, id)
	if err != nil {
		return nil, err
	}
	items := Tools{item}
	if err := r.hydrateChildren(items); err != nil {
		return nil, err
	}
	return &items[0], nil
}

// FindByName fetches a single non-deleted Tool by unique name.
func (r *Repository) FindByName(name string) (*Tool, error) {
	var item Tool
	err := r.database.Get(&item, `SELECT `+toolSelectColumns+` FROM tools WHERE name = ? AND deleted_at IS NULL`, name)
	if err != nil {
		return nil, err
	}
	items := Tools{item}
	if err := r.hydrateChildren(items); err != nil {
		return nil, err
	}
	return &items[0], nil
}

// FindAll fetches all non-deleted Tools ordered with built-ins first, then alphabetically.
func (r *Repository) FindAll() (Tools, error) {
	var items Tools
	err := r.database.Select(&items, `
		SELECT `+toolSelectColumns+`
		FROM tools
		WHERE deleted_at IS NULL
		ORDER BY is_builtin DESC, name ASC
	`)
	if err != nil {
		return nil, err
	}
	if err := r.hydrateChildren(items); err != nil {
		return nil, err
	}
	return items, nil
}

// Create persists a new Tool and its parameters and headers transactionally.
func (r *Repository) Create(entity *Tool) error {
	if entity.CreatedAt.IsZero() {
		entity.CreatedAt = time.Now().UTC()
	}
	if entity.TimeoutSeconds <= 0 {
		entity.TimeoutSeconds = 10
	}

	tx, err := r.database.Beginx()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var res sql.Result
	if entity.ID > 0 {
		res, err = tx.NamedExec(`
			INSERT INTO tools (
				id, name, display_name, description, category, kind,
				is_builtin, is_enabled, http_method, http_url, http_body_template,
				command_template, timeout_seconds, call_count, last_called_at, last_error, created_at
			) VALUES (
				:id, :name, :display_name, :description, :category, :kind,
				:is_builtin, :is_enabled, :http_method, :http_url, :http_body_template,
				:command_template, :timeout_seconds, :call_count, :last_called_at, :last_error, :created_at
			)
		`, entity)
	} else {
		res, err = tx.NamedExec(`
			INSERT INTO tools (
				name, display_name, description, category, kind,
				is_builtin, is_enabled, http_method, http_url, http_body_template,
				command_template, timeout_seconds, call_count, last_called_at, last_error, created_at
			) VALUES (
				:name, :display_name, :description, :category, :kind,
				:is_builtin, :is_enabled, :http_method, :http_url, :http_body_template,
				:command_template, :timeout_seconds, :call_count, :last_called_at, :last_error, :created_at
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

	if err := replaceChildrenTx(tx, entity); err != nil {
		return err
	}

	return tx.Commit()
}

// Update persists changes to an existing Tool and its parameters and headers transactionally.
// If no matching row exists yet, it inserts the tool so updates are never silently lost.
func (r *Repository) Update(entity *Tool) error {
	now := time.Now().UTC()
	entity.UpdatedAt = &now
	if entity.TimeoutSeconds <= 0 {
		entity.TimeoutSeconds = 10
	}

	tx, err := r.database.Beginx()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.NamedExec(`
		UPDATE tools
		SET name = :name,
		    display_name = :display_name,
		    description = :description,
		    category = :category,
		    kind = :kind,
		    is_enabled = :is_enabled,
		    http_method = :http_method,
		    http_url = :http_url,
		    http_body_template = :http_body_template,
		    command_template = :command_template,
		    timeout_seconds = :timeout_seconds,
		    updated_at = :updated_at
		WHERE id = :id AND deleted_at IS NULL
	`, entity)
	if err != nil {
		return err
	}
	if rows, rowsErr := res.RowsAffected(); rowsErr == nil && rows == 0 {
		var exists int
		if checkErr := tx.Get(&exists, `SELECT COUNT(1) FROM tools WHERE id = ? AND deleted_at IS NULL`, entity.ID); checkErr != nil || exists == 0 {
			_ = tx.Rollback()
			return r.Create(entity)
		}
	}

	if err := replaceChildrenTx(tx, entity); err != nil {
		return err
	}

	return tx.Commit()
}

// RecordExecution increments call_count and updates last_called_at / last_error for a tool.
func (r *Repository) RecordExecution(id uint64, calledAt time.Time, errMsg string) error {
	if calledAt.IsZero() {
		calledAt = time.Now().UTC()
	}
	var errPtr *string
	if strings.TrimSpace(errMsg) != "" {
		clean := strings.TrimSpace(errMsg)
		errPtr = &clean
	}
	_, err := r.database.Exec(`
		UPDATE tools
		SET call_count = call_count + 1,
		    last_called_at = ?,
		    last_error = ?,
		    updated_at = ?
		WHERE id = ? AND deleted_at IS NULL
	`, calledAt, errPtr, calledAt, id)
	return err
}

// Delete soft-deletes a non-builtin tool and frees its name for reuse.
func (r *Repository) Delete(id uint64) error {
	now := time.Now().UTC()
	suffix := fmt.Sprintf("-deleted-%d", id)
	_, err := r.database.Exec(`
		UPDATE tools
		SET is_enabled = 0,
		    name = CONCAT(LEFT(name, 100), ?),
		    deleted_at = ?,
		    updated_at = ?
		WHERE id = ? AND deleted_at IS NULL
	`, suffix, now, now, id)
	return err
}

func (r *Repository) hydrateChildren(items Tools) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]uint64, 0, len(items))
	for _, t := range items {
		ids = append(ids, t.ID)
	}

	paramQuery, paramArgs, err := sqlx.In(`
		SELECT id, tool_id, param_name, param_type, description, is_required, default_value, param_order, created_at, updated_at, deleted_at
		FROM tool_parameters
		WHERE tool_id IN (?) AND deleted_at IS NULL
		ORDER BY param_order ASC, param_name ASC
	`, ids)
	if err != nil {
		return err
	}
	var params []Parameter
	if err := r.database.Select(&params, r.database.Rebind(paramQuery), paramArgs...); err != nil {
		return err
	}
	paramsByTool := make(map[uint64][]Parameter)
	for _, p := range params {
		paramsByTool[p.ToolID] = append(paramsByTool[p.ToolID], p)
	}

	headerQuery, headerArgs, err := sqlx.In(`
		SELECT id, tool_id, header_name, header_value, created_at, updated_at, deleted_at
		FROM tool_headers
		WHERE tool_id IN (?) AND deleted_at IS NULL
		ORDER BY header_name ASC
	`, ids)
	if err != nil {
		return err
	}
	var headers []Header
	if err := r.database.Select(&headers, r.database.Rebind(headerQuery), headerArgs...); err != nil {
		return err
	}
	headersByTool := make(map[uint64][]Header)
	for _, h := range headers {
		headersByTool[h.ToolID] = append(headersByTool[h.ToolID], h)
	}

	for i := range items {
		if ps := paramsByTool[items[i].ID]; len(ps) > 0 {
			items[i].Parameters = ps
		}
		if hs := headersByTool[items[i].ID]; len(hs) > 0 {
			items[i].Headers = hs
		}
	}
	return nil
}

func replaceChildrenTx(tx *sqlx.Tx, entity *Tool) error {
	now := time.Now().UTC()

	if _, err := tx.Exec(`DELETE FROM tool_parameters WHERE tool_id = ?`, entity.ID); err != nil {
		return err
	}
	for idx, p := range entity.Parameters {
		name := strings.TrimSpace(p.Name)
		if name == "" {
			continue
		}
		paramType := strings.TrimSpace(p.Type)
		if paramType == "" {
			paramType = "string"
		}
		_, err := tx.Exec(`
			INSERT INTO tool_parameters (tool_id, param_name, param_type, description, is_required, default_value, param_order, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		`, entity.ID, name, paramType, strings.TrimSpace(p.Description), p.Required, p.DefaultValue, idx, now)
		if err != nil {
			return err
		}
	}

	if _, err := tx.Exec(`DELETE FROM tool_headers WHERE tool_id = ?`, entity.ID); err != nil {
		return err
	}
	for _, h := range entity.Headers {
		name := strings.TrimSpace(h.Name)
		if name == "" {
			continue
		}
		_, err := tx.Exec(`
			INSERT INTO tool_headers (tool_id, header_name, header_value, created_at)
			VALUES (?, ?, ?, ?)
		`, entity.ID, name, h.Value, now)
		if err != nil {
			return err
		}
	}
	return nil
}
