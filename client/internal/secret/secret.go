// Package secret — maxfiy ma'lumotlarni (device kaliti, API token) ochiq matnda saqlamaslik.
//
//	Windows: DPAPI (machine scope) bilan shifrlangan fayl + fayl ACL
//	macOS:   System Keychain
//	Linux:   faqat collector foydalanuvchisi o'qiy oladigan 0600 fayl
package secret

import "errors"

// Nomlar
const (
	DeviceKey   = "device.key"   // mTLS uchun shaxsiy kalit (PEM)
	DeviceToken = "device.token" // API uchun Bearer token
)

var ErrNotFound = errors.New("maxfiy ma'lumot topilmadi")

// Store — OS'ga mos saqlash joyi.
type Store interface {
	Put(name string, value []byte) error
	Get(name string) ([]byte, error)
	Delete(name string) error
}
