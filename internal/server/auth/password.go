// Package auth — admin panel autentifikatsiyasi (parol, JWT), RBAC (scope),
// device token va server buyruqlarini imzolash.
package auth

import "golang.org/x/crypto/bcrypt"

// HashPassword — bcrypt xesh (DB'da parol emas, faqat xesh saqlanadi).
func HashPassword(password string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(h), err
}

// CheckPassword — parol xeshga mosmi.
func CheckPassword(password, hash string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// dummyHash — foydalanuvchi topilmaganda ham bcrypt bir xil vaqt olsin
// (javob vaqtidan "bunday login bormi" degan ma'lumot chiqmasin).
var dummyHash, _ = HashPassword("dummy-password-for-timing")

// CheckPasswordOrDummy — hash bo'sh bo'lsa (foydalanuvchi yo'q) ham bcrypt ishlaydi va false qaytadi.
func CheckPasswordOrDummy(password, hash string) bool {
	if hash == "" {
		_ = CheckPassword(password, dummyHash)
		return false
	}
	return CheckPassword(password, hash)
}
