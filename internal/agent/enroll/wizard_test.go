package enroll

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestList(t *testing.T) {
	names := map[string][]node{
		"/api/agent/regions":              {{ID: 2, Name: "Andijon viloyati"}, {ID: 5, Name: "Buxoro viloyati"}},
		"/api/agent/regions/5/districts":  {{ID: 51, Name: "Buxoro shahri"}},
		"/api/agent/districts/51/schools": {{ID: 1, Name: "1-son maktab"}, {ID: 3, Name: "10-son maktab"}, {ID: 4, Name: "100-son maktab"}, {ID: 2, Name: "2-son maktab"}},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Enroll-Token") != "sir" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(names[r.URL.Path])
	}))
	defer srv.Close()

	for _, tc := range []struct {
		region, district int
		want             []int
	}{{0, 0, []int{2, 5}}, {5, 0, []int{51}}, {0, 51, []int{1, 2, 3, 4}}} { // maktablar: 1, 2, 10, 100
		got, err := List(context.Background(), srv.URL+"/", "sir", tc.region, tc.district)
		if err != nil {
			t.Fatal(err)
		}
		ids := make([]int, len(got))
		for i, p := range got {
			ids[i] = p.ID
		}
		if !slices.Equal(ids, tc.want) {
			t.Errorf("region=%d district=%d: %v, kutilgan %v", tc.region, tc.district, ids, tc.want)
		}
	}

	_, err := List(context.Background(), srv.URL, "eski", 0, 0)
	if msg := UserMessage(err); !strings.Contains(msg, "yangi o'rnatish faylini") {
		t.Errorf("eskirgan token: %q", msg)
	}
}

func TestWriteResult(t *testing.T) {
	file := filepath.Join(t.TempDir(), "natija.txt")
	read := func() string {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if err := WriteResult(file, []Place{{ID: 7, Name: " Farg'ona\tviloyati\n"}, {ID: 9, Name: "Қарши"}}, nil); err != nil {
		t.Fatal(err)
	}
	if got, want := read(), "\uFEFFOK\r\n7\tFarg'ona viloyati\r\n9\tҚарши\r\n"; got != want {
		t.Errorf("ro'yxat: %q, kutilgan %q", got, want)
	}

	// Oynada ko'rinadigan qatorda server manzili ham, token ham bo'lmasligi kerak
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close() // aloqa yo'q
	_, err := List(context.Background(), srv.URL, "maxfiy-token", 0, 0)
	if err := WriteResult(file, nil, err); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(read(), "\r\n")
	if lines[0] != "\uFEFFXATO" || !strings.Contains(lines[1], "internet aloqasini") || strings.Contains(lines[1], "127.0.0.1") {
		t.Errorf("xato qatorlari: %q", lines)
	}
	if !strings.Contains(lines[2], "127.0.0.1") || strings.Contains(read(), "maxfiy-token") {
		t.Errorf("jurnal qatori: %q", lines[2])
	}
}

func TestUserMessage(t *testing.T) {
	for want, err := range map[string]error{
		"Run as administrator":  errNotAdmin,
		"Ro'yxatni yangilab":    &statusError{Method: http.MethodPost, Code: 404},
		"vaqtinchalik nosozlik": &statusError{Method: http.MethodGet, Code: 502},
		"(kod 429)":             &statusError{Method: http.MethodPost, Code: 429},
		"o'rnatish jurnalida":   errors.New("disk to'la: C:\\ProgramData"),
	} {
		if got := UserMessage(err); !strings.Contains(got, want) {
			t.Errorf("%v: %q", err, got)
		}
	}
}

func TestCompareNatural(t *testing.T) {
	want := []string{"1-son ixtisoslashtirilgan maktab-internat", "1-son maktab", "2-son maktab", "10-son maktab", "100-son maktab", "Prezident maktabi"}
	got := slices.Clone(want)
	slices.Reverse(got)
	slices.SortFunc(got, compareNatural)
	if !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}
