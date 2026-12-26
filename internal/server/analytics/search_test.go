package analytics

import (
	"strings"
	"testing"
)

func TestMacHex(t *testing.T) {
	cases := map[string]string{
		"E8:9C:25:78:6E:5E": "E89C25786E5E",
		"e8-9c-25":          "e89c25",
		"e89c.2578":         "e89c2578",
		"PC-07":             "", // nom — MAC emas
		"192.168.1.3":       "19216813",
	}
	for in, want := range cases {
		if got := macHex(in); got != want {
			t.Errorf("macHex(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSearchSQL(t *testing.T) {
	var a sqlArgs
	sql := searchSQL(&a, "e8-9c-25")
	for _, part := range []string{"d.hostname ILIKE", "d.local_ip LIKE", "d.public_ip LIKE", "d.machine_uuid ILIKE", "replace(d.mac"} {
		if !strings.Contains(sql, part) {
			t.Errorf("qidiruvda %q yo'q: %s", part, sql)
		}
	}
	if len(a.list) != 2 || a.list[1] != "e89c25" {
		t.Errorf("parametrlar: %#v", a.list)
	}
	var b sqlArgs
	if strings.Contains(searchSQL(&b, "maktab"), "replace(d.mac") || len(b.list) != 1 {
		t.Error("oddiy matn MAC bo'yicha qidirilmasligi kerak")
	}
}
