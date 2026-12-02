package main

import "database/sql"

func initDB(db *sql.DB) error {
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS users (
			id   INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT    NOT NULL,
			age  INTEGER NOT NULL
		);

		CREATE TABLE IF NOT EXISTS auth_users (
			username TEXT PRIMARY KEY,
			password TEXT NOT NULL
		);
	`)
	if err != nil {
		return err
	}

	// Добавляем админа по умолчанию, чтобы можно было зайти
	_, err = db.Exec(`INSERT OR IGNORE INTO auth_users(username, password) VALUES('admin', 'admin')`)
	return err
}
