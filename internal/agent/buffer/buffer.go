// Package buffer — internet yo'q paytda hodisalarni saqlovchi lokal navbat (bbolt).
//
// Qoidalar (spec 10.9):
//   - Har hodisa AVVAL shu yerga yoziladi, keyin WebSocket orqali yuboriladi.
//   - Server ack qilgandagina o'chiriladi (Delete).
//   - Hajm cheklangan (masalan 200 MB / 30 kun). To'lsa avval eng eski
//     past-muhim hodisalar o'chadi; on/off va hardware (Critical) oxirigacha saqlanadi.
//
// Kalit — monoton o'suvchi tartib raqami (8 bayt big-endian), shuning uchun
// bbolt ichida hodisalar avtomatik vaqt tartibida turadi.
package buffer

import (
	"encoding/binary"
	"errors"
	"sort"
	"time"

	bolt "go.etcd.io/bbolt"
)

type Priority uint8

const (
	Low      Priority = iota // agent loglari
	Normal                   // dastur ishlatilishi, dasturlar ro'yxati
	Critical                 // yoqish/o'chirish, uptime, hardware, tamper
)

var bucketName = []byte("events")

// Record — buferdagi bitta yozuv.
type Record struct {
	Key      uint64
	Priority Priority
	Time     time.Time
	Payload  []byte // hodisaning JSON ko'rinishi
}

type Store struct {
	db       *bolt.DB
	maxBytes int64
	maxAge   time.Duration
	notify   chan struct{}
}

// Open buferni ochadi (fayl bo'lmasa yaratadi).
func Open(path string, maxBytes int64, maxAge time.Duration) (*Store, error) {
	db, err := bolt.Open(path, 0o600, &bolt.Options{Timeout: 5 * time.Second})
	if err != nil {
		return nil, err
	}
	err = db.Update(func(tx *bolt.Tx) error {
		_, err := tx.CreateBucketIfNotExists(bucketName)
		return err
	})
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db, maxBytes: maxBytes, maxAge: maxAge, notify: make(chan struct{}, 1)}, nil
}

func (s *Store) Close() error { return s.db.Close() }

// Notify — yangi yozuv qo'shilganda signal beradi (WebSocket klient darhol yuborishi uchun).
func (s *Store) Notify() <-chan struct{} { return s.notify }

// Append hodisani navbat oxiriga qo'shadi. Diskka sinxron yoziladi (fsync).
func (s *Store) Append(p Priority, ts time.Time, payload []byte) error {
	err := s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketName)
		seq, err := b.NextSequence()
		if err != nil {
			return err
		}
		return b.Put(encodeKey(seq), encodeValue(p, ts, payload))
	})
	if err == nil {
		select {
		case s.notify <- struct{}{}:
		default:
		}
	}
	return err
}

// ReadAfter — `after` kalitidan keyingi yozuvlar (eng eskisidan), ko'pi bilan
// `limit` dona va jami `maxBytes` baytgacha (kamida bittasi qaytadi).
func (s *Store) ReadAfter(after uint64, limit int, maxBytes int) ([]Record, error) {
	var out []Record
	err := s.db.View(func(tx *bolt.Tx) error {
		c := tx.Bucket(bucketName).Cursor()
		total := 0
		for k, v := c.Seek(encodeKey(after + 1)); k != nil && len(out) < limit; k, v = c.Next() {
			rec, err := decode(k, v)
			if err != nil {
				continue
			}
			if len(out) > 0 && total+len(rec.Payload) > maxBytes {
				break
			}
			total += len(rec.Payload)
			out = append(out, rec)
		}
		return nil
	})
	return out, err
}

// Delete — server tasdiqlagan yozuvlarni o'chiradi.
func (s *Store) Delete(keys []uint64) error {
	if len(keys) == 0 {
		return nil
	}
	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketName)
		for _, k := range keys {
			if err := b.Delete(encodeKey(k)); err != nil {
				return err
			}
		}
		return nil
	})
}

// Stats — yozuvlar soni va jami hajmi.
func (s *Store) Stats() (count int, bytes int64, err error) {
	err = s.db.View(func(tx *bolt.Tx) error {
		return tx.Bucket(bucketName).ForEach(func(_, v []byte) error {
			count++
			bytes += int64(len(v))
			return nil
		})
	})
	return
}

// Prune — eskirgan va limitdan oshgan yozuvlarni o'chiradi. O'chirilganlar sonini qaytaradi.
//
//  1. maxAge dan eski Low/Normal yozuvlar o'chadi (Critical — qoladi).
//  2. Hajm hali ham maxBytes dan katta bo'lsa: avval Low, keyin Normal,
//     eng oxirida Critical — har guruhda eng eskisidan boshlab.
func (s *Store) Prune(now time.Time) (int, error) {
	type item struct {
		key  uint64
		prio Priority
		size int64
	}
	var items []item
	var toDelete []uint64
	var total int64

	err := s.db.View(func(tx *bolt.Tx) error {
		return tx.Bucket(bucketName).ForEach(func(k, v []byte) error {
			rec, err := decode(k, v)
			if err != nil {
				toDelete = append(toDelete, binary.BigEndian.Uint64(k)) // buzilgan yozuv
				return nil
			}
			if rec.Priority < Critical && now.Sub(rec.Time) > s.maxAge {
				toDelete = append(toDelete, rec.Key)
				return nil
			}
			items = append(items, item{rec.Key, rec.Priority, int64(len(v))})
			total += int64(len(v))
			return nil
		})
	})
	if err != nil {
		return 0, err
	}

	if total > s.maxBytes {
		// Barqaror saralash: avval muhimlik bo'yicha (past -> yuqori), ichida kalit (eski -> yangi)
		sort.SliceStable(items, func(i, j int) bool {
			if items[i].prio != items[j].prio {
				return items[i].prio < items[j].prio
			}
			return items[i].key < items[j].key
		})
		for _, it := range items {
			if total <= s.maxBytes {
				break
			}
			toDelete = append(toDelete, it.key)
			total -= it.size
		}
	}
	return len(toDelete), s.Delete(toDelete)
}

// ---------------------------------------------------------------- kodlash
// Qiymat formati: [1 bayt priority][8 bayt unix nano][payload ...]

func encodeKey(seq uint64) []byte {
	k := make([]byte, 8)
	binary.BigEndian.PutUint64(k, seq)
	return k
}

func encodeValue(p Priority, ts time.Time, payload []byte) []byte {
	v := make([]byte, 9+len(payload))
	v[0] = byte(p)
	binary.BigEndian.PutUint64(v[1:9], uint64(ts.UnixNano()))
	copy(v[9:], payload)
	return v
}

func decode(k, v []byte) (Record, error) {
	if len(k) != 8 || len(v) < 9 {
		return Record{}, errors.New("buzilgan yozuv")
	}
	payload := make([]byte, len(v)-9) // bbolt'dagi xotira tranzaksiyadan keyin yaroqsiz — nusxa olamiz
	copy(payload, v[9:])
	return Record{
		Key:      binary.BigEndian.Uint64(k),
		Priority: Priority(v[0]),
		Time:     time.Unix(0, int64(binary.BigEndian.Uint64(v[1:9]))),
		Payload:  payload,
	}, nil
}
