package secret

import (
	"errors"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"strconv"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/platform"
)

// New — Linux: oddiy fayl, 0600 huquq bilan.
//
// Eslatma: spec'da "root:600" deyilgan, lekin collector root EMAS (least privilege),
// shuning uchun egasi — collector foydalanuvchisi (school-agent:600). Boshqa
// foydalanuvchilar o'qiy olmaydi. Enroll root sifatida ishlaydi va faylni
// shu foydalanuvchiga beradi.
func New(dir string) Store { return fileStore{dir: dir} }

type fileStore struct{ dir string }

func (s fileStore) path(name string) string { return filepath.Join(s.dir, name) }

func (s fileStore) Put(name string, value []byte) error {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	p := s.path(name)
	if err := os.WriteFile(p, value, 0o600); err != nil {
		return err
	}
	if os.Geteuid() == 0 {
		if u, err := user.Lookup(platform.CollectorAccount); err == nil {
			uid, _ := strconv.Atoi(u.Uid)
			gid, _ := strconv.Atoi(u.Gid)
			_ = os.Chown(s.dir, uid, gid)
			return os.Chown(p, uid, gid)
		}
	}
	return nil
}

func (s fileStore) Get(name string) ([]byte, error) {
	b, err := os.ReadFile(s.path(name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	return b, err
}

func (s fileStore) Delete(name string) error {
	err := os.Remove(s.path(name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
