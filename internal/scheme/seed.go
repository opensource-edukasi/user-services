package scheme

import (
	"context"
	"database/sql"
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

// initSeed seeds a default admin user for development.
// Default credentials: admin@lms.com / admin123
func initSeed(ctx context.Context, tx *sql.Tx) error {
	hashed, err := bcrypt.GenerateFromPassword([]byte("admin123"), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	query := `
		INSERT INTO users (email, password, name, role, is_active)
		VALUES ($1, $2, $3, $4, TRUE)
		ON CONFLICT (email) DO NOTHING
	`

	_, err = tx.ExecContext(ctx, query, "admin@lms.com", string(hashed), "Administrator", "admin")
	return err
}

// Seed runs the set of seed-data queries against db inside a transaction.
func Seed(db *sql.DB) error {
	seeds := []string{}
	ctx := context.Background()

	tx, err := db.Begin()
	if err != nil {
		return err
	}

	err = initSeed(ctx, tx)
	if err != nil {
		tx.Rollback()
		fmt.Println("error execute initSeed")
		return err
	}

	for _, seed := range seeds {
		_, err = tx.ExecContext(ctx, seed)
		if err != nil {
			tx.Rollback()
			fmt.Println("error execute seed")
			return err
		}
	}

	return tx.Commit()
}
