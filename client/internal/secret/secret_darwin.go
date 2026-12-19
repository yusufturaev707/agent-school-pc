package secret

import (
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// New — macOS: System Keychain (`security` CLI orqali).
// Yozuvga faqat agent binary'si (-T) parolsiz kira oladi.
// dir parametri ishlatilmaydi (boshqa OS'lar bilan bir xil interfeys uchun).
func New(_ string) Store { return keychainStore{} }

type keychainStore struct{}

const (
	keychain = "/Library/Keychains/System.keychain"
	service  = "uz.schoolagent"
)

func (keychainStore) Put(name string, value []byte) error {
	args := []string{"add-generic-password", "-U", "-s", service, "-a", name,
		"-w", base64.StdEncoding.EncodeToString(value)}
	// Joriy agent binary'siga ruxsat (update'dan keyin yangi binary ham shu yo'lda — "current" symlink)
	if exe, err := os.Executable(); err == nil {
		args = append(args, "-T", filepath.Clean(exe))
	}
	args = append(args, keychain)
	return exec.Command("security", args...).Run()
}

func (keychainStore) Get(name string) ([]byte, error) {
	out, err := exec.Command("security", "find-generic-password", "-s", service, "-a", name, "-w", keychain).Output()
	if err != nil {
		return nil, ErrNotFound
	}
	return base64.StdEncoding.DecodeString(strings.TrimSpace(string(out)))
}

func (keychainStore) Delete(name string) error {
	_ = exec.Command("security", "delete-generic-password", "-s", service, "-a", name, keychain).Run()
	return nil
}
