package auth

import (
	"errors"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// JWT — admin panel tokenlari (HS256). Tokenda foydalanuvchi ID va token versiyasi; rol va
// doira har so'rovda DB'dan o'qiladi — foydalanuvchi bloklansa yoki paroli almashtirilsa
// (versiya oshadi) token darhol kuchini yo'qotadi.
type JWT struct {
	Secret []byte
	TTL    time.Duration
}

var ErrBadToken = errors.New("token yaroqsiz yoki muddati o'tgan")

type claims struct {
	jwt.RegisteredClaims
	Version int32 `json:"ver"`
}

// Claims — tekshirilgan token mazmuni.
type Claims struct {
	UserID  int32
	Version int32
}

func (j JWT) Issue(userID, version int32) (string, error) {
	now := time.Now()
	c := claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.Itoa(int(userID)),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(j.TTL)),
		},
		Version: version,
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(j.Secret)
}

// Parse — token to'g'ri bo'lsa foydalanuvchi ID'si va token versiyasini qaytaradi.
func (j JWT) Parse(token string) (Claims, error) {
	var c claims
	_, err := jwt.ParseWithClaims(token, &c, func(*jwt.Token) (any, error) { return j.Secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), // "alg: none" va boshqalar rad etiladi
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return Claims{}, ErrBadToken
	}
	id, err := strconv.ParseInt(c.Subject, 10, 32)
	if err != nil || id <= 0 {
		return Claims{}, ErrBadToken
	}
	return Claims{UserID: int32(id), Version: c.Version}, nil
}
