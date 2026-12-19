package update

import "testing"

func TestNewer(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"1.10.0", "1.9.9", true},
		{"1.2.0", "1.2.0", false},
		{"1.2.0", "1.3.0", false},
		{"1.0.0", "0.0.0-dev", true},
	}
	for _, c := range cases {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%s, %s) = %v, kutilgan %v", c.a, c.b, got, c.want)
		}
	}
}

func TestValidVersionBlocksPathTraversal(t *testing.T) {
	for _, bad := range []string{"../../x", "1.2", "1.2.3/../../", "1.2.3 ", ""} {
		if ValidVersion(bad) {
			t.Errorf("%q qabul qilinmasligi kerak edi", bad)
		}
	}
	if !ValidVersion("1.20.300") {
		t.Error("1.20.300 to'g'ri versiya")
	}
}
