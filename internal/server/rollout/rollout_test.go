package rollout

import "testing"

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.10.0", "1.9.9", 1},
		{"1.0.0", "1.0.0", 0},
		{"v1.2.3", "1.2.4", -1},
		{"1.0", "1.0.0", -1}, // qisqaroq — kichikroq
		{"abc", "0.0.1", -1}, // noto'g'ri format -> 0
	}
	for _, c := range cases {
		if got := CompareVersions(c.a, c.b); got != c.want {
			t.Errorf("Compare(%q, %q) = %d, kutilgan %d", c.a, c.b, got, c.want)
		}
	}
}

func TestBucketStableAndSpread(t *testing.T) {
	// Formula: sha256("id:ver") ning birinchi 4 bayti (big-endian) % 100
	if Bucket("x", "1.0.0") != Bucket("x", "1.0.0") {
		t.Fatal("bucket doimiy bo'lishi kerak")
	}
	counts := make([]int, 100)
	for i := range 10000 {
		counts[Bucket(string(rune('a'+i%26))+string(rune(i)), "2.0.0")]++
	}
	for b, n := range counts {
		if n == 0 {
			t.Fatalf("bucket %d bo'sh — taqsimot noto'g'ri", b)
		}
	}
}

func TestEligible(t *testing.T) {
	d := Device{ID: "11111111-2222-3333-4444-555555555555", AgentVersion: "1.0.0", RegionID: 3, DistrictID: 41}
	full := Release{Version: "1.1.0", RolloutPercent: 100}
	if !Eligible(d, full) {
		t.Fatal("100% rollout — hamma oladi")
	}
	if Eligible(d, Release{Version: "1.1.0", RolloutPercent: 0}) {
		t.Fatal("0% — hech kim olmaydi")
	}
	if Eligible(d, Release{Version: "1.0.0", RolloutPercent: 100}) {
		t.Fatal("bir xil versiya taklif qilinmaydi")
	}
	if Eligible(d, Release{Version: "1.1.0", RolloutPercent: 100, IsPaused: true}) {
		t.Fatal("pauza")
	}
	if Eligible(d, Release{Version: "1.1.0", RolloutPercent: 100, RegionIDs: []int16{5}}) {
		t.Fatal("boshqa viloyat")
	}
	if !Eligible(d, Release{Version: "1.1.0", RolloutPercent: 100, DistrictIDs: []int32{41}}) {
		t.Fatal("o'z tumani")
	}
	b := Bucket(d.ID, "1.1.0")
	if b != 30 { // qo'lda hisoblangan qiymat: formula o'zgarsa, kompyuterlar guruhi ham o'zgaradi
		t.Fatalf("bucket = %d, kutilgan 30 (formula o'zgardimi?)", b)
	}
	if Eligible(d, Release{Version: "1.1.0", RolloutPercent: int16(b)}) || !Eligible(d, Release{Version: "1.1.0", RolloutPercent: int16(b + 1)}) {
		t.Fatal("bucket < percent chegarasi noto'g'ri")
	}
}
