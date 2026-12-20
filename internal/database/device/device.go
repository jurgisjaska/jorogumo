package device

import (
	"database/sql"
	"time"

	"github.com/jmoiron/sqlx"
)

const (
	TypeAndroid     = "android"
	TypeRaspberryPi = "raspberry_pi"
	TypeDesktop     = "desktop"

	StatusOnline  = "online"
	StatusOffline = "offline"
	StatusBusy    = "busy"
)

type (
	// Device represents a physical or companion client connected to Jorogumo (Android phone, Raspberry Pi, desktop).
	Device struct {
		ID          uint64     `db:"id" json:"id"`
		Name        string     `db:"name" json:"name"`
		Type        string     `db:"type" json:"type"`
		Status      string     `db:"status" json:"status"`
		HasDisplay  bool       `db:"has_display" json:"has_display"`
		HasAudioIn  bool       `db:"has_audio_in" json:"has_audio_in"`
		HasAudioOut bool       `db:"has_audio_out" json:"has_audio_out"`
		HasMotion   bool       `db:"has_motion" json:"has_motion"`
		HasCamera   bool       `db:"has_camera" json:"has_camera"`
		LastSeenAt  *time.Time `db:"last_seen_at" json:"last_seen_at,omitempty"`
		CreatedAt   time.Time  `db:"created_at" json:"created_at"`
		UpdatedAt   *time.Time `db:"updated_at" json:"updated_at,omitempty"`
		DeletedAt   *time.Time `db:"deleted_at" json:"deleted_at,omitempty"`
	}

	// Devices is a collection of Device entities.
	Devices []Device

	// DeviceRepository defines persistence operations for Device entities.
	DeviceRepository interface {
		Find(id uint64) (*Device, error)
		FindManyByType(deviceType string) (Devices, error)
		Create(entity *Device) error
		Update(entity *Device) error
	}

	// Repository manages Device data in MariaDB.
	Repository struct {
		database *sqlx.DB
	}
)

// CreateDevice creates a new Repository instance for devices.
func CreateDevice(d *sqlx.DB) *Repository {
	return &Repository{database: d}
}

// Find fetches a single non-deleted Device by ID.
func (r *Repository) Find(id uint64) (*Device, error) {
	var item Device
	err := r.database.Get(&item, `SELECT * FROM devices WHERE id = ? AND deleted_at IS NULL`, id)
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// FindManyByType fetches all non-deleted devices of a given hardware type.
func (r *Repository) FindManyByType(deviceType string) (Devices, error) {
	var items Devices
	err := r.database.Select(&items, `SELECT * FROM devices WHERE type = ? AND deleted_at IS NULL ORDER BY created_at DESC`, deviceType)
	if err != nil {
		return nil, err
	}
	return items, nil
}

// Create persists a new Device in the database.
func (r *Repository) Create(entity *Device) error {
	if entity.CreatedAt.IsZero() {
		entity.CreatedAt = time.Now().UTC()
	}

	var (
		res sql.Result
		err error
	)
	if entity.ID > 0 {
		res, err = r.database.NamedExec(`
			INSERT INTO devices (
				id, name, type, status,
				has_display, has_audio_in, has_audio_out, has_motion, has_camera,
				last_seen_at, created_at
			)
			VALUES (
				:id, :name, :type, :status,
				:has_display, :has_audio_in, :has_audio_out, :has_motion, :has_camera,
				:last_seen_at, :created_at
			)
		`, entity)
	} else {
		res, err = r.database.NamedExec(`
			INSERT INTO devices (
				name, type, status,
				has_display, has_audio_in, has_audio_out, has_motion, has_camera,
				last_seen_at, created_at
			)
			VALUES (
				:name, :type, :status,
				:has_display, :has_audio_in, :has_audio_out, :has_motion, :has_camera,
				:last_seen_at, :created_at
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
	return nil
}

// Update persists changes to an existing Device in the database.
func (r *Repository) Update(entity *Device) error {
	now := time.Now().UTC()
	entity.UpdatedAt = &now

	_, err := r.database.NamedExec(`
		UPDATE devices
		SET name = :name,
		    type = :type,
		    status = :status,
		    has_display = :has_display,
		    has_audio_in = :has_audio_in,
		    has_audio_out = :has_audio_out,
		    has_motion = :has_motion,
		    has_camera = :has_camera,
		    last_seen_at = :last_seen_at,
		    updated_at = :updated_at
		WHERE id = :id AND deleted_at IS NULL
	`, entity)
	return err
}
