package auth

import (
	"errors"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// JWT — admin panel tokenlari (HS256). Tokenda faqat foydalanuvchi ID; rol va
// doira har so'rovda DB'dan o'qiladi — foydalanuvchi bloklansa token darhol kuchini yo'qotadi.
type JWT struct {
	Secret []byte
	TTL    time.Duration
}

var ErrBadToken = errors.New("token yaroqsiz yoki muddati o'tgan")

func (j JWT) Issue(userID int32) (string, error) {
	now := time.Now()
	claims := jwt.RegisteredClaims{
		Subject:   strconv.Itoa(int(userID)),
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(j.TTL)),
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(j.Secret)
}

// Parse — token to'g'ri bo'lsa foydalanuvchi ID'sini qaytaradi.
func (j JWT) Parse(token string) (int32, error) {
	var claims jwt.RegisteredClaims
	_, err := jwt.ParseWithClaims(token, &claims, func(*jwt.Token) (any, error) { return j.Secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), // "alg: none" va boshqalar rad etiladi
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return 0, ErrBadToken
	}
	id, err := strconv.ParseInt(claims.Subject, 10, 32)
	if err != nil || id <= 0 {
		return 0, ErrBadToken
	}
	return int32(id), nil
}
