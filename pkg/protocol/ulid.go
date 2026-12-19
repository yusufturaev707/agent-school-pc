package protocol

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"strings"
	"sync"
	"time"
)

// ULID — hodisa identifikatori: 48 bit vaqt (millisekund) + 80 bit tasodifiy son,
// Crockford base32'da 26 belgi. Masalan: 01JFQ3Z8W6M2N5K7R9T1V3X5Z7.
//
// Nega ULID (UUID v4 emas)? Birinchi belgilari vaqt — shuning uchun ID'lar yaratilish
// tartibida saralanadi va DB indeksiga tartibli tushadi. Bir millisekund ichida
// yaratilganlari ham o'sib boradi (monoton).
//
// Serverda ULID 16 bayt sifatida PostgreSQL'ning UUID ustuniga yoziladi.

const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

var ulidGen struct {
	sync.Mutex
	lastMS uint64
	last   [10]byte // oxirgi tasodifiy qism (monotonlik uchun)
}

// NewULID — yangi, monoton o'suvchi ULID.
func NewULID() string {
	return newULIDAt(time.Now())
}

func newULIDAt(t time.Time) string {
	ms := uint64(t.UnixMilli())

	ulidGen.Lock()
	var entropy [10]byte
	if ms <= ulidGen.lastMS {
		// Shu millisekund (yoki soat orqaga ketdi): oldingi tasodifiy qismni 1 ga oshiramiz
		ms = ulidGen.lastMS
		entropy = ulidGen.last
		for i := len(entropy) - 1; i >= 0; i-- {
			entropy[i]++
			if entropy[i] != 0 {
				break
			}
		}
	} else {
		_, _ = rand.Read(entropy[:])
	}
	ulidGen.lastMS, ulidGen.last = ms, entropy
	ulidGen.Unlock()

	var b [16]byte
	b[0], b[1], b[2] = byte(ms>>40), byte(ms>>32), byte(ms>>24)
	b[3], b[4], b[5] = byte(ms>>16), byte(ms>>8), byte(ms)
	copy(b[6:], entropy[:])
	return encodeULID(b)
}

// encodeULID — 128 bitni 26 ta 5-bitlik guruhga bo'ladi (birinchi guruh 3 bit).
func encodeULID(b [16]byte) string {
	hi := binary.BigEndian.Uint64(b[:8])
	lo := binary.BigEndian.Uint64(b[8:])
	var out [26]byte
	for i := 25; i >= 0; i-- {
		out[i] = crockford[lo&0x1f]
		lo = lo>>5 | hi<<59
		hi >>= 5
	}
	return string(out[:])
}

var errBadULID = errors.New("ULID noto'g'ri")

// ParseULID — 26 belgilik ULID'ni 16 baytga o'giradi (katta-kichik harf farqi yo'q).
func ParseULID(s string) ([16]byte, error) {
	var b [16]byte
	if len(s) != 26 {
		return b, errBadULID
	}
	s = strings.ToUpper(s)
	if s[0] > '7' { // 26*5 = 130 bit; birinchi belgi faqat 3 bit bo'lishi mumkin
		return b, errBadULID
	}
	var hi, lo uint64
	for i := 0; i < 26; i++ {
		v := strings.IndexByte(crockford, s[i])
		if v < 0 {
			return b, errBadULID
		}
		hi = hi<<5 | lo>>59
		lo = lo<<5 | uint64(v)
	}
	binary.BigEndian.PutUint64(b[:8], hi)
	binary.BigEndian.PutUint64(b[8:], lo)
	return b, nil
}

// ULIDTime — ULID ichidagi vaqt.
func ULIDTime(b [16]byte) time.Time {
	ms := uint64(b[0])<<40 | uint64(b[1])<<32 | uint64(b[2])<<24 | uint64(b[3])<<16 | uint64(b[4])<<8 | uint64(b[5])
	return time.UnixMilli(int64(ms)).UTC()
}

// FormatULID — 16 baytni ULID matniga qaytaradi (masalan, DB'dagi UUID'dan).
func FormatULID(b [16]byte) string { return encodeULID(b) }
