package character

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

type (
	// Voice stores normalized voice synthesis, cloning, and audio FX columns from character_voices.
	Voice struct {
		ID              uint64     `db:"id" json:"id"`
		CharacterID     uint64     `db:"character_id" json:"character_id"`
		Enabled         bool       `db:"enabled" json:"enabled"`
		Engine          string     `db:"engine" json:"engine"`
		TTSVoice        string     `db:"tts_voice" json:"tts_voice"`
		RefAudio        string     `db:"ref_audio" json:"ref_audio"`
		RefText         string     `db:"ref_text" json:"ref_text"`
		Rate            float64    `db:"rate" json:"rate"`
		Pitch           float64    `db:"pitch" json:"pitch"`
		Lang            string     `db:"lang" json:"lang"`
		DeviceVoice     string     `db:"device_voice" json:"device_voice"`
		FXPreset        string     `db:"fx_preset" json:"fx_preset"`
		FXMusicalChords bool       `db:"fx_musical_chords" json:"fx_musical_chords"`
		FXChordVolume   float64    `db:"fx_chord_volume" json:"fx_chord_volume"`
		FXMetallic      float64    `db:"fx_metallic" json:"fx_metallic"`
		FXRadioFilter   float64    `db:"fx_radio_filter" json:"fx_radio_filter"`
		FXReverb        float64    `db:"fx_reverb" json:"fx_reverb"`
		FXPitchShift    float64    `db:"fx_pitch_shift" json:"fx_pitch_shift"`
		CreatedAt       time.Time  `db:"created_at" json:"created_at"`
		UpdatedAt       *time.Time `db:"updated_at" json:"updated_at,omitempty"`
		DeletedAt       *time.Time `db:"deleted_at" json:"deleted_at,omitempty"`
	}

	// Emotion stores normalized emotion engine settings from character_emotions.
	Emotion struct {
		ID               uint64     `db:"id" json:"id"`
		CharacterID      uint64     `db:"character_id" json:"character_id"`
		Enabled          bool       `db:"enabled" json:"enabled"`
		Expressiveness   float64    `db:"expressiveness" json:"expressiveness"`
		NeutralToDefault bool       `db:"neutral_to_default" json:"neutral_to_default"`
		ModulateVoice    bool       `db:"modulate_voice" json:"modulate_voice"`
		CreatedAt        time.Time  `db:"created_at" json:"created_at"`
		UpdatedAt        *time.Time `db:"updated_at" json:"updated_at,omitempty"`
		DeletedAt        *time.Time `db:"deleted_at" json:"deleted_at,omitempty"`
	}

	// EmotionRemap maps a detected expression to a character-specific target expression in character_emotion_remaps.
	EmotionRemap struct {
		ID               uint64     `db:"id" json:"id"`
		CharacterID      uint64     `db:"character_id" json:"character_id"`
		SourceExpression string     `db:"source_expression" json:"source_expression"`
		TargetExpression string     `db:"target_expression" json:"target_expression"`
		CreatedAt        time.Time  `db:"created_at" json:"created_at"`
		UpdatedAt        *time.Time `db:"updated_at" json:"updated_at,omitempty"`
		DeletedAt        *time.Time `db:"deleted_at" json:"deleted_at,omitempty"`
	}

	// Character represents an AI assistant persona configuration and its related voice/emotion rows.
	Character struct {
		ID                 uint64         `db:"id" json:"id"`
		Name               string         `db:"name" json:"name"`
		Slug               string         `db:"slug" json:"slug"`
		PersonaDescription string         `db:"persona_description" json:"persona_description"`
		SystemPrompt       string         `db:"system_prompt" json:"system_prompt"`
		ModelProvider      string         `db:"model_provider" json:"model_provider"`
		ModelName          string         `db:"model_name" json:"model_name"`
		Temperature        float64        `db:"temperature" json:"temperature"`
		DefaultExpression  string         `db:"default_expression" json:"default_expression"`
		IsActive           bool           `db:"is_active" json:"is_active"`
		CreatedAt          time.Time      `db:"created_at" json:"created_at"`
		UpdatedAt          *time.Time     `db:"updated_at" json:"updated_at,omitempty"`
		DeletedAt          *time.Time     `db:"deleted_at" json:"deleted_at,omitempty"`
		Voice              *Voice         `db:"-" json:"voice,omitempty"`
		Emotion            *Emotion       `db:"-" json:"emotion,omitempty"`
		EmotionRemaps      []EmotionRemap `db:"-" json:"emotion_remaps,omitempty"`
	}

	// Characters is a collection of Character entities.
	Characters []Character

	// CharacterRepository defines persistence operations for Character entities.
	CharacterRepository interface {
		Find(id uint64) (*Character, error)
		FindBySlug(slug string) (*Character, error)
		FindActive() (*Character, error)
		FindAll() (Characters, error)
		Create(entity *Character) error
		Update(entity *Character) error
		SetActive(id uint64) error
		Delete(id uint64) error
	}

	// Repository manages Character data and its normalized child tables in MariaDB.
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
	model_provider, model_name, temperature, default_expression, is_active,
	created_at, updated_at, deleted_at
`

// Find fetches a single non-deleted Character by ID along with its voice and emotion settings.
func (r *Repository) Find(id uint64) (*Character, error) {
	var c Character
	err := r.database.Get(&c, `SELECT `+characterSelectColumns+` FROM characters WHERE id = ? AND deleted_at IS NULL`, id)
	if err != nil {
		return nil, err
	}
	if err := r.hydrateOne(&c); err != nil {
		return nil, err
	}
	return &c, nil
}

// FindBySlug fetches a single non-deleted Character by slug along with its voice and emotion settings.
func (r *Repository) FindBySlug(slug string) (*Character, error) {
	var c Character
	err := r.database.Get(&c, `SELECT `+characterSelectColumns+` FROM characters WHERE slug = ? AND deleted_at IS NULL`, slug)
	if err != nil {
		return nil, err
	}
	if err := r.hydrateOne(&c); err != nil {
		return nil, err
	}
	return &c, nil
}

// FindActive fetches the currently active Character profile along with its voice and emotion settings.
func (r *Repository) FindActive() (*Character, error) {
	var c Character
	err := r.database.Get(&c, `SELECT `+characterSelectColumns+` FROM characters WHERE is_active = 1 AND deleted_at IS NULL LIMIT 1`)
	if err != nil {
		return nil, err
	}
	if err := r.hydrateOne(&c); err != nil {
		return nil, err
	}
	return &c, nil
}

// FindAll fetches all non-deleted Character profiles ordered by creation time with voice and emotion settings hydrated.
func (r *Repository) FindAll() (Characters, error) {
	var items Characters
	err := r.database.Select(&items, `SELECT `+characterSelectColumns+` FROM characters WHERE deleted_at IS NULL ORDER BY created_at ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return items, nil
	}

	var voices []Voice
	if err := r.database.Select(&voices, `SELECT * FROM character_voices WHERE deleted_at IS NULL`); err != nil {
		return nil, err
	}
	voiceByChar := make(map[uint64]Voice, len(voices))
	for _, v := range voices {
		voiceByChar[v.CharacterID] = v
	}

	var emotions []Emotion
	if err := r.database.Select(&emotions, `SELECT * FROM character_emotions WHERE deleted_at IS NULL`); err != nil {
		return nil, err
	}
	emotionByChar := make(map[uint64]Emotion, len(emotions))
	for _, e := range emotions {
		emotionByChar[e.CharacterID] = e
	}

	var remaps []EmotionRemap
	if err := r.database.Select(&remaps, `SELECT * FROM character_emotion_remaps WHERE deleted_at IS NULL ORDER BY source_expression ASC`); err != nil {
		return nil, err
	}
	remapsByChar := make(map[uint64][]EmotionRemap)
	for _, rm := range remaps {
		remapsByChar[rm.CharacterID] = append(remapsByChar[rm.CharacterID], rm)
	}

	for i := range items {
		if v, ok := voiceByChar[items[i].ID]; ok {
			vc := v
			items[i].Voice = &vc
		}
		if e, ok := emotionByChar[items[i].ID]; ok {
			ec := e
			items[i].Emotion = &ec
		}
		if rms, ok := remapsByChar[items[i].ID]; ok {
			items[i].EmotionRemaps = rms
		}
	}

	return items, nil
}

// Create persists a new Character and its voice, emotion, and emotion remap rows in a transaction.
func (r *Repository) Create(entity *Character) error {
	if entity.CreatedAt.IsZero() {
		entity.CreatedAt = time.Now().UTC()
	}
	if strings.TrimSpace(entity.DefaultExpression) == "" {
		entity.DefaultExpression = "idle"
	}

	tx, err := r.database.Beginx()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var res sql.Result
	if entity.ID > 0 {
		res, err = tx.NamedExec(`
			INSERT INTO characters (
				id, name, slug, persona_description, system_prompt,
				model_provider, model_name, temperature, default_expression, is_active, created_at
			) VALUES (
				:id, :name, :slug, :persona_description, :system_prompt,
				:model_provider, :model_name, :temperature, :default_expression, :is_active, :created_at
			)
		`, entity)
	} else {
		res, err = tx.NamedExec(`
			INSERT INTO characters (
				name, slug, persona_description, system_prompt,
				model_provider, model_name, temperature, default_expression, is_active, created_at
			) VALUES (
				:name, :slug, :persona_description, :system_prompt,
				:model_provider, :model_name, :temperature, :default_expression, :is_active, :created_at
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

	if err := upsertChildTablesTx(tx, entity); err != nil {
		return err
	}

	return tx.Commit()
}

// Update persists changes to an existing Character and its voice, emotion, and emotion remap rows in a transaction.
// If no matching non-deleted row exists yet, it creates the character so updates are never silently lost.
func (r *Repository) Update(entity *Character) error {
	now := time.Now().UTC()
	entity.UpdatedAt = &now
	if strings.TrimSpace(entity.DefaultExpression) == "" {
		entity.DefaultExpression = "idle"
	}

	tx, err := r.database.Beginx()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.NamedExec(`
		UPDATE characters
		SET name = :name,
		    slug = :slug,
		    persona_description = :persona_description,
		    system_prompt = :system_prompt,
		    model_provider = :model_provider,
		    model_name = :model_name,
		    temperature = :temperature,
		    default_expression = :default_expression,
		    is_active = :is_active,
		    updated_at = :updated_at
		WHERE id = :id AND deleted_at IS NULL
	`, entity)
	if err != nil {
		return err
	}
	if rows, rowsErr := res.RowsAffected(); rowsErr == nil && rows == 0 {
		var exists int
		if checkErr := tx.Get(&exists, `SELECT COUNT(1) FROM characters WHERE id = ? AND deleted_at IS NULL`, entity.ID); checkErr != nil || exists == 0 {
			_ = tx.Rollback()
			return r.Create(entity)
		}
	}

	if err := upsertChildTablesTx(tx, entity); err != nil {
		return err
	}

	return tx.Commit()
}

// SetActive marks the given character as active and deactivates all other non-deleted characters.
func (r *Repository) SetActive(id uint64) error {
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
func (r *Repository) Delete(id uint64) error {
	now := time.Now().UTC()
	suffix := fmt.Sprintf("-deleted-%d", id)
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

func (r *Repository) hydrateOne(c *Character) error {
	var voice Voice
	if err := r.database.Get(&voice, `SELECT * FROM character_voices WHERE character_id = ? AND deleted_at IS NULL`, c.ID); err == nil {
		c.Voice = &voice
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	var em Emotion
	if err := r.database.Get(&em, `SELECT * FROM character_emotions WHERE character_id = ? AND deleted_at IS NULL`, c.ID); err == nil {
		c.Emotion = &em
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	var remaps []EmotionRemap
	if err := r.database.Select(&remaps, `SELECT * FROM character_emotion_remaps WHERE character_id = ? AND deleted_at IS NULL ORDER BY source_expression ASC`, c.ID); err != nil {
		return err
	}
	c.EmotionRemaps = remaps
	return nil
}

func upsertChildTablesTx(tx *sqlx.Tx, entity *Character) error {
	now := time.Now().UTC()

	if entity.Voice != nil {
		v := *entity.Voice
		v.CharacterID = entity.ID
		if v.CreatedAt.IsZero() {
			v.CreatedAt = now
		}
		v.UpdatedAt = &now

		_, err := tx.NamedExec(`
			INSERT INTO character_voices (
				character_id, enabled, engine, tts_voice, ref_audio, ref_text,
				rate, pitch, lang, device_voice,
				fx_preset, fx_musical_chords, fx_chord_volume, fx_metallic, fx_radio_filter, fx_reverb, fx_pitch_shift,
				created_at, updated_at
			) VALUES (
				:character_id, :enabled, :engine, :tts_voice, :ref_audio, :ref_text,
				:rate, :pitch, :lang, :device_voice,
				:fx_preset, :fx_musical_chords, :fx_chord_volume, :fx_metallic, :fx_radio_filter, :fx_reverb, :fx_pitch_shift,
				:created_at, :updated_at
			)
			ON DUPLICATE KEY UPDATE
				enabled = VALUES(enabled),
				engine = VALUES(engine),
				tts_voice = VALUES(tts_voice),
				ref_audio = VALUES(ref_audio),
				ref_text = VALUES(ref_text),
				rate = VALUES(rate),
				pitch = VALUES(pitch),
				lang = VALUES(lang),
				device_voice = VALUES(device_voice),
				fx_preset = VALUES(fx_preset),
				fx_musical_chords = VALUES(fx_musical_chords),
				fx_chord_volume = VALUES(fx_chord_volume),
				fx_metallic = VALUES(fx_metallic),
				fx_radio_filter = VALUES(fx_radio_filter),
				fx_reverb = VALUES(fx_reverb),
				fx_pitch_shift = VALUES(fx_pitch_shift),
				deleted_at = NULL,
				updated_at = VALUES(updated_at)
		`, &v)
		if err != nil {
			return err
		}
	}

	if entity.Emotion != nil {
		em := *entity.Emotion
		em.CharacterID = entity.ID
		if em.CreatedAt.IsZero() {
			em.CreatedAt = now
		}
		em.UpdatedAt = &now

		_, err := tx.NamedExec(`
			INSERT INTO character_emotions (
				character_id, enabled, expressiveness, neutral_to_default, modulate_voice,
				created_at, updated_at
			) VALUES (
				:character_id, :enabled, :expressiveness, :neutral_to_default, :modulate_voice,
				:created_at, :updated_at
			)
			ON DUPLICATE KEY UPDATE
				enabled = VALUES(enabled),
				expressiveness = VALUES(expressiveness),
				neutral_to_default = VALUES(neutral_to_default),
				modulate_voice = VALUES(modulate_voice),
				deleted_at = NULL,
				updated_at = VALUES(updated_at)
		`, &em)
		if err != nil {
			return err
		}
	}

	// Replace active emotion remaps for this character to stay strictly in sync.
	if _, err := tx.Exec(`DELETE FROM character_emotion_remaps WHERE character_id = ?`, entity.ID); err != nil {
		return err
	}
	for _, rm := range entity.EmotionRemaps {
		src := strings.TrimSpace(rm.SourceExpression)
		dst := strings.TrimSpace(rm.TargetExpression)
		if src == "" || dst == "" {
			continue
		}
		_, err := tx.Exec(`
			INSERT INTO character_emotion_remaps (character_id, source_expression, target_expression, created_at)
			VALUES (?, ?, ?, ?)
		`, entity.ID, src, dst, now)
		if err != nil {
			return err
		}
	}

	return nil
}
