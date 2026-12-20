// Package api — admin panel va agent uchun REST API (/api/...).
//
// Javoblar JSON. Xato bo'lsa: {"detail": "inson o'qiy oladigan matn"} va mos HTTP status.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yusufturaev707/agent-school-pc/internal/server/auth"
	"github.com/yusufturaev707/agent-school-pc/internal/server/commands"
	"github.com/yusufturaev707/agent-school-pc/internal/server/presence"
	"github.com/yusufturaev707/agent-school-pc/internal/server/store/db"
)

// Server — REST handler'lar uchun bog'liqliklar.
type Server struct {
	Pool              *pgxpool.Pool
	Presence          *presence.Tracker
	Commands          *commands.Bus
	Signer            *auth.Signer
	JWT               auth.JWT
	EnrollToken       string
	HeartbeatInterval time.Duration
	AliveTTL          time.Duration // signalsiz shuncha vaqt o'tsa — "aloqa yo'q" (panelda ko'rsatiladi)
	UninstallCodeTTL  time.Duration
	Log               *slog.Logger
}

func (s *Server) q() *db.Queries { return db.New(s.Pool) }

// Register — barcha /api marshrutlarini mux'ga qo'shadi.
func (s *Server) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/health", s.handle(func(w http.ResponseWriter, r *http.Request) error {
		return writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}))

	// Admin panel: kirish
	mux.HandleFunc("POST /api/auth/login", s.handle(s.login))
	mux.HandleFunc("GET /api/auth/me", s.user(s.me))

	// Ierarxiya
	mux.HandleFunc("GET /api/hierarchy/node", s.user(s.hierarchyNode))
	mux.HandleFunc("GET /api/hierarchy/children", s.user(s.hierarchyChildren))

	// Kompyuterlar
	mux.HandleFunc("GET /api/devices", s.user(s.listDevices))
	mux.HandleFunc("GET /api/devices/facets", s.user(s.deviceFacets))
	mux.HandleFunc("GET /api/devices/points", s.user(s.devicePoints))
	mux.HandleFunc("GET /api/devices/{id}", s.device(s.getDevice))
	mux.HandleFunc("PATCH /api/devices/{id}", s.device(s.patchDevice))
	mux.HandleFunc("GET /api/devices/{id}/timeline", s.device(s.timeline))
	mux.HandleFunc("GET /api/devices/{id}/uptime", s.device(s.uptime))
	mux.HandleFunc("GET /api/devices/{id}/usage", s.device(s.appUsage))
	mux.HandleFunc("GET /api/devices/{id}/usage/sessions", s.device(s.appSessions))
	mux.HandleFunc("GET /api/devices/{id}/software", s.device(s.software))
	mux.HandleFunc("GET /api/devices/{id}/software/changes", s.device(s.softwareChanges))
	mux.HandleFunc("GET /api/devices/{id}/hardware", s.device(s.hardware))
	mux.HandleFunc("POST /api/devices/{id}/alerts/{aid}/resolve", s.device(s.resolveAlert))
	mux.HandleFunc("POST /api/devices/{id}/uninstall-code", s.device(s.uninstallCode))
	mux.HandleFunc("POST /api/devices/{id}/commands", s.device(s.sendCommand))

	// Statistika
	mux.HandleFunc("GET /api/stats/summary", s.user(s.statsSummary))
	mux.HandleFunc("GET /api/stats/top-apps", s.user(s.topApps))
	mux.HandleFunc("GET /api/stats/alerts", s.user(s.alertsReport))
	mux.HandleFunc("GET /api/stats/agent-versions", s.user(s.agentVersions))
	mux.HandleFunc("GET /api/stats/overview", s.user(s.statsOverview))
	mux.HandleFunc("GET /api/stats/schools", s.user(s.statsSchools))
	mux.HandleFunc("GET /api/stats/command", s.user(s.statsCommand))
	mux.HandleFunc("GET /api/stats/districts", s.user(s.statsDistricts))
	mux.HandleFunc("GET /api/events", s.user(s.events))
	mux.HandleFunc("GET /api/events/stats", s.user(s.eventStats))
	mux.HandleFunc("GET /api/alerts", s.user(s.listAlerts))
	mux.HandleFunc("GET /api/alerts/summary", s.user(s.alertSummary))

	// Dinamik statistika (konstruktor)
	mux.HandleFunc("GET /api/analytics/catalog", s.user(s.analyticsCatalog))
	mux.HandleFunc("POST /api/analytics/query", s.user(s.analyticsQuery))
	mux.HandleFunc("GET /api/analytics/values", s.user(s.analyticsValues))

	// Xarita: bazadagi tumanlar, maktablar (koordinata) va kompyuterlar
	mux.HandleFunc("GET /api/geo/districts", s.user(s.geoDistricts))
	mux.HandleFunc("GET /api/geo/schools", s.user(s.geoSchools))
	mux.HandleFunc("GET /api/geo/devices", s.user(s.geoDevices))
	mux.HandleFunc("PUT /api/geo/schools/{id}/location", s.user(s.setSchoolLocation))

	// Tuzilmani boshqarish (viloyat / tuman / maktab CRUD) — org.go
	mux.HandleFunc("GET /api/org/children", s.user(s.orgChildren))
	mux.HandleFunc("POST /api/org/regions", s.user(s.createRegion))
	mux.HandleFunc("PUT /api/org/regions/{id}", s.user(s.updateRegion))
	mux.HandleFunc("DELETE /api/org/regions/{id}", s.user(s.deleteRegion))
	mux.HandleFunc("POST /api/org/districts", s.user(s.createDistrict))
	mux.HandleFunc("PUT /api/org/districts/{id}", s.user(s.updateDistrict))
	mux.HandleFunc("DELETE /api/org/districts/{id}", s.user(s.deleteDistrict))
	mux.HandleFunc("POST /api/org/schools", s.user(s.createSchool))
	mux.HandleFunc("PUT /api/org/schools/{id}", s.user(s.updateSchool))
	mux.HandleFunc("DELETE /api/org/schools/{id}", s.user(s.deleteSchool))

	// Agent relizlari (staged rollout)
	mux.HandleFunc("GET /api/updates/releases", s.user(s.listReleases))
	mux.HandleFunc("POST /api/updates/releases", s.user(s.createRelease))
	mux.HandleFunc("PUT /api/updates/releases/{id}/rollout", s.user(s.setRollout))

	// Agent va installer
	mux.HandleFunc("GET /api/agent/regions", s.enroll(s.agentRegions))
	mux.HandleFunc("GET /api/agent/regions/{id}/districts", s.enroll(s.agentDistricts))
	mux.HandleFunc("GET /api/agent/districts/{id}/schools", s.enroll(s.agentSchools))
	mux.HandleFunc("POST /api/agent/enroll", s.enroll(s.agentEnroll))
	mux.HandleFunc("GET /api/agent/update-manifest", s.handle(s.updateManifest))
	mux.HandleFunc("POST /api/agent/uninstall", s.handle(s.confirmUninstall))

	// Noma'lum /api manzili — JSON 404 (index.html emas)
	mux.HandleFunc("/api/", s.handle(func(http.ResponseWriter, *http.Request) error {
		return errNotFound("Bunday API manzili yo'q")
	}))
}

// ---------------------------------------------------------------- handler o'ramlari

type handlerFunc func(w http.ResponseWriter, r *http.Request) error

// handle — handler qaytargan xatoni JSON javobga aylantiradi.
func (s *Server) handle(fn handlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		err := fn(w, r)
		if err == nil {
			return
		}
		var he *httpError
		if errors.As(err, &he) {
			_ = writeJSON(w, he.status, map[string]string{"detail": he.detail})
			return
		}
		if errors.Is(err, context.Canceled) {
			return // mijoz ulanishni uzdi
		}
		s.Log.Error("API xatosi", "method", r.Method, "path", r.URL.Path, "err", err)
		_ = writeJSON(w, http.StatusInternalServerError, map[string]string{"detail": "Serverda ichki xato"})
	}
}

type userFunc func(w http.ResponseWriter, r *http.Request, u auth.User) error

// user — `Authorization: Bearer <JWT>` talab qiladi va joriy foydalanuvchini DB'dan o'qiydi.
func (s *Server) user(fn userFunc) http.HandlerFunc {
	return s.handle(func(w http.ResponseWriter, r *http.Request) error {
		token, ok := bearer(r)
		if !ok {
			return errUnauthorized("Avtorizatsiya kerak")
		}
		id, err := s.JWT.Parse(token)
		if err != nil {
			return errUnauthorized("Token yaroqsiz yoki muddati o'tgan")
		}
		u, err := auth.LoadUser(r.Context(), s.q(), id)
		if err != nil {
			return errUnauthorized("Foydalanuvchi topilmadi")
		}
		return fn(w, r, u)
	})
}

// enroll — installer so'rovlari: `X-Enroll-Token` header (installer bilan tarqatiladi).
func (s *Server) enroll(fn handlerFunc) http.HandlerFunc {
	return s.handle(func(w http.ResponseWriter, r *http.Request) error {
		if !auth.SecretEqual(r.Header.Get("X-Enroll-Token"), s.EnrollToken) {
			return errUnauthorized("Enrollment token noto'g'ri")
		}
		return fn(w, r)
	})
}

func bearer(r *http.Request) (string, bool) {
	h := r.Header.Get("Authorization")
	scheme, token, ok := strings.Cut(h, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" {
		return "", false
	}
	return strings.TrimSpace(token), true
}

// ---------------------------------------------------------------- javob va xatolar

func writeJSON(w http.ResponseWriter, status int, v any) error {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	return json.NewEncoder(w).Encode(v)
}

// readJSON — so'rov tanasini o'qiydi (ko'pi bilan 2 MiB).
func readJSON(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return errInvalid("So'rov tanasi noto'g'ri JSON: " + err.Error())
	}
	return nil
}

type httpError struct {
	status int
	detail string
}

func (e *httpError) Error() string { return e.detail }

func errInvalid(msg string) error      { return &httpError{http.StatusUnprocessableEntity, msg} }
func errNotFound(msg string) error     { return &httpError{http.StatusNotFound, msg} }
func errForbidden(msg string) error    { return &httpError{http.StatusForbidden, msg} }
func errUnauthorized(msg string) error { return &httpError{http.StatusUnauthorized, msg} }
