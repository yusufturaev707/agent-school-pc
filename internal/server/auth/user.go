package auth

import (
	"context"
	"errors"

	"github.com/yusufturaev707/agent-school-pc/internal/server/store/db"
)

// ErrSessionRevoked — token parol almashtirilishi yoki bloklanishdan oldin berilgan (versiya eskirgan).
var ErrSessionRevoked = errors.New("sessiya yopilgan")

// LoadUser — faol foydalanuvchini, rolini va ruxsatlarini DB'dan o'qiydi (har so'rovda:
// bloklangan foydalanuvchi va roldan olingan ruxsat darhol kuchga kiradi).
// c — tekshirilgan token: versiyasi bazadagidan farq qilsa (parol almashtirilgan) — rad etiladi.
func LoadUser(ctx context.Context, q *db.Queries, c Claims) (User, error) {
	r, err := q.GetActiveUser(ctx, c.UserID)
	if err != nil {
		return User{}, err
	}
	if c.Version != r.TokenVersion {
		return User{}, ErrSessionRevoked
	}
	u := User{
		ID: r.ID, Username: r.Username, FullName: r.FullName, Level: Level(r.Level),
		Role:     RoleRef{ID: r.RoleID, Code: r.RoleCode, Name: r.RoleName},
		RegionID: r.RegionID, DistrictID: r.DistrictID, SchoolID: r.SchoolID,
	}
	return u.WithPermissions(EffectivePermissions(r.RoleCode, r.Permissions)), nil
}
