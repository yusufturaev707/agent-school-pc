// osmschools — OpenStreetMap ma'lumotlaridan O'zbekiston maktablari ro'yxatini (CSV) tuzadi.
//
// Manba: HOT (Humanitarian OpenStreetMap Team) eksporti HDX'da — "Uzbekistan Education Facilities
// (OpenStreetMap Export)", har hafta yangilanadi, litsenziya ODbL 1.0. Natijaviy CSV ham ODbL
// ostida: "© OpenStreetMap hissachilari" deb ko'rsatilishi shart (deploy/data/README.md).
//
// Ishlatish (repo ildizidan):
//
//	go run ./tools/osmschools                              # HDX'dan yuklab oladi
//	go run ./tools/osmschools -in education.zip            # oldin yuklab olingan fayldan
//	school-server import-schools -config ... -csv deploy/data/uz-schools.csv
//
// Nima qiladi:
//  1. amenity=school obyektlarini oladi, nomini tozalaydi (name.go): raqamli umumta'lim maktablari
//     "12-son maktab" ko'rinishiga keltiriladi; musiqa/sport maktablari, o'quv markazlari va nomsiz
//     binolar tashlab yuboriladi;
//  2. har maktabni markaz nuqtasi bo'yicha admin paneldagi tuman chegarasiga (uz-districts.json)
//     joylaydi — tuman kodi SOATO, demak xarita bilan to'liq mos;
//  3. bir tumanda bir xil nomli takrorlarni (bitta maktabning bir necha binosi) birlashtiradi;
//  4. CSV yozadi: avval 199 tumanning hammasi (maktabi bo'lmasa ham), keyin maktablar.
//
// Maktab kodi — "osm-w123456" (OSM obyekt ID'si): qayta import qilinganda maktab takrorlanmaydi,
// nomi/joylashuvi yangilanadi.
package main

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const hdxURL = "https://production-raw-data-api.s3.amazonaws.com/ISO3/UZB/education_facilities/hotosm_uzb_education_facilities_osm_geojson.zip"

func main() {
	in := flag.String("in", "", "HDX eksporti (.zip yoki .geojson); bo'sh bo'lsa HDX'dan yuklab olinadi")
	districtsPath := flag.String("districts", "web/public/geo/uz-districts.json", "tuman chegaralari (admin panel xaritasi)")
	out := flag.String("out", "deploy/data/uz-schools.csv", "natija CSV")
	flag.Parse()

	if err := run(*in, *districtsPath, *out); err != nil {
		fmt.Fprintln(os.Stderr, "XATO:", err)
		os.Exit(1)
	}
}

type feature struct {
	Properties map[string]any `json:"properties"`
	Geometry   struct {
		Type        string          `json:"type"`
		Coordinates json.RawMessage `json:"coordinates"`
	} `json:"geometry"`
}

type school struct {
	osmID    string // "way/123"
	code     string // "osm-w123"
	name     string
	lat, lon float64
	num      int // saralash uchun (0 — raqamsiz)
}

func run(in, districtsPath, out string) error {
	districts, err := loadDistricts(districtsPath)
	if err != nil {
		return fmt.Errorf("tumanlar: %w", err)
	}
	bySoato := make(map[string]*district, len(districts))
	for _, d := range districts {
		bySoato[d.soato] = d
	}

	raw, err := readSource(in)
	if err != nil {
		return err
	}
	var fc struct {
		Features []feature `json:"features"`
	}
	if err := json.Unmarshal(raw, &fc); err != nil {
		return fmt.Errorf("GeoJSON: %w", err)
	}

	names := buildNameIndex(districts)
	stats := map[string]int{}
	seen := map[string]bool{} // tuman|nom — takrorlar
	perDistrict := map[*district][]school{}
	for _, f := range fc.Features {
		p := f.Properties
		if str(p, "amenity") != "school" {
			continue
		}
		stats["amenity=school"]++
		rawName := first(str(p, "name_latin"), str(p, "name"))
		name, ok := schoolName(rawName)
		if !ok {
			stats["maktab emas yoki nomsiz"]++
			continue
		}
		lon, lat, ok := centroid(f.Geometry.Type, f.Geometry.Coordinates)
		if !ok || lat < 37 || lat > 46 || lon < 55 || lon > 74 {
			stats["koordinata yo'q"]++
			continue
		}
		d := locate(districts, lon, lat)
		if nd := names.byName(rawName, lon, lat); nd != nil {
			if nd != d {
				stats["tuman nomidan aniqlandi (chegara yaqinida)"]++
			}
			d = nd
		}
		if d == nil { // soddalashtirilgan chegara chetida — HDX'ning o'z tuman kodi (UZ14229 → SOATO 1714229)
			if pc := str(p, "adm2_pcode"); len(pc) == 7 && strings.HasPrefix(pc, "UZ") {
				d = bySoato["17"+pc[2:]]
			}
		}
		if d == nil {
			stats["tumanga tushmadi"]++
			continue
		}
		key := d.soato + "|" + strings.ToLower(name)
		if seen[key] {
			stats["takror (bitta maktabning boshqa binosi)"]++
			continue
		}
		seen[key] = true
		id := str(p, "id")
		code, ok := osmCode(id)
		if !ok {
			stats["OSM ID noto'g'ri"]++
			continue
		}
		num, _ := strconv.Atoi(strings.SplitN(name, "-", 2)[0])
		perDistrict[d] = append(perDistrict[d], school{osmID: id, code: code, name: name, lat: lat, lon: lon, num: num})
		stats["olindi"]++
	}

	if err := writeCSV(out, districts, perDistrict); err != nil {
		return err
	}
	report(stats, districts, perDistrict, out)
	return nil
}

func writeCSV(path string, districts []*district, per map[*district][]school) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"region_code", "district_code", "district_name", "school_code", "school_name", "latitude", "longitude"})
	// 1) barcha tumanlar — maktabi OSM'da bo'lmasa ham tuzilmada bo'lsin
	for _, d := range districts {
		_ = w.Write([]string{d.region, d.soato, d.name, "", "", "", ""})
	}
	// 2) maktablar: viloyat → tuman → raqam → nom
	for _, d := range districts {
		list := per[d]
		sort.Slice(list, func(i, j int) bool {
			a, b := list[i], list[j]
			if (a.num == 0) != (b.num == 0) {
				return a.num != 0
			}
			if a.num != b.num {
				return a.num < b.num
			}
			if a.name != b.name {
				return a.name < b.name
			}
			return a.code < b.code
		})
		for _, s := range list {
			_ = w.Write([]string{d.region, d.soato, d.name, s.code, s.name,
				strconv.FormatFloat(s.lat, 'f', 6, 64), strconv.FormatFloat(s.lon, 'f', 6, 64)})
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

func report(stats map[string]int, districts []*district, per map[*district][]school, out string) {
	fmt.Fprintf(os.Stderr, "OSM'dagi amenity=school: %d\n", stats["amenity=school"])
	keys := make([]string, 0, len(stats))
	for k := range stats {
		if k != "amenity=school" && k != "olindi" && !strings.HasPrefix(k, "tuman nomidan") {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(os.Stderr, "  tashlandi — %s: %d\n", k, stats[k])
	}
	byRegion := map[string][2]int{}
	var order []string
	empty := 0
	for _, d := range districts {
		r := byRegion[d.regionName]
		if r == [2]int{} {
			order = append(order, d.regionName)
		}
		r[0]++
		r[1] += len(per[d])
		byRegion[d.regionName] = r
		if len(per[d]) == 0 {
			empty++
		}
	}
	fmt.Fprintf(os.Stderr, "  tuman nomidan aniqlandi (chegara yaqinida): %d\n", stats["tuman nomidan aniqlandi (chegara yaqinida)"])
	fmt.Fprintf(os.Stderr, "Olindi: %d maktab, %d tuman (%d tumanda OSM'da maktab yo'q)\n", stats["olindi"], len(districts), empty)
	for _, name := range order {
		r := byRegion[name]
		fmt.Fprintf(os.Stderr, "  %-32s %3d tuman  %5d maktab\n", name, r[0], r[1])
	}
	fmt.Fprintln(os.Stderr, "Yozildi:", out)
}

// readSource — .zip (ichidagi *.geojson) yoki .geojson; bo'sh bo'lsa HDX'dan yuklab oladi.
func readSource(path string) ([]byte, error) {
	var data []byte
	var err error
	if path == "" {
		fmt.Fprintln(os.Stderr, "Yuklab olinmoqda:", hdxURL)
		data, err = download(hdxURL)
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return nil, err
	}
	if !bytes.HasPrefix(data, []byte("PK")) {
		return data, nil
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, ".geojson") {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return io.ReadAll(io.LimitReader(rc, 512<<20))
		}
	}
	return nil, errors.New("zip ichida .geojson topilmadi")
}

func download(url string) ([]byte, error) {
	c := &http.Client{Timeout: 5 * time.Minute}
	resp, err := c.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 256<<20))
}

// osmCode — "way/484505515" → "osm-w484505515".
func osmCode(id string) (string, bool) {
	kind, num, ok := strings.Cut(id, "/")
	if !ok || kind == "" || num == "" {
		return "", false
	}
	if _, err := strconv.ParseUint(num, 10, 64); err != nil {
		return "", false
	}
	return "osm-" + kind[:1] + num, true
}

func str(p map[string]any, k string) string {
	s, _ := p[k].(string)
	return strings.TrimSpace(s)
}

func first(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
