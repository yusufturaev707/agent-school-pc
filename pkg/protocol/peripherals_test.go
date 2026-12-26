package protocol

import "testing"

func TestSplitIconSrc(t *testing.T) {
	cases := []struct {
		in    string
		path  string
		index int
	}{
		{`C:\Program Files\Google\Chrome\Application\chrome.exe,0`, `C:\Program Files\Google\Chrome\Application\chrome.exe`, 0},
		{`"C:\Program Files\App\app.exe",-101`, `C:\Program Files\App\app.exe`, -101},
		{`"C:\Program Files\App\app.exe"`, `C:\Program Files\App\app.exe`, 0},
		{`C:\a,b\app.ico`, `C:\a,b\app.ico`, 0}, // vergul yo'lda, oxiri raqam emas
		{`  %SystemRoot%\notepad.exe , 2 `, `%SystemRoot%\notepad.exe`, 2},
		{``, ``, 0},
	}
	for _, c := range cases {
		p, i := SplitIconSrc(c.in)
		if p != c.path || i != c.index {
			t.Errorf("SplitIconSrc(%q) = %q,%d; kerak %q,%d", c.in, p, i, c.path, c.index)
		}
	}
}

func TestIconKeyFor(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"Google Chrome", `C:\Program Files\Google\Chrome\Application\chrome.exe,0`, "exe:chrome.exe"},
		{"Telegram Desktop", `"C:\Users\Ali\AppData\Roaming\Telegram Desktop\Telegram.exe",0`, "exe:telegram.exe"},
		{"Notepad++ (64-bit x64)", `C:\Program Files\Notepad++\uninstall.exe`, "sw:notepad++ (64-bit x64)"},
		{"WinRAR", `C:\Program Files\WinRAR\unins000.exe,0`, "sw:winrar"},
		{"Microsoft Visual C++ 2013", `C:\ProgramData\Package Cache\{042d}\vcredist_x64.exe,0`, "sw:microsoft visual c++ 2013"},
		{"7-Zip  23.01", `C:\Program Files\7-Zip\7zFM.exe`, "exe:7zfm.exe"},
		{"NVIDIA App", `C:\Program Files\NVIDIA Corporation\Installer2\InstallerCore\NVI2.dll,0`, "sw:nvidia app"},
		{"Bo'sh", ``, "sw:bo'sh"},
		{"", ``, ""},
	}
	for _, c := range cases {
		if got := IconKeyFor(c.name, c.src); got != c.want {
			t.Errorf("IconKeyFor(%q, %q) = %q; kerak %q", c.name, c.src, got, c.want)
		}
		if c.want != "" && !ValidIconKey(c.want) {
			t.Errorf("ValidIconKey(%q) = false", c.want)
		}
	}
	for _, bad := range []string{"", "exe:", "foo:bar", "exe:a\nb", "sw:" + string(make([]byte, 201))} {
		if ValidIconKey(bad) {
			t.Errorf("ValidIconKey(%q) = true", bad)
		}
	}
	if got := ExeIconKey(`C:\Games\Roblox\RobloxPlayerBeta.EXE`); got != "exe:robloxplayerbeta.exe" {
		t.Errorf("ExeIconKey = %q", got)
	}
}
