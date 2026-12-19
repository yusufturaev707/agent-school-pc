// Package svcctl — OS xizmatlarini boshqarish (holat, ishga tushirish, qayta ishga tushirish).
// Guardian watchdog va update uchun ishlatiladi.
package svcctl

// Status — xizmat holati.
type Status struct {
	Running bool
	PID     uint32 // PID o'zgarsa — xizmat qayta ishga tushgan (crash hisoblagichi uchun)
}
