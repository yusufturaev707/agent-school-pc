package secret

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// New — DPAPI asosidagi store. Machine scope: shu kompyuterdagi xizmat (collector)
// ham ocha oladi, lekin fayl boshqa kompyuterga ko'chirilsa — ochilmaydi.
// Faylning o'ziga oddiy foydalanuvchi kira olmaydi (ACL — install paketida).
func New(dir string) Store { return dpapiStore{dir: dir} }

type dpapiStore struct{ dir string }

// Qo'shimcha "tuz" (entropy): boshqa dastur machine-scope DPAPI bilan
// faylni ochmoqchi bo'lsa, shu qiymatni ham bilishi kerak.
var entropy = []byte("SchoolAgent/secret/v1")

func (s dpapiStore) path(name string) string { return filepath.Join(s.dir, name+".dpapi") }

func (s dpapiStore) Put(name string, value []byte) error {
	enc, err := protect(value)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(s.path(name), enc, 0o600)
}

func (s dpapiStore) Get(name string) ([]byte, error) {
	enc, err := os.ReadFile(s.path(name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return unprotect(enc)
}

func (s dpapiStore) Delete(name string) error {
	err := os.Remove(s.path(name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func blob(b []byte) *windows.DataBlob {
	if len(b) == 0 {
		return &windows.DataBlob{}
	}
	return &windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
}

func fromBlob(b *windows.DataBlob) []byte {
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(b.Data)))
	out := make([]byte, b.Size)
	copy(out, unsafe.Slice(b.Data, b.Size))
	return out
}

func protect(data []byte) ([]byte, error) {
	var out windows.DataBlob
	err := windows.CryptProtectData(blob(data), nil, blob(entropy), 0, nil,
		windows.CRYPTPROTECT_LOCAL_MACHINE|windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	if err != nil {
		return nil, err
	}
	return fromBlob(&out), nil
}

func unprotect(data []byte) ([]byte, error) {
	var out windows.DataBlob
	err := windows.CryptUnprotectData(blob(data), nil, blob(entropy), 0, nil,
		windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	if err != nil {
		return nil, err
	}
	return fromBlob(&out), nil
}
