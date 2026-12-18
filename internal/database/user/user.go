package user

import (
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type (
	User struct {
		Id        *uuid.UUID `json:"id"`
		Email     string     `json:"email"`
		FirstName *string    `db:"first_name" json:"firstName"`
		LastName  *string    `db:"last_name" json:"lastName"`
		Salt      string     `json:"-"`
		Password  string     `json:"-"`
		CreatedAt time.Time  `db:"created_at" json:"createdAt"`
		UpdatedAt *time.Time `db:"updated_at" json:"updatedAt"`
		DeletedAt *time.Time `db:"deleted_at" json:"deletedAt"`
	}

	Users []User

	// Repository struct represents a repository for managing user data in a database.
	Repository struct {
		database *sqlx.DB
	}
)

// CreateUser creates a new instance of the Repository with the specified SQL database connection.
func CreateUser(d *sqlx.DB) *Repository {
	return &Repository{database: d}
}
