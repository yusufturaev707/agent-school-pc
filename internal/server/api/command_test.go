package api

import (
	"strings"
	"testing"

	"github.com/yusufturaev707/agent-school-pc/internal/server/auth"
)

func TestFormatHelpers(t *testing.T) {
	for v, want := range map[float64]string{72.84: "72,8", 74: "74", 0: "0", 99.96: "100"} {
		if got := fmtPct(v); got != want {
			t.Errorf("fmtPct(%v) = %q, kutilgan %q", v, got, want)
		}
	}
	for v, want := range map[int64]string{0: "0", 999: "999", 4215: "4\u00a0215", 1234567: "1\u00a0234\u00a0567", -1500: "-1\u00a0500"} {
		if got := fmtInt(v); got != want {
			t.Errorf("fmtInt(%d) = %q, kutilgan %q", v, got, want)
		}
	}
}

func TestBuildInsights(t *testing.T) {
	children := []cmdNode{
		{ID: 1, Name: "A viloyati", Total: 10, Online: 9, Offline: 1, ActiveToday: 12, ActiveYesterday: 10},
		{ID: 2, Name: "B viloyati", Total: 10, Online: 3, NoConnection: 6, Offline: 1, Alerts7d: 5, AlertsPrev7d: 1, OpenAlerts: 4},
		// 2 ta kompyuterli tuman "eng faol" ham, "eng past" ham bo'lmaydi
		{ID: 3, Name: "C viloyati", Total: 2, Online: 2},
	}
	var totals cmdNode
	for _, c := range children {
		totals.add(c)
	}
	checks := []secCheck{{Key: "os", OK: 20, Total: 22}, {Key: "tamper", OK: 22, Total: 22}}
	got := buildInsights(auth.LevelRepublic, auth.LevelRegion, totals, children, checks, agentHealth{})

	if len(got) != 4 {
		t.Fatalf("4 ta xulosa kutilgan: %+v", got)
	}
	if got[0].Tone != "success" || got[0].Title != "A viloyati — eng faol hudud" || !strings.Contains(got[0].Text, "90 foizi") || !strings.Contains(got[0].Text, "20% ko'p") {
		t.Errorf("eng faol: %+v", got[0])
	}
	if got[1].Tone != "warning" || !strings.HasPrefix(got[1].Title, "B viloyati") || !strings.Contains(got[1].Text, "6 ta kompyuter bilan aloqa yo'q") {
		t.Errorf("eng past: %+v", got[1])
	}
	if got[2].Tone != "error" || !strings.Contains(got[2].Text, "+400%") || !strings.Contains(got[2].Text, "4 tasi hal qilinmagan") {
		t.Errorf("ogohlantirishlar: %+v", got[2])
	}
	if got[3].Title != "Eskirgan operatsion tizim" || !strings.HasPrefix(got[3].Text, "2 ta") {
		t.Errorf("OT: %+v", got[3])
	}
	if got[0].Link != "/explore?level=region&id=1" {
		t.Errorf("havola: %q", got[0].Link)
	}

	// Kompyuter yo'q — xulosa ham yo'q (to'qib chiqarilmaydi)
	if n := buildInsights(auth.LevelRepublic, auth.LevelRegion, cmdNode{}, nil, nil, agentHealth{}); len(n) != 0 {
		t.Errorf("bo'sh doira: %+v", n)
	}
}

func TestSecurityScore(t *testing.T) {
	if securityScore([]secCheck{{Total: 0}}) != nil {
		t.Error("kompyuter yo'q — indeks nil bo'lishi kerak")
	}
	if v := securityScore([]secCheck{{OK: 10, Total: 10}, {OK: 5, Total: 10}, {OK: 0, Total: 0}}); v == nil || *v != 75 {
		t.Errorf("indeks = %v, kutilgan 75", v)
	}
}
