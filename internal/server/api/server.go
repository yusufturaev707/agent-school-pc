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
	"github.com/yusufturaev707/agent-school-pc/internal/server/store"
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

	// Admin panel: kirish va o'z profili
	mux.HandleFunc("POST /api/auth/login", s.handle(s.login))
	mux.HandleFunc("GET /api/auth/me", s.user(s.me))
	mux.HandleFunc("PUT /api/auth/password", s.user(s.changeOwnPassword))

	// Ierarxiya (breadcrumb, filtrlar): har bir foydalanuvchi o'z doirasida
	mux.HandleFunc("GET /api/hierarchy/node", s.user(s.hierarchyNode))
	mux.HandleFunc("GET /api/hierarchy/children", s.user(s.hierarchyChildren))

	// Kompyuterlar. Har marshrutning ruxsati shu yerda — ro'yxatdagi istalgan bittasi yetarli.
	mux.HandleFunc("GET /api/devices", s.perm(s.listDevices, auth.PermDevicesView))
	mux.HandleFunc("GET /api/devices/facets", s.perm(s.deviceFacets, auth.PermDevicesView, auth.PermDashboardView))
	mux.HandleFunc("GET /api/devices/points", s.perm(s.devicePoints, auth.PermDevicesView))
	mux.HandleFunc("GET /api/devices/{id}", s.device(s.getDevice, auth.PermDevicesView))
	mux.HandleFunc("PATCH /api/devices/{id}", s.device(s.patchDevice, auth.PermDevicesEdit))
	mux.HandleFunc("GET /api/devices/{id}/timeline", s.device(s.timeline, auth.PermDevicesView))
	mux.HandleFunc("GET /api/devices/{id}/uptime", s.device(s.uptime, auth.PermDevicesView))
	mux.HandleFunc("GET /api/devices/{id}/usage", s.device(s.appUsage, auth.PermDevicesSoft))
	mux.HandleFunc("GET /api/devices/{id}/usage/sessions", s.device(s.appSessions, auth.PermDevicesSoft))
	mux.HandleFunc("GET /api/devices/{id}/software", s.device(s.software, auth.PermDevicesSoft))
	mux.HandleFunc("GET /api/devices/{id}/software/changes", s.device(s.softwareChanges, auth.PermDevicesSoft))
	mux.HandleFunc("GET /api/devices/{id}/hardware", s.device(s.hardware, auth.PermDevicesView))
	mux.HandleFunc("GET /api/devices/{id}/peripherals", s.device(s.peripherals, auth.PermDevicesView))
	mux.HandleFunc("POST /api/devices/{id}/app-icons", s.device(s.deviceAppIcons, auth.PermDevicesView))
	mux.HandleFunc("POST /api/app-icons/map", s.user(s.appIconsMap))
	mux.HandleFunc("GET /api/app-icons/{sha}", s.handle(s.appIcon))
	mux.HandleFunc("POST /api/devices/{id}/alerts/{aid}/resolve", s.device(s.resolveAlert, auth.PermAlertsResolve))
	mux.HandleFunc("POST /api/devices/{id}/uninstall-code", s.device(s.uninstallCode, auth.PermDevicesRemove))
	mux.HandleFunc("POST /api/devices/{id}/commands", s.device(s.sendCommand, auth.PermDevicesCommand))

	// Statistika
	mux.HandleFunc("GET /api/stats/summary", s.perm(s.statsSummary, auth.PermDashboardView))
	mux.HandleFunc("GET /api/stats/top-apps", s.perm(s.topApps, auth.PermDashboardView))
	mux.HandleFunc("GET /api/stats/alerts", s.perm(s.alertsReport, auth.PermAlertsView))
	mux.HandleFunc("GET /api/stats/agent-versions", s.perm(s.agentVersions, auth.PermUpdatesView))
	mux.HandleFunc("GET /api/stats/overview", s.perm(s.statsOverview, auth.PermDashboardView))
	mux.HandleFunc("GET /api/stats/schools", s.perm(s.statsSchools, auth.PermDashboardView))
	mux.HandleFunc("GET /api/stats/command", s.perm(s.statsCommand, auth.PermDashboardView))
	mux.HandleFunc("GET /api/stats/districts", s.perm(s.statsDistricts, auth.PermDashboardView))
	mux.HandleFunc("GET /api/events", s.perm(s.events, auth.PermEventsView))
	mux.HandleFunc("GET /api/events/stats", s.perm(s.eventStats, auth.PermEventsView))
	mux.HandleFunc("GET /api/alerts", s.perm(s.listAlerts, auth.PermAlertsView))
	mux.HandleFunc("GET /api/alerts/summary", s.perm(s.alertSummary, auth.PermAlertsView))

	// Dinamik statistika: faqat yig'ma ko'rsatkichlar (alohida kompyuter yo'q). Monitoring panellari
	// ham shu so'rovdan foydalanadi, shuning uchun ikkala ruxsat ham yetarli; "analytics.view" —
	// hisobot konstruktori sahifasi.
	mux.HandleFunc("GET /api/analytics/catalog", s.perm(s.analyticsCatalog, auth.PermAnalyticsView, auth.PermDashboardView))
	mux.HandleFunc("POST /api/analytics/query", s.perm(s.analyticsQuery, auth.PermAnalyticsView, auth.PermDashboardView))
	mux.HandleFunc("GET /api/analytics/values", s.perm(s.analyticsValues, auth.PermAnalyticsView, auth.PermDashboardView))

	// Xarita: bazadagi tumanlar, maktablar (koordinata) va kompyuterlar.
	// Tumanlar/Maktablar reyting sahifalari ham shu ma'lumotdan foydalanadi (monitoring paneli).
	mux.HandleFunc("GET /api/geo/districts", s.perm(s.geoDistricts, auth.PermMapView, auth.PermDashboardView))
	mux.HandleFunc("GET /api/geo/schools", s.perm(s.geoSchools, auth.PermMapView, auth.PermDashboardView))
	mux.HandleFunc("GET /api/geo/devices", s.perm(s.geoDevices, auth.PermMapView))
	mux.HandleFunc("PUT /api/geo/schools/{id}/location", s.perm(s.setSchoolLocation, auth.PermSchoolLocation))

	// Tuzilmani boshqarish (viloyat / tuman / maktab CRUD) — org.go
	mux.HandleFunc("GET /api/org/children", s.perm(s.orgChildren, auth.PermOrgManage))
	mux.HandleFunc("POST /api/org/regions", s.perm(s.createRegion, auth.PermOrgManage))
	mux.HandleFunc("PUT /api/org/regions/{id}", s.perm(s.updateRegion, auth.PermOrgManage))
	mux.HandleFunc("DELETE /api/org/regions/{id}", s.perm(s.deleteRegion, auth.PermOrgManage))
	mux.HandleFunc("POST /api/org/districts", s.perm(s.createDistrict, auth.PermOrgManage))
	mux.HandleFunc("PUT /api/org/districts/{id}", s.perm(s.updateDistrict, auth.PermOrgManage))
	mux.HandleFunc("DELETE /api/org/districts/{id}", s.perm(s.deleteDistrict, auth.PermOrgManage))
	mux.HandleFunc("POST /api/org/schools", s.perm(s.createSchool, auth.PermOrgManage))
	mux.HandleFunc("PUT /api/org/schools/{id}", s.perm(s.updateSchool, auth.PermOrgManage))
	mux.HandleFunc("DELETE /api/org/schools/{id}", s.perm(s.deleteSchool, auth.PermOrgManage))

	// Foydalanuvchilar, rollar va ruxsatlar — users.go
	mux.HandleFunc("GET /api/users", s.perm(s.listUsers, auth.PermUsersView))
	mux.HandleFunc("POST /api/users", s.perm(s.createUser, auth.PermUsersManage))
	mux.HandleFunc("PUT /api/users/{id}", s.perm(s.updateUser, auth.PermUsersManage))
	mux.HandleFunc("PUT /api/users/{id}/password", s.perm(s.resetUserPassword, auth.PermUsersManage))
	mux.HandleFunc("DELETE /api/users/{id}", s.perm(s.deleteUser, auth.PermUsersManage))
	mux.HandleFunc("GET /api/permissions", s.perm(s.listPermissions, auth.PermUsersView, auth.PermRolesManage))
	mux.HandleFunc("GET /api/roles", s.perm(s.listRoles, auth.PermUsersView, auth.PermRolesManage))
	mux.HandleFunc("POST /api/roles", s.perm(s.createRole, auth.PermRolesManage))
	mux.HandleFunc("PUT /api/roles/{id}", s.perm(s.updateRole, auth.PermRolesManage))
	mux.HandleFunc("DELETE /api/roles/{id}", s.perm(s.deleteRole, auth.PermRolesManage))

	// Agent relizlari (staged rollout)
	mux.HandleFunc("GET /api/updates/releases", s.perm(s.listReleases, auth.PermUpdatesView))
	mux.HandleFunc("POST /api/updates/releases", s.perm(s.createRelease, auth.PermUpdatesManage))
	mux.HandleFunc("PUT /api/updates/releases/{id}/rollout", s.perm(s.setRollout, auth.PermUpdatesManage))

	// Agent va installer
	mux.HandleFunc("GET /api/agent/regions", s.enroll(s.agentRegions))
	mux.HandleFunc("GET /api/agent/regions/{id}/districts", s.enroll(s.agentDistricts))
	mux.HandleFunc("GET /api/agent/districts/{id}/schools", s.enroll(s.agentSchools))
	mux.HandleFunc("POST /api/agent/enroll", s.enroll(s.agentEnroll))
	mux.HandleFunc("GET /api/agent/update-manifest", s.handle(s.updateManifest))
	mux.HandleFunc("POST /api/agent/uninstall", s.handle(s.confirmUninstall))
	mux.HandleFunc("POST /api/agent/icons/check", s.handle(s.agentIconsCheck))
	mux.HandleFunc("POST /api/agent/icons", s.handle(s.agentIconsUpload))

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
		claims, err := s.JWT.Parse(token)
		if err != nil {
			return errUnauthorized("Token yaroqsiz yoki muddati o'tgan")
		}
		u, err := auth.LoadUser(r.Context(), s.q(), claims)
		switch {
		case errors.Is(err, auth.ErrSessionRevoked):
			return errUnauthorized("Parol almashtirilgan yoki hisob bloklangan — qayta kiring")
		case store.IsNoRows(err):
			return errUnauthorized("Foydalanuvchi topilmadi yoki bloklangan")
		case err != nil:
			return err
		}
		return fn(w, r, u)
	})
}

// perm — foydalanuvchi va ruxsat: `perms` dan kamida bittasi bo'lishi kerak.
func (s *Server) perm(fn userFunc, perms ...auth.Permission) http.HandlerFunc {
	if len(perms) == 0 {
		panic("perm: ruxsat ko'rsatilmagan")
	}
	return s.user(func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		if !u.CanAny(perms...) {
			return errForbidden("Bu amal uchun ruxsatingiz yo'q")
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
