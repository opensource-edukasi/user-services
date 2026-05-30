package users

import (
	"context"
	"database/sql"
	"fmt"

	userspb "user-service/pb/users"
)

// UserRepository handles database operations for users
type UserRepository struct {
	Db *sql.DB
}

// Create inserts a new user and returns the generated id/timestamps
func (r *UserRepository) Create(ctx context.Context, u *userspb.User, hashedPassword string) error {
	query := `
		INSERT INTO users (email, password, name, role, university_id, university_name,
			program_studi_id, program_studi_name, is_active)
		VALUES ($1, $2, $3, $4, NULLIF($5, '')::uuid, NULLIF($6, ''), NULLIF($7, '')::uuid, NULLIF($8, ''), TRUE)
		RETURNING id, is_active, updated_at, created_at
	`
	return r.Db.QueryRowContext(ctx, query,
		u.Email, hashedPassword, u.Name, u.Role,
		u.UniversityId, u.UniversityName, u.ProgramStudiId, u.ProgramStudiName,
	).Scan(&u.Id, &u.IsActive, &u.UpdatedAt, &u.CreatedAt)
}

// EmailExists reports whether an active user with the given email already exists
func (r *UserRepository) EmailExists(ctx context.Context, email string) (bool, error) {
	query := `SELECT EXISTS(SELECT 1 FROM users WHERE email = $1 AND deleted_at IS NULL)`
	var exists bool
	err := r.Db.QueryRowContext(ctx, query, email).Scan(&exists)
	return exists, err
}

// GetByEmail returns the user and the stored password hash for authentication
func (r *UserRepository) GetByEmail(ctx context.Context, email string) (*userspb.User, string, error) {
	query := `
		SELECT id, email, name, role, COALESCE(university_id::text, ''), COALESCE(university_name, ''),
			COALESCE(program_studi_id::text, ''), COALESCE(program_studi_name, ''), is_active,
			COALESCE(updated_by::text, ''), updated_at, created_at, password
		FROM users WHERE email = $1 AND deleted_at IS NULL
	`
	var u userspb.User
	var password string
	err := r.Db.QueryRowContext(ctx, query, email).Scan(
		&u.Id, &u.Email, &u.Name, &u.Role, &u.UniversityId, &u.UniversityName,
		&u.ProgramStudiId, &u.ProgramStudiName, &u.IsActive, &u.UpdatedBy,
		&u.UpdatedAt, &u.CreatedAt, &password,
	)
	if err != nil {
		return nil, "", err
	}
	return &u, password, nil
}

// Get returns a user by id
func (r *UserRepository) Get(ctx context.Context, id string) (*userspb.User, error) {
	query := `
		SELECT id, email, name, role, COALESCE(university_id::text, ''), COALESCE(university_name, ''),
			COALESCE(program_studi_id::text, ''), COALESCE(program_studi_name, ''), is_active,
			COALESCE(updated_by::text, ''), updated_at, created_at
		FROM users WHERE id = $1 AND deleted_at IS NULL
	`
	var u userspb.User
	err := r.Db.QueryRowContext(ctx, query, id).Scan(
		&u.Id, &u.Email, &u.Name, &u.Role, &u.UniversityId, &u.UniversityName,
		&u.ProgramStudiId, &u.ProgramStudiName, &u.IsActive, &u.UpdatedBy,
		&u.UpdatedAt, &u.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// GetPasswordHash returns the stored password hash for a user id
func (r *UserRepository) GetPasswordHash(ctx context.Context, id string) (string, error) {
	query := `SELECT password FROM users WHERE id = $1 AND deleted_at IS NULL`
	var hash string
	err := r.Db.QueryRowContext(ctx, query, id).Scan(&hash)
	return hash, err
}

// List returns paginated users, optionally filtered by role
func (r *UserRepository) List(ctx context.Context, role string, limit, offset uint32, keyword, orderBy, sort string) ([]*userspb.User, uint32, error) {
	search := "%" + keyword + "%"
	query := `
		SELECT id, email, name, role, COALESCE(university_id::text, ''), COALESCE(university_name, ''),
			COALESCE(program_studi_id::text, ''), COALESCE(program_studi_name, ''), is_active,
			COALESCE(updated_by::text, ''), updated_at, created_at
		FROM users
		WHERE deleted_at IS NULL
			AND (name ILIKE $1 OR email ILIKE $1)
			AND ($2 = '' OR role = $2)
		ORDER BY ` + orderBy + ` ` + sort + `
		LIMIT $3 OFFSET $4
	`
	rows, err := r.Db.QueryContext(ctx, query, search, role, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var users []*userspb.User
	for rows.Next() {
		var u userspb.User
		err := rows.Scan(
			&u.Id, &u.Email, &u.Name, &u.Role, &u.UniversityId, &u.UniversityName,
			&u.ProgramStudiId, &u.ProgramStudiName, &u.IsActive, &u.UpdatedBy,
			&u.UpdatedAt, &u.CreatedAt,
		)
		if err != nil {
			return nil, 0, err
		}
		users = append(users, &u)
	}

	countQuery := `
		SELECT COUNT(*) FROM users
		WHERE deleted_at IS NULL AND (name ILIKE $1 OR email ILIKE $1) AND ($2 = '' OR role = $2)
	`
	var count uint32
	if err := r.Db.QueryRowContext(ctx, countQuery, search, role).Scan(&count); err != nil {
		return nil, 0, err
	}

	return users, count, nil
}

// Update modifies user profile fields
func (r *UserRepository) Update(ctx context.Context, u *userspb.User) error {
	query := `
		UPDATE users SET
			name = $1, role = $2, university_id = NULLIF($3, '')::uuid, university_name = NULLIF($4, ''),
			program_studi_id = NULLIF($5, '')::uuid, program_studi_name = NULLIF($6, ''),
			is_active = $7, updated_by = NULLIF($8, '')::uuid, updated_at = NOW()
		WHERE id = $9 AND deleted_at IS NULL
	`
	res, err := r.Db.ExecContext(ctx, query,
		u.Name, u.Role, u.UniversityId, u.UniversityName,
		u.ProgramStudiId, u.ProgramStudiName, u.IsActive, u.UpdatedBy, u.Id,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("user not found")
	}
	return nil
}

// UpdatePassword sets a new password hash for a user
func (r *UserRepository) UpdatePassword(ctx context.Context, id, hashedPassword string) error {
	query := `UPDATE users SET password = $1, updated_at = NOW() WHERE id = $2 AND deleted_at IS NULL`
	res, err := r.Db.ExecContext(ctx, query, hashedPassword, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("user not found")
	}
	return nil
}

// Delete soft-deletes a user
func (r *UserRepository) Delete(ctx context.Context, id string) error {
	query := `UPDATE users SET deleted_at = NOW() WHERE id = $1 AND deleted_at IS NULL`
	res, err := r.Db.ExecContext(ctx, query, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("user not found")
	}
	return nil
}
