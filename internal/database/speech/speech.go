package speech

import (
	"database/sql"
	"slices"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

type (
	// Segment represents a single sentence/clause row in speech_segments.
	Segment struct {
		ID           uint64     `db:"id" json:"id"`
		UtteranceID  uint64     `db:"utterance_id" json:"utterance_id"`
		SegmentOrder int        `db:"segment_order" json:"segment_order"`
		Text         string     `db:"text" json:"text"`
		Expression   string     `db:"expression" json:"expression"`
		CreatedAt    time.Time  `db:"created_at" json:"created_at"`
		UpdatedAt    *time.Time `db:"updated_at" json:"updated_at,omitempty"`
		DeletedAt    *time.Time `db:"deleted_at" json:"deleted_at,omitempty"`
	}

	// Utterance represents a spoken output row in speech_utterances along with its ordered segments.
	Utterance struct {
		ID                uint64     `db:"id" json:"id"`
		SequenceNo        uint64     `db:"sequence_no" json:"sequence_no"`
		CharacterID       *uint64    `db:"character_id" json:"character_id,omitempty"`
		Text              string     `db:"text" json:"text"`
		Expression        string     `db:"expression" json:"expression"`
		Source            string     `db:"source" json:"source,omitempty"`
		DeviceLabel       string     `db:"device_label" json:"device_label,omitempty"`
		TargetDeviceLabel string     `db:"target_device_label" json:"target_device_label,omitempty"`
		Heard             string     `db:"heard" json:"heard,omitempty"`
		PromptChars       int        `db:"prompt_chars" json:"prompt_chars,omitempty"`
		Provider          string     `db:"provider" json:"provider,omitempty"`
		ModelName         string     `db:"model_name" json:"model_name,omitempty"`
		LatencyMs         int64      `db:"latency_ms" json:"latency_ms,omitempty"`
		Interrupt         bool       `db:"interrupt" json:"interrupt"`
		ExpectFollowUp    bool       `db:"expect_follow_up" json:"expect_follow_up,omitempty"`
		CreatedAt         time.Time  `db:"created_at" json:"created_at"`
		UpdatedAt         *time.Time `db:"updated_at" json:"updated_at,omitempty"`
		DeletedAt         *time.Time `db:"deleted_at" json:"deleted_at,omitempty"`
		Segments          []Segment  `db:"-" json:"segments,omitempty"`
	}

	// Utterances is a collection of Utterance entities.
	Utterances []Utterance

	// SpeechRepository defines persistence operations for spoken utterance history.
	SpeechRepository interface {
		Find(id uint64) (*Utterance, error)
		FindRecent(limit int) (Utterances, error)
		Create(entity *Utterance) error
	}

	// Repository manages speech_utterances and speech_segments in MariaDB.
	Repository struct {
		database *sqlx.DB
	}
)

// CreateSpeech creates a new Repository instance for speech_utterances.
func CreateSpeech(d *sqlx.DB) *Repository {
	return &Repository{database: d}
}

const utteranceSelectColumns = `
	id, sequence_no, character_id, text, expression,
	source, device_label, target_device_label, heard,
	prompt_chars, provider, model_name, latency_ms,
	interrupt, expect_follow_up,
	created_at, updated_at, deleted_at
`

// Find fetches a single non-deleted Utterance by ID along with its ordered segments.
func (r *Repository) Find(id uint64) (*Utterance, error) {
	var item Utterance
	err := r.database.Get(&item, `SELECT `+utteranceSelectColumns+` FROM speech_utterances WHERE id = ? AND deleted_at IS NULL`, id)
	if err != nil {
		return nil, err
	}
	items := Utterances{item}
	if err := r.hydrateSegments(items); err != nil {
		return nil, err
	}
	return &items[0], nil
}

// FindRecent fetches the most recent N non-deleted utterances in chronological (sequence_no ASC) order.
func (r *Repository) FindRecent(limit int) (Utterances, error) {
	if limit <= 0 {
		limit = 25
	}
	var items Utterances
	err := r.database.Select(&items, `
		SELECT `+utteranceSelectColumns+`
		FROM speech_utterances
		WHERE deleted_at IS NULL
		ORDER BY sequence_no DESC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	slices.Reverse(items)
	if err := r.hydrateSegments(items); err != nil {
		return nil, err
	}
	return items, nil
}

// Create persists a new Utterance and its SpeechSegments atomically in a transaction.
func (r *Repository) Create(entity *Utterance) error {
	if entity.CreatedAt.IsZero() {
		entity.CreatedAt = time.Now().UTC()
	}
	if strings.TrimSpace(entity.Expression) == "" {
		entity.Expression = "idle"
	}

	tx, err := r.database.Beginx()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var maxSeq uint64
	if err := tx.Get(&maxSeq, `SELECT COALESCE(MAX(sequence_no), 0) FROM speech_utterances`); err != nil {
		return err
	}
	if entity.SequenceNo <= maxSeq {
		entity.SequenceNo = maxSeq + 1
	}

	var res sql.Result
	if entity.ID > 0 {
		res, err = tx.NamedExec(`
			INSERT INTO speech_utterances (
				id, sequence_no, character_id, text, expression,
				source, device_label, target_device_label, heard,
				prompt_chars, provider, model_name, latency_ms,
				interrupt, expect_follow_up, created_at
			) VALUES (
				:id, :sequence_no, :character_id, :text, :expression,
				:source, :device_label, :target_device_label, :heard,
				:prompt_chars, :provider, :model_name, :latency_ms,
				:interrupt, :expect_follow_up, :created_at
			)
		`, entity)
	} else {
		res, err = tx.NamedExec(`
			INSERT INTO speech_utterances (
				sequence_no, character_id, text, expression,
				source, device_label, target_device_label, heard,
				prompt_chars, provider, model_name, latency_ms,
				interrupt, expect_follow_up, created_at
			) VALUES (
				:sequence_no, :character_id, :text, :expression,
				:source, :device_label, :target_device_label, :heard,
				:prompt_chars, :provider, :model_name, :latency_ms,
				:interrupt, :expect_follow_up, :created_at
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

	for idx, seg := range entity.Segments {
		segText := strings.TrimSpace(seg.Text)
		if segText == "" {
			continue
		}
		segExpr := strings.TrimSpace(seg.Expression)
		if segExpr == "" {
			segExpr = entity.Expression
		}
		order := seg.SegmentOrder
		if order == 0 && idx > 0 {
			order = idx
		}
		_, err := tx.Exec(`
			INSERT INTO speech_segments (utterance_id, segment_order, text, expression, created_at)
			VALUES (?, ?, ?, ?, ?)
		`, entity.ID, order, segText, segExpr, entity.CreatedAt)
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (r *Repository) hydrateSegments(items Utterances) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]uint64, 0, len(items))
	for _, u := range items {
		ids = append(ids, u.ID)
	}
	query, args, err := sqlx.In(`
		SELECT id, utterance_id, segment_order, text, expression, created_at, updated_at, deleted_at
		FROM speech_segments
		WHERE utterance_id IN (?) AND deleted_at IS NULL
		ORDER BY segment_order ASC, created_at ASC
	`, ids)
	if err != nil {
		return err
	}
	query = r.database.Rebind(query)

	var segments []Segment
	if err := r.database.Select(&segments, query, args...); err != nil {
		return err
	}
	byUtterance := make(map[uint64][]Segment, len(segments))
	for _, s := range segments {
		byUtterance[s.UtteranceID] = append(byUtterance[s.UtteranceID], s)
	}
	for i := range items {
		if segs := byUtterance[items[i].ID]; len(segs) > 0 {
			items[i].Segments = segs
		}
	}
	return nil
}
