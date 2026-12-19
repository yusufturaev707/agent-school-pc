// Package model — server paketlari o'rtasida umumiy turlar.
package model

import "github.com/jackc/pgx/v5/pgtype"

// Device — ulangan (autentifikatsiyadan o'tgan) kompyuter.
// Ierarxiya ID'lari alert yozish va dashboard'da RBAC filtri uchun kerak.
type Device struct {
	UUID       pgtype.UUID
	ID         string // kanonik UUID matni (Redis kalitlari, loglar)
	RegionID   int16
	DistrictID int32
	SchoolID   int32
}

// DashboardEvent — Redis `dashboard` kanali orqali admin panelga yuboriladigan xabar.
// Type: "status" (holat o'zgardi) yoki "alert" (yangi ogohlantirish).
// Region/District/School — WebSocket hub foydalanuvchi doirasini tekshirishi uchun.
type DashboardEvent struct {
	Type       string `json:"type"`
	DeviceID   string `json:"device_id"`
	RegionID   int16  `json:"region_id"`
	DistrictID int32  `json:"district_id"`
	SchoolID   int32  `json:"school_id"`
	TS         string `json:"ts"`

	// type = "status"
	Status string `json:"status,omitempty"`
	Reason string `json:"reason,omitempty"`

	// type = "alert"
	AlertID  int64  `json:"alert_id,omitempty"`
	Category string `json:"category,omitempty"`
	Kind     string `json:"kind,omitempty"`
}

// DashboardChannel — Redis pub/sub kanali nomi.
const DashboardChannel = "dashboard"
