package scheme

import (
	"database/sql"

	"github.com/GuiaBolso/darwin"
)

var migrations = []darwin.Migration{
	{
		Version:     1,
		Description: "Create uuid extension",
		Script:      `CREATE EXTENSION IF NOT EXISTS "uuid-ossp";`,
	},
	{
		Version:     2,
		Description: "Create users table",
		Script: `
			CREATE TABLE users (
				id uuid NOT NULL PRIMARY KEY DEFAULT uuid_generate_v4(),
				email VARCHAR(255) NOT NULL UNIQUE,
				password VARCHAR(255) NOT NULL,
				name VARCHAR(100) NOT NULL,
				role VARCHAR(20) NOT NULL DEFAULT 'student',
				university_id uuid,
				university_name VARCHAR(100),
				program_studi_id uuid,
				program_studi_name VARCHAR(100),
				is_active BOOLEAN NOT NULL DEFAULT TRUE,
				updated_by uuid,
				updated_at TIMESTAMPTZ NOT NULL DEFAULT timezone('utc', NOW()),
				created_at TIMESTAMPTZ NOT NULL DEFAULT timezone('utc', NOW()),
				deleted_at TIMESTAMPTZ
			);
			CREATE INDEX idx_users_email ON users(email);
			CREATE INDEX idx_users_role ON users(role);
			CREATE INDEX idx_users_university_id ON users(university_id);
		`,
	},
	{
		Version:     3,
		Description: "Add class membership to users",
		Script: `
			ALTER TABLE users ADD COLUMN class_id uuid;
			ALTER TABLE users ADD COLUMN class_name VARCHAR(100);
			ALTER TABLE users ADD COLUMN nim VARCHAR(50);
			CREATE INDEX idx_users_class_id ON users(class_id);
		`,
	},
}

// Migrate attempts to bring the schema for db up to date with the migrations
// defined in this package.
func Migrate(db *sql.DB) error {
	driver := darwin.NewGenericDriver(db, darwin.PostgresDialect{})

	d := darwin.New(driver, migrations, nil)

	return d.Migrate()
}
