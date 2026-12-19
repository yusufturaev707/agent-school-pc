package api

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/yusufturaev707/agent-school-pc/internal/server/auth"
	"github.com/yusufturaev707/agent-school-pc/internal/server/ingest"
	"github.com/yusufturaev707/agent-school-pc/internal/server/rollout"
	"github.com/yusufturaev707/agent-school-pc/internal/server/store"
	"github.com/yusufturaev707/agent-school-pc/internal/server/store/db"
	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

// Agent va installer chaqiradigan endpoint'lar.
//
// Installer (enrollment) — `X-Enroll-Token` header bilan:
//
//	GET  /api/agent/regions
//	GET  /api/agent/regions/{id}/districts
//	GET  /api/agent/districts/{id}/schools
//	POST /api/agent/enroll
//
// Ishlayotgan agent — `Authorization: Bearer <device_token>` bilan:
//
//	GET  /api/agent/update-manifest
//	POST /api/agent/uninstall
//
// Doimiy aloqa (heartbeat, hodisalar, buyruqlar) REST emas — WebSocket: /ws/agent.

// ---------------------------------------------------------------- installer tanlovi

func (s *Server) agentRegions(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.q().ListRegions(r.Context())
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, rows)
}

func (s *Server) agentDistricts(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "id")
	if err != nil {
		return err
	}
	rows, err := s.q().ListDistricts(r.Context(), int16(id))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, rows)
}

func (s *Server) agentSchools(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "id")
	if err != nil {
		return err
	}
	rows, err := s.q().ListSchools(r.Context(), id)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, rows)
}

// ---------------------------------------------------------------- enrollment

type enrollRequest struct {
	SchoolID     int32                        `json:"school_id"`
	Hostname     string                       `json:"hostname"`
	OS           string                       `json:"os"`
	OSVersion    string                       `json:"os_version"`
	AgentVersion string                       `json:"agent_version"`
	Hardware     []protocol.HardwareComponent `json:"hardware"`
	HardwareCaps []string                     `json:"hardware_caps"` // protocol.HardwareCaps (eski agentlarda yo'q)
}

func (e enrollRequest) validate() error {
	switch {
	case e.Hostname == "" || len(e.Hostname) > 255:
		return errInvalid("hostname 1..255 belgi bo'lishi kerak")
	case e.OS != "windows" && e.OS != "linux" && e.OS != "macos":
		return errInvalid("os: windows | linux | macos")
	case len(e.OSVersion) > 255:
		return errInvalid("os_version juda uzun")
	case e.AgentVersion == "" || len(e.AgentVersion) > 32:
		return errInvalid("agent_version 1..32 belgi bo'lishi kerak")
	case len(e.Hardware) > protocol.MaxHardwareItems:
		return errInvalid("hardware ro'yxati juda katta")
	}
	for _, c := range e.Hardware {
		if !protocol.ValidHWKind(c.Kind) {
			return errInvalid("noma'lum komponent turi: " + c.Kind)
		}
	}
	return nil
}

// agentEnroll — kompyuterni ro'yxatga oladi va unga doimiy device token beradi.
func (s *Server) agentEnroll(w http.ResponseWriter, r *http.Request) error {
	var body enrollRequest
	if err := readJSON(w, r, &body); err != nil {
		return err
	}
	if err := body.validate(); err != nil {
		return err
	}
	ctx := r.Context()
	school, err := s.q().GetSchoolForEnroll(ctx, body.SchoolID)
	if store.IsNoRows(err) {
		return errNotFound("Maktab topilmadi")
	}
	if err != nil {
		return err
	}

	token := auth.NewDeviceToken()
	var deviceID string
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		id, err := q.CreateDevice(ctx, db.CreateDeviceParams{
			SchoolID: school.ID, DistrictID: school.DistrictID, RegionID: school.RegionID,
			Hostname: body.Hostname, Os: db.DeviceOs(body.OS), OsVersion: &body.OSVersion,
			AgentVersion: &body.AgentVersion, TokenHash: auth.HashToken(token),
		})
		if err != nil {
			return err
		}
		deviceID = store.UUIDString(id)
		// Installer paytidagi hardware — keyingi taqqoslashlar uchun "asl holat"
		_, err = ingest.SaveHardware(ctx, tx, id, body.Hardware, time.Now(), body.HardwareCaps)
		return err
	})
	if err != nil {
		return err
	}
	s.Log.Info("yangi kompyuter ro'yxatga olindi", "device", deviceID, "school", school.ID, "hostname", body.Hostname)
	return writeJSON(w, http.StatusOK, map[string]any{
		"device_id":              deviceID,
		"device_token":           token, // agent buni DPAPI / Keychain / 0600 faylda saqlaydi
		"command_public_key":     s.Signer.PublicKey(),
		"heartbeat_interval_sec": int(s.HeartbeatInterval.Seconds()),
	})
}

// ---------------------------------------------------------------- device token

// agentDevice — `Authorization: Bearer <device_token>` bo'yicha kompyuterni topadi.
func (s *Server) agentDevice(r *http.Request) (db.GetDeviceByTokenRow, error) {
	token, ok := bearer(r)
	if !ok {
		return db.GetDeviceByTokenRow{}, errUnauthorized("Device token kerak")
	}
	d, err := s.q().GetDeviceByToken(r.Context(), auth.HashToken(token))
	if store.IsNoRows(err) {
		return d, errUnauthorized("Device token noto'g'ri")
	}
	return d, err
}

// ---------------------------------------------------------------- auto-update

// updateManifest — kompyuter uchun mos reliz (staged rollout hisobga olinadi) yoki 204.
func (s *Server) updateManifest(w http.ResponseWriter, r *http.Request) error {
	d, err := s.agentDevice(r)
	if err != nil {
		return err
	}
	platform := r.URL.Query().Get("platform")
	if platform == "" {
		return errInvalid("platform parametri kerak")
	}
	channel := r.URL.Query().Get("channel")
	if channel == "" {
		channel = "stable"
	}
	releases, err := s.q().ListActiveReleases(r.Context(), db.ListActiveReleasesParams{Platform: platform, Channel: channel})
	if err != nil {
		return err
	}
	dev := rollout.Device{ID: store.UUIDString(d.ID), RegionID: d.RegionID, DistrictID: d.DistrictID}
	if d.AgentVersion != nil {
		dev.AgentVersion = *d.AgentVersion
	}
	for _, rel := range releases {
		if rollout.Eligible(dev, rollout.Release{
			Version: rel.Version, RolloutPercent: rel.RolloutPercent,
			RegionIDs: rel.RegionIds, DistrictIDs: rel.DistrictIds, IsPaused: rel.IsPaused,
		}) {
			return writeJSON(w, http.StatusOK, map[string]any{
				"version": rel.Version, "platform": rel.Platform, "url": rel.Url,
				"sha256": rel.Sha256, "size_bytes": rel.SizeBytes,
				"signature": rel.Signature, // Ed25519 (release kaliti) — agent va Guardian tekshiradi
			})
		}
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ---------------------------------------------------------------- boshqariladigan o'chirish

// confirmUninstall — uninstaller kodni ishlatishdan oldin chaqiradi: kod bir martalik bo'lishini shu ta'minlaydi.
func (s *Server) confirmUninstall(w http.ResponseWriter, r *http.Request) error {
	d, err := s.agentDevice(r)
	if err != nil {
		return err
	}
	var body struct {
		Nonce string `json:"nonce"`
	}
	if err := readJSON(w, r, &body); err != nil {
		return err
	}
	if body.Nonce == "" || len(body.Nonce) > 64 {
		return errInvalid("nonce noto'g'ri")
	}
	ctx := r.Context()
	rejected := errForbidden("Kod yaroqsiz, ishlatilgan yoki muddati o'tgan")
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		code, err := q.LockUninstallCode(ctx, db.LockUninstallCodeParams{Nonce: body.Nonce, DeviceID: d.ID})
		if store.IsNoRows(err) {
			return rejected
		}
		if err != nil {
			return err
		}
		if code.UsedAt != nil || code.ExpiresAt.Before(time.Now()) {
			return rejected
		}
		if err := q.MarkUninstallCodeUsed(ctx, body.Nonce); err != nil {
			return err
		}
		return q.MarkDeviceUninstalled(ctx, d.ID)
	})
	if err != nil {
		return err
	}
	s.Log.Info("kompyuter o'chirildi (uninstall)", "device", store.UUIDString(d.ID))
	return writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
