package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/yusufturaev707/agent-school-pc/internal/server/analytics"
	"github.com/yusufturaev707/agent-school-pc/internal/server/auth"
)

// GET /api/analytics/catalog — ko'rsatkichlar, kesimlar va manbalar ro'yxati (konstruktor uchun).
func (s *Server) analyticsCatalog(w http.ResponseWriter, _ *http.Request, _ auth.User) error {
	return writeJSON(w, http.StatusOK, analytics.GetCatalog())
}

// POST /api/analytics/query[?level=..&id=..] — dinamik statistika.
// Natija har doim foydalanuvchi doirasi (yoki tanlangan tugun) bilan cheklanadi.
func (s *Server) analyticsQuery(w http.ResponseWriter, r *http.Request, u auth.User) error {
	sc, err := s.scope(r, u)
	if err != nil {
		return err
	}
	var req analytics.Request
	if err := readJSON(w, r, &req); err != nil {
		return err
	}
	res, err := analytics.Run(r.Context(), s.Pool, req, analyticsScope(sc))
	if err != nil {
		return analyticsErr(err)
	}
	return writeJSON(w, http.StatusOK, res)
}

// GET /api/analytics/values?dim=app[&level=..&id=..] — filtr uchun kesim qiymatlari.
func (s *Server) analyticsValues(w http.ResponseWriter, r *http.Request, u auth.User) error {
	sc, err := s.scope(r, u)
	if err != nil {
		return err
	}
	limit, err := intParam(r, "limit", 200, 1, 2000)
	if err != nil {
		return err
	}
	values, err := analytics.Values(r.Context(), s.Pool, r.URL.Query().Get("dim"), analyticsScope(sc), limit)
	if err != nil {
		return analyticsErr(err)
	}
	return writeJSON(w, http.StatusOK, map[string]any{"items": values})
}

func analyticsScope(sc auth.Scope) analytics.Scope {
	region, district, school := sc.Filter()
	return analytics.Scope{RegionID: region, DistrictID: district, SchoolID: school}
}

func analyticsErr(err error) error {
	if errors.Is(err, analytics.ErrInvalid) {
		return errInvalid(strings.TrimPrefix(err.Error(), analytics.ErrInvalid.Error()+": "))
	}
	return err
}
