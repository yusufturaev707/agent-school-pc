package api

import (
	"net/http"
	"regexp"

	"github.com/yusufturaev707/agent-school-pc/internal/server/auth"
	"github.com/yusufturaev707/agent-school-pc/internal/server/store/db"
)

// Agent relizlari va staged rollout (o'zgartirish — faqat respublika admini).
//
// Build kompyuterda yangi versiya yig'ilib, Ed25519 (release kaliti) bilan imzolanadi va shu API
// orqali ro'yxatga qo'yiladi (rollout_percent = 0). Admin panelda foiz bosqichma-bosqich
// oshiriladi: 1% (canary) -> 10% -> 50% -> 100%.

var (
	reVersion  = regexp.MustCompile(`^\d+\.\d+\.\d+$`)
	rePlatform = regexp.MustCompile(`^(windows|linux|darwin)-(amd64|arm64|386)$`)
	reSHA256   = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// requireRepublic — relizlar butun respublikaga tarqatiladi: amal faqat respublika darajasidagi
// foydalanuvchiga ("updates.manage" ruxsati marshrutda tekshiriladi).
func requireRepublic(u auth.User) error {
	if u.Level != auth.LevelRepublic {
		return errForbidden("Faqat respublika darajasidagi admin uchun")
	}
	return nil
}

func (s *Server) listReleases(w http.ResponseWriter, r *http.Request, _ auth.User) error {
	rows, err := s.q().ListReleases(r.Context())
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, rows)
}

func (s *Server) createRelease(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if err := requireRepublic(u); err != nil {
		return err
	}
	var body struct {
		Version   string `json:"version"`
		Platform  string `json:"platform"`
		Channel   string `json:"channel"`
		URL       string `json:"url"`
		SHA256    string `json:"sha256"`
		SizeBytes int64  `json:"size_bytes"`
		Signature string `json:"signature"`
	}
	if err := readJSON(w, r, &body); err != nil {
		return err
	}
	if body.Channel == "" {
		body.Channel = "stable"
	}
	switch {
	case !reVersion.MatchString(body.Version):
		return errInvalid("version formati: 1.2.3")
	case !rePlatform.MatchString(body.Platform):
		return errInvalid("platform formati: windows-amd64, linux-arm64, darwin-arm64 ...")
	case !reSHA256.MatchString(body.SHA256):
		return errInvalid("sha256: 64 ta kichik hex belgi")
	case body.URL == "" || body.Signature == "" || body.SizeBytes <= 0:
		return errInvalid("url, signature va size_bytes majburiy")
	}
	id, err := s.q().CreateRelease(r.Context(), db.CreateReleaseParams{
		Version: body.Version, Platform: body.Platform, Channel: body.Channel, Url: body.URL,
		Sha256: body.SHA256, SizeBytes: body.SizeBytes, Signature: body.Signature,
	})
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusCreated, map[string]int32{"id": id})
}

func (s *Server) setRollout(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if err := requireRepublic(u); err != nil {
		return err
	}
	id, err := pathInt(r, "id")
	if err != nil {
		return err
	}
	var body struct {
		RolloutPercent int     `json:"rollout_percent"`
		RegionIDs      []int16 `json:"region_ids"`
		DistrictIDs    []int32 `json:"district_ids"`
		IsPaused       bool    `json:"is_paused"`
	}
	if err := readJSON(w, r, &body); err != nil {
		return err
	}
	if body.RolloutPercent < 0 || body.RolloutPercent > 100 {
		return errInvalid("rollout_percent 0..100 bo'lishi kerak")
	}
	if body.RegionIDs == nil {
		body.RegionIDs = []int16{}
	}
	if body.DistrictIDs == nil {
		body.DistrictIDs = []int32{}
	}
	n, err := s.q().SetRollout(r.Context(), db.SetRolloutParams{
		ID: id, RolloutPercent: int16(body.RolloutPercent), RegionIds: body.RegionIDs,
		DistrictIds: body.DistrictIDs, IsPaused: body.IsPaused,
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return errNotFound("Reliz topilmadi")
	}
	return writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
