package api

import (
	"net/http"
	"strings"

	"github.com/yusufturaev707/agent-school-pc/internal/server/auth"
	"github.com/yusufturaev707/agent-school-pc/internal/server/store"
)

// ---------------------------------------------------------------- kirish

func (s *Server) login(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := readJSON(w, r, &body); err != nil {
		return err
	}
	row, err := s.q().GetUserForLogin(r.Context(), strings.TrimSpace(body.Username))
	if err != nil && !store.IsNoRows(err) {
		return err
	}
	// Foydalanuvchi yo'q, bloklangan yoki parol xato — bir xil javob va bir xil vaqt
	// (qaysi biri ekanini oshkor qilmaymiz)
	if !auth.CheckPasswordOrDummy(body.Password, row.PasswordHash) {
		return errUnauthorized("Login yoki parol noto'g'ri")
	}
	claims := auth.Claims{UserID: row.ID, Version: row.TokenVersion}
	token, err := s.JWT.Issue(claims.UserID, claims.Version)
	if err != nil {
		return err
	}
	user, err := auth.LoadUser(r.Context(), s.q(), claims)
	if err != nil {
		return err
	}
	if err := s.q().TouchLastLogin(r.Context(), row.ID); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"access_token": token, "user": user})
}

func (s *Server) me(w http.ResponseWriter, _ *http.Request, u auth.User) error {
	return writeJSON(w, http.StatusOK, u)
}

// changeOwnPassword — o'z parolini almashtirish (joriy parol bilan). Boshqa qurilmalardagi
// sessiyalar yopiladi; shu sessiya uchun yangi token qaytariladi.
func (s *Server) changeOwnPassword(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var body struct {
		Current string `json:"current_password"`
		New     string `json:"new_password"`
	}
	if err := readJSON(w, r, &body); err != nil {
		return err
	}
	hash, err := s.q().GetUserPasswordHash(r.Context(), u.ID)
	if err != nil {
		return err
	}
	if !auth.CheckPasswordOrDummy(body.Current, hash) {
		return errInvalid("Joriy parol noto'g'ri")
	}
	if body.New == body.Current {
		return errInvalid("Yangi parol joriy paroldan farq qilishi kerak")
	}
	version, err := s.setPassword(r.Context(), u.ID, u.Username, body.New)
	if err != nil {
		return err
	}
	// Boshqa sessiyalar yopildi (versiya oshdi); shu sessiya yangi versiyali token oladi
	token, err := s.JWT.Issue(u.ID, version)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"access_token": token})
}

// ---------------------------------------------------------------- ierarxiya

type pathItem struct {
	Level auth.Level `json:"level"`
	ID    *int32     `json:"id"`
	Name  string     `json:"name"`
}

func ptr32(v int32) *int32 { return &v }

// hierarchyNode — tugun nomi va yuqoriga qarab to'liq yo'l (breadcrumb).
func (s *Server) hierarchyNode(w http.ResponseWriter, r *http.Request, u auth.User) error {
	sc, err := s.scope(r, u)
	if err != nil {
		return err
	}
	ctx, q := r.Context(), s.q()
	path := []pathItem{{Level: auth.LevelRepublic, Name: "Respublika"}}
	switch sc.Level {
	case auth.LevelRegion:
		row, err := q.RegionNode(ctx, int16(sc.ID))
		if err != nil {
			return err
		}
		path = append(path, pathItem{auth.LevelRegion, ptr32(int32(row.ID)), row.Name})
	case auth.LevelDistrict:
		row, err := q.DistrictNode(ctx, sc.ID)
		if err != nil {
			return err
		}
		path = append(path,
			pathItem{auth.LevelRegion, ptr32(int32(row.RegionID)), row.RegionName},
			pathItem{auth.LevelDistrict, ptr32(row.DistrictID), row.DistrictName})
	case auth.LevelSchool:
		row, err := q.SchoolNode(ctx, sc.ID)
		if err != nil {
			return err
		}
		path = append(path,
			pathItem{auth.LevelRegion, ptr32(int32(row.RegionID)), row.RegionName},
			pathItem{auth.LevelDistrict, ptr32(row.DistrictID), row.DistrictName},
			pathItem{auth.LevelSchool, ptr32(row.SchoolID), row.SchoolName})
	}
	last := path[len(path)-1]
	return writeJSON(w, http.StatusOK, map[string]any{"level": sc.Level, "id": last.ID, "name": last.Name, "path": path})
}

type node struct {
	ID   int32  `json:"id"`
	Name string `json:"name"`
}

// hierarchyChildren — tugunning bevosita bolalari: respublika -> viloyatlar, viloyat -> tumanlar ...
func (s *Server) hierarchyChildren(w http.ResponseWriter, r *http.Request, u auth.User) error {
	sc, err := s.scope(r, u)
	if err != nil {
		return err
	}
	child := sc.Level.Child()
	if child == "" {
		return writeJSON(w, http.StatusOK, map[string]any{"level": nil, "items": []node{}})
	}
	items, err := s.children(r, sc)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"level": child, "items": items})
}

// children — scope'ning bola tugunlari (nom bo'yicha tartiblangan).
func (s *Server) children(r *http.Request, sc auth.Scope) ([]node, error) {
	ctx, q := r.Context(), s.q()
	items := []node{}
	switch sc.Level {
	case auth.LevelRepublic:
		rows, err := q.ListRegions(ctx)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			items = append(items, node{row.ID, row.Name})
		}
	case auth.LevelRegion:
		rows, err := q.ListDistricts(ctx, int16(sc.ID))
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			items = append(items, node{row.ID, row.Name})
		}
	case auth.LevelDistrict:
		rows, err := q.ListSchools(ctx, sc.ID)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			items = append(items, node{row.ID, row.Name})
		}
	}
	return items, nil
}
