// Package rollout — staged rollout: qaysi kompyuter yangi versiyani qachon oladi.
//
// Har bir kompyuter uchun 0..99 oralig'ida doimiy "bucket" hisoblanadi:
//
//	bucket = sha256("{device_id}:{version}")[:4] (big-endian) % 100
//
// rollout_percent = 10 bo'lsa, bucket < 10 bo'lgan kompyuterlar update oladi.
// Foiz oshirilganda (1 -> 10 -> 50 -> 100) avval olganlar ro'yxatda qoladi,
// yangilari qo'shiladi. Versiya ham xeshga qo'shilgani uchun har relizda
// "birinchi 1%" turli kompyuterlardan iborat bo'ladi.
package rollout

import (
	"crypto/sha256"
	"encoding/binary"
	"slices"
	"strconv"
	"strings"
)

// Device — tekshiruv uchun kerakli kompyuter ma'lumotlari.
type Device struct {
	ID           string // kanonik UUID matni
	AgentVersion string
	RegionID     int16
	DistrictID   int32
}

// Release — reliz va uning rollout sozlamalari.
type Release struct {
	Version        string
	RolloutPercent int16
	RegionIDs      []int16 // bo'sh — barcha viloyatlar
	DistrictIDs    []int32 // bo'sh — barcha tumanlar
	IsPaused       bool
}

// Bucket — kompyuterning shu versiya uchun doimiy 0..99 raqami.
func Bucket(deviceID, version string) int {
	sum := sha256.Sum256([]byte(deviceID + ":" + version))
	return int(binary.BigEndian.Uint32(sum[:4]) % 100)
}

// Eligible — kompyuter shu relizni olishi mumkinmi?
func Eligible(d Device, r Release) bool {
	if r.IsPaused {
		return false
	}
	agent := d.AgentVersion
	if agent == "" {
		agent = "0"
	}
	if CompareVersions(r.Version, agent) <= 0 {
		return false // eski yoki bir xil versiyaga "yangilanmaymiz"
	}
	if len(r.RegionIDs) > 0 && !slices.Contains(r.RegionIDs, d.RegionID) {
		return false
	}
	if len(r.DistrictIDs) > 0 && !slices.Contains(r.DistrictIDs, d.DistrictID) {
		return false
	}
	return Bucket(d.ID, r.Version) < int(r.RolloutPercent)
}

// CompareVersions — "1.10.2" va "1.9.0" ni sonlar bo'yicha taqqoslaydi: -1, 0 yoki 1.
// Noto'g'ri format "0" deb qabul qilinadi.
func CompareVersions(a, b string) int {
	return slices.Compare(parseVersion(a), parseVersion(b))
}

func parseVersion(v string) []int {
	parts := strings.Split(strings.TrimPrefix(strings.TrimSpace(v), "v"), ".")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return []int{0}
		}
		out = append(out, n)
	}
	return out
}
