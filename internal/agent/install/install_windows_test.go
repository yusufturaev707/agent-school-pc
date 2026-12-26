package install

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestInsideDir(t *testing.T) {
	dir := `C:\Program Files\SchoolAgent`
	for path, want := range map[string]bool{
		`C:\Program Files\SchoolAgent\versions\1.2.1\agent.exe`: true,
		`c:\program files\schoolagent\VERSIONS\1.2.1\AGENT.EXE`: true, // Windows: harf farqsiz
		`C:\Program Files\SchoolAgentOld\agent.exe`:             false,
		`C:\Program Files\Other\agent.exe`:                      false,
		`D:\SchoolAgent\agent.exe`:                              false,
		``:                                                      false,
	} {
		if got := insideDir(path, dir); got != want {
			t.Errorf("insideDir(%q) = %v, kutilgan %v", path, got, want)
		}
	}
}

// Helper o'rniga: ping.exe ning "agent.exe" nomli nusxasi. Papka ichidagisi to'xtatilishi,
// tashqaridagisi esa tegilmasligi kerak.
func TestStopHelpers(t *testing.T) {
	ping := filepath.Join(os.Getenv("SystemRoot"), "System32", "PING.EXE")
	data, err := os.ReadFile(ping)
	if err != nil {
		t.Skip("ping.exe topilmadi:", err)
	}
	start := func(dir string) *exec.Cmd {
		exe := filepath.Join(dir, "agent.exe")
		if err := os.WriteFile(exe, data, 0o755); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(exe, "-n", "60", "127.0.0.1")
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		return cmd
	}
	inside := filepath.Join(t.TempDir(), "SchoolAgent")
	nested := filepath.Join(inside, "versions", "9.9.9")
	outside := t.TempDir()
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	ours := start(nested)
	other := start(outside)
	t.Cleanup(func() { _ = other.Process.Kill(); _ = other.Wait() })

	if n := StopHelpers(inside); n != 1 {
		t.Fatalf("stopHelpers = %d, kutilgan 1", n)
	}
	done := make(chan error, 1)
	go func() { done <- ours.Wait() }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("papka ichidagi agent.exe to'xtatilmadi")
	}
	// Fayl endi band emas — uninstaller o'chira oladi
	if err := os.Remove(filepath.Join(nested, "agent.exe")); err != nil {
		t.Fatal("fayl hali band:", err)
	}
	if other.ProcessState != nil {
		t.Fatal("papkadan tashqaridagi agent.exe ham to'xtatildi")
	}
}
