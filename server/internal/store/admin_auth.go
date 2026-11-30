package store

import (
	"database/sql"
	"errors"
)

type AdminCredentials struct {
	PasswordHash string
	RecoveryHash string
	SessionKey   string
}

func (s *Store) AdminCredentials() (AdminCredentials, error) {
	var credentials AdminCredentials
	err := s.db.QueryRow(`SELECT password_hash, recovery_hash, session_key FROM admin_credentials WHERE id = 1`).
		Scan(&credentials.PasswordHash, &credentials.RecoveryHash, &credentials.SessionKey)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return credentials, err
}

// UpdateAdminCredentials writes only if the credentials used to authorize the update are still current.
func (s *Store) UpdateAdminCredentials(previous, next AdminCredentials) (bool, error) {
	var result sql.Result
	var err error
	if previous.PasswordHash == "" {
		result, err = s.db.Exec(`INSERT INTO admin_credentials (id, password_hash, recovery_hash, session_key)
			VALUES (1, ?, ?, ?) ON CONFLICT (id) DO NOTHING`, next.PasswordHash, next.RecoveryHash, next.SessionKey)
	} else {
		result, err = s.db.Exec(`UPDATE admin_credentials SET password_hash = ?, recovery_hash = ?, session_key = ?
			WHERE id = 1 AND password_hash = ? AND recovery_hash = ? AND session_key = ?`,
			next.PasswordHash, next.RecoveryHash, next.SessionKey, previous.PasswordHash, previous.RecoveryHash, previous.SessionKey)
	}
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows == 1, err
}
