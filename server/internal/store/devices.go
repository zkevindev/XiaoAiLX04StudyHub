package store

import (
	"database/sql"
	"strings"
	"time"
)

type Device struct {
	DeviceID       string `json:"device_id"`
	Name           string `json:"name"`
	Model          string `json:"model"`
	AndroidVersion string `json:"android_version"`
	AppVersionName string `json:"app_version_name"`
	AppVersionCode int    `json:"app_version_code"`
	LocalIP        string `json:"local_ip"`
	RemoteIP       string `json:"remote_ip"`
	CurrentPage    string `json:"current_page"`
	PetKind        string `json:"pet_kind"`
	ScreenRes      string `json:"screen_res"`
	VolumePct      int    `json:"volume_pct"`
	InNightMode    bool   `json:"in_night_mode"`
	ProfileID      int64  `json:"profile_id"`
	OTAChannel     string `json:"ota_channel"`
	OTAStatus      string `json:"ota_status"`
	OTAProgress    int    `json:"ota_progress"`
	OTATargetCode  int    `json:"ota_target_code"`
	OTAMessage     string `json:"ota_message,omitempty"`
	OTAUpdatedAt   string `json:"ota_updated_at,omitempty"`
	LastDiagAt     string `json:"last_diag_at,omitempty"`
	LastDiagText   string `json:"last_diag_text,omitempty"`
	LastSeenAt     string `json:"last_seen_at"`
	CreatedAt      string `json:"created_at"`
}

func (s *Store) initDevicesSchema() error {
	_, err := s.db.Exec(`
CREATE TABLE IF NOT EXISTS devices (
    device_id        TEXT PRIMARY KEY,
    name             TEXT NOT NULL DEFAULT '',
    model            TEXT NOT NULL DEFAULT '',
    android_version  TEXT NOT NULL DEFAULT '',
    app_version_name TEXT NOT NULL DEFAULT '',
    app_version_code INTEGER NOT NULL DEFAULT 0,
    local_ip         TEXT NOT NULL DEFAULT '',
    remote_ip        TEXT NOT NULL DEFAULT '',
    current_page     TEXT NOT NULL DEFAULT '',
    pet_kind         TEXT NOT NULL DEFAULT '',
    screen_res       TEXT NOT NULL DEFAULT '',
    volume_pct       INTEGER NOT NULL DEFAULT -1,
    in_night_mode    INTEGER NOT NULL DEFAULT 0,
    last_diag_at     TEXT NOT NULL DEFAULT '',
    last_diag_text   TEXT NOT NULL DEFAULT '',
    last_seen_at     TEXT NOT NULL DEFAULT '',
    created_at       TEXT NOT NULL DEFAULT ''
);`)
	if err != nil {
		return err
	}
	for _, alter := range []string{
		`ALTER TABLE devices ADD COLUMN volume_pct INTEGER NOT NULL DEFAULT -1`,
		`ALTER TABLE devices ADD COLUMN in_night_mode INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE devices ADD COLUMN last_diag_at TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE devices ADD COLUMN last_diag_text TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE devices ADD COLUMN ota_channel TEXT NOT NULL DEFAULT 'stable'`,
		`ALTER TABLE devices ADD COLUMN ota_status TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE devices ADD COLUMN ota_progress INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE devices ADD COLUMN ota_target_code INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE devices ADD COLUMN ota_message TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE devices ADD COLUMN ota_updated_at TEXT NOT NULL DEFAULT ''`,
	} {
		_, _ = s.db.Exec(alter)
	}
	return nil
}

func (s *Store) UpsertDevice(d Device) (Device, error) {
	d.DeviceID = strings.TrimSpace(d.DeviceID)
	now := time.Now().Format("2006-01-02 15:04:05")
	if d.LastSeenAt == "" {
		d.LastSeenAt = now
	}
	if d.CreatedAt == "" {
		d.CreatedAt = now
	}
	nightInt := -1
	if d.CurrentPage != "" || d.InNightMode {
		if d.InNightMode {
			nightInt = 1
		} else {
			nightInt = 0
		}
	}
	insertNight := 0
	if nightInt == 1 {
		insertNight = 1
	}
	_, err := s.db.Exec(`
INSERT INTO devices (
    device_id, name, model, android_version, app_version_name, app_version_code,
    local_ip, remote_ip, current_page, pet_kind, screen_res, volume_pct, in_night_mode, last_seen_at, created_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(device_id) DO UPDATE SET
    model            = CASE WHEN excluded.model != '' THEN excluded.model ELSE devices.model END,
    android_version  = CASE WHEN excluded.android_version != '' THEN excluded.android_version ELSE devices.android_version END,
    app_version_name = CASE WHEN excluded.app_version_name != '' THEN excluded.app_version_name ELSE devices.app_version_name END,
    app_version_code = CASE WHEN excluded.app_version_code > 0 THEN excluded.app_version_code ELSE devices.app_version_code END,
    local_ip         = CASE WHEN excluded.local_ip != '' THEN excluded.local_ip ELSE devices.local_ip END,
    remote_ip        = CASE WHEN excluded.remote_ip != '' THEN excluded.remote_ip ELSE devices.remote_ip END,
    current_page     = CASE WHEN excluded.current_page != '' THEN excluded.current_page ELSE devices.current_page END,
    pet_kind         = CASE WHEN excluded.pet_kind != '' THEN excluded.pet_kind ELSE devices.pet_kind END,
    screen_res       = CASE WHEN excluded.screen_res != '' THEN excluded.screen_res ELSE devices.screen_res END,
    volume_pct       = CASE WHEN excluded.volume_pct >= 0 THEN excluded.volume_pct ELSE devices.volume_pct END,
    in_night_mode    = CASE WHEN ? >= 0 THEN ? ELSE devices.in_night_mode END,
    last_seen_at     = excluded.last_seen_at
`, d.DeviceID, d.Name, d.Model, d.AndroidVersion, d.AppVersionName, d.AppVersionCode,
		d.LocalIP, d.RemoteIP, d.CurrentPage, d.PetKind, d.ScreenRes, d.VolumePct, insertNight, d.LastSeenAt, d.CreatedAt,
		nightInt, insertNight)
	if err != nil {
		return Device{}, err
	}
	return s.GetDevice(d.DeviceID)
}

func (s *Store) GetDevice(deviceID string) (Device, error) {
	var d Device
	var nightInt int
	err := s.db.QueryRow(`
SELECT device_id, name, model, android_version, app_version_name, app_version_code,
       local_ip, remote_ip, current_page, pet_kind, screen_res, volume_pct, in_night_mode,
       COALESCE(profile_id, 1), COALESCE(NULLIF(ota_channel, ''), 'stable'), ota_status, ota_progress, ota_target_code, ota_message, ota_updated_at,
       last_diag_at, last_diag_text, last_seen_at, created_at
FROM devices WHERE device_id = ?`, deviceID).Scan(
		&d.DeviceID, &d.Name, &d.Model, &d.AndroidVersion, &d.AppVersionName, &d.AppVersionCode,
		&d.LocalIP, &d.RemoteIP, &d.CurrentPage, &d.PetKind, &d.ScreenRes, &d.VolumePct, &nightInt,
		&d.ProfileID, &d.OTAChannel, &d.OTAStatus, &d.OTAProgress, &d.OTATargetCode, &d.OTAMessage, &d.OTAUpdatedAt,
		&d.LastDiagAt, &d.LastDiagText, &d.LastSeenAt, &d.CreatedAt,
	)
	d.InNightMode = nightInt != 0
	return d, err
}

func (s *Store) UpdateDeviceState(deviceID string, volumePct int, nightMode *bool) error {
	if volumePct >= 0 && volumePct <= 100 {
		if _, err := s.db.Exec(`UPDATE devices SET volume_pct = ? WHERE device_id = ?`, volumePct, deviceID); err != nil {
			return err
		}
	}
	if nightMode != nil {
		v := 0
		if *nightMode {
			v = 1
		}
		if _, err := s.db.Exec(`UPDATE devices SET in_night_mode = ? WHERE device_id = ?`, v, deviceID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) SaveDeviceDiagnostics(deviceID, report string) error {
	now := time.Now().Format("2006-01-02 15:04:05")
	if len(report) > 16000 {
		report = report[len(report)-16000:]
	}
	res, err := s.db.Exec(`UPDATE devices SET last_diag_at = ?, last_diag_text = ?, last_seen_at = ? WHERE device_id = ?`, now, report, now, deviceID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		_, err = s.db.Exec(`INSERT INTO devices (device_id, last_diag_at, last_diag_text, last_seen_at, created_at) VALUES (?, ?, ?, ?, ?)`, deviceID, now, report, now, now)
		return err
	}
	return nil
}

func (s *Store) RenameDevice(deviceID, name string) (Device, error) {
	res, err := s.db.Exec(`UPDATE devices SET name = ? WHERE device_id = ?`, strings.TrimSpace(name), deviceID)
	if err != nil {
		return Device{}, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return Device{}, sql.ErrNoRows
	}
	return s.GetDevice(deviceID)
}

func (s *Store) DeleteDevice(deviceID string) error {
	_, err := s.db.Exec(`DELETE FROM devices WHERE device_id = ?`, deviceID)
	return err
}

func (s *Store) ListDevices() ([]Device, error) {
	rows, err := s.db.Query(`
SELECT device_id, name, model, android_version, app_version_name, app_version_code,
       local_ip, remote_ip, current_page, pet_kind, screen_res, volume_pct, in_night_mode,
       COALESCE(profile_id, 1), COALESCE(NULLIF(ota_channel, ''), 'stable'), ota_status, ota_progress, ota_target_code, ota_message, ota_updated_at,
       last_diag_at, last_diag_text, last_seen_at, created_at
FROM devices ORDER BY last_seen_at DESC, created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Device, 0)
	for rows.Next() {
		var d Device
		var nightInt int
		if err := rows.Scan(
			&d.DeviceID, &d.Name, &d.Model, &d.AndroidVersion, &d.AppVersionName, &d.AppVersionCode,
			&d.LocalIP, &d.RemoteIP, &d.CurrentPage, &d.PetKind, &d.ScreenRes, &d.VolumePct, &nightInt,
			&d.ProfileID, &d.OTAChannel, &d.OTAStatus, &d.OTAProgress, &d.OTATargetCode, &d.OTAMessage, &d.OTAUpdatedAt,
			&d.LastDiagAt, &d.LastDiagText, &d.LastSeenAt, &d.CreatedAt,
		); err != nil {
			return nil, err
		}
		d.InNightMode = nightInt != 0
		// Keep diagnostics body out of list payload (fetched on demand)
		d.LastDiagText = ""
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) SetDeviceOTAChannel(deviceID, channel string) (Device, error) {
	if channel != "test" {
		channel = "stable"
	}
	res, err := s.db.Exec(`UPDATE devices SET ota_channel=? WHERE device_id=?`, channel, deviceID)
	if err != nil {
		return Device{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Device{}, sql.ErrNoRows
	}
	return s.GetDevice(deviceID)
}

func (s *Store) UpdateDeviceOTAStatus(deviceID, status string, progress, targetCode int, message string, now time.Time) error {
	message = strings.TrimSpace(message)
	if len([]rune(message)) > 500 {
		message = string([]rune(message)[:500])
	}
	if progress < 0 {
		progress = 0
	}
	if progress > 100 {
		progress = 100
	}
	updatedAt := now.Format("2006-01-02 15:04:05")
	res, err := s.db.Exec(`UPDATE devices SET ota_status=?,ota_progress=?,ota_target_code=?,ota_message=?,ota_updated_at=?,last_seen_at=? WHERE device_id=?`, status, progress, targetCode, message, updatedAt, updatedAt, deviceID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		_, err = s.db.Exec(`INSERT INTO devices(device_id,ota_status,ota_progress,ota_target_code,ota_message,ota_updated_at,last_seen_at,created_at) VALUES(?,?,?,?,?,?,?,?)`, deviceID, status, progress, targetCode, message, updatedAt, updatedAt, updatedAt)
	}
	return err
}
