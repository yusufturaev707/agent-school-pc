package auth

import (
	"context"

	"github.com/yusufturaev707/agent-school-pc/internal/server/store/db"
)

// LoadUser — faol foydalanuvchini DB'dan o'qiydi (har so'rovda: bloklangan foydalanuvchi darhol chiqariladi).
func LoadUser(ctx context.Context, q *db.Queries, id int32) (User, error) {
	r, err := q.GetActiveUser(ctx, id)
	if err != nil {
		return User{}, err
	}
	return User{
		ID: r.ID, Username: r.Username, FullName: r.FullName, Role: Level(r.Role),
		RegionID: r.RegionID, DistrictID: r.DistrictID, SchoolID: r.SchoolID,
	}, nil
}
