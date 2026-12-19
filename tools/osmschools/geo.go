package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"regexp"
	"sort"
	"strings"
)

// Geometriya: tuman chegaralarini o'qish, nuqta qaysi tumanda ekanini topish va
// maktab binosi (poligon) markazini hisoblash. Tashqi kutubxonasiz — oddiy ray casting.

type ring [][2]float64 // [lon, lat]

type district struct {
	soato, name, region, regionName string
	polys                           [][]ring // har poligon: [tashqi halqa, teshiklar...]
	minX, minY, maxX, maxY          float64
}

var regionNames = map[string]string{
	"qr": "Qoraqalpog'iston Respublikasi", "andijon": "Andijon viloyati", "buxoro": "Buxoro viloyati",
	"jizzax": "Jizzax viloyati", "qashqadaryo": "Qashqadaryo viloyati", "navoiy": "Navoiy viloyati",
	"namangan": "Namangan viloyati", "samarqand": "Samarqand viloyati", "surxondaryo": "Surxondaryo viloyati",
	"sirdaryo": "Sirdaryo viloyati", "toshvil": "Toshkent viloyati", "fargona": "Farg'ona viloyati",
	"xorazm": "Xorazm viloyati", "toshkent": "Toshkent shahri",
}

func loadDistricts(path string) ([]*district, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var fc struct {
		Features []struct {
			Properties struct {
				Soato      string `json:"soato"`
				Name       string `json:"name"`
				RegionCode string `json:"region_code"`
			} `json:"properties"`
			Geometry struct {
				Type        string          `json:"type"`
				Coordinates json.RawMessage `json:"coordinates"`
			} `json:"geometry"`
		} `json:"features"`
	}
	if err := json.Unmarshal(raw, &fc); err != nil {
		return nil, err
	}
	var out []*district
	for _, f := range fc.Features {
		p := f.Properties
		d := &district{soato: p.Soato, name: p.Name, region: p.RegionCode, regionName: regionNames[p.RegionCode],
			minX: math.Inf(1), minY: math.Inf(1), maxX: math.Inf(-1), maxY: math.Inf(-1)}
		if d.name == "" || d.regionName == "" {
			return nil, fmt.Errorf("tuman xususiyatlari to'liq emas: %+v", p)
		}
		if d.soato == "" {
			// SOATO noma'lum (masalan, yangi tashkil etilgan Bandixon tumani) — vaqtinchalik
			// matnli kod; xarita bunday tumanni nomi bo'yicha topadi.
			d.soato = slug(d.name)
			fmt.Fprintf(os.Stderr, "ogohlantirish: %s — SOATO yo'q, kod %q\n", d.name, d.soato)
		}
		switch f.Geometry.Type {
		case "Polygon":
			var pg []ring
			if err := json.Unmarshal(f.Geometry.Coordinates, &pg); err != nil {
				return nil, err
			}
			d.polys = [][]ring{pg}
		case "MultiPolygon":
			if err := json.Unmarshal(f.Geometry.Coordinates, &d.polys); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("%s: geometriya turi %s", d.name, f.Geometry.Type)
		}
		for _, pg := range d.polys {
			for _, pt := range pg[0] {
				d.minX, d.maxX = math.Min(d.minX, pt[0]), math.Max(d.maxX, pt[0])
				d.minY, d.maxY = math.Min(d.minY, pt[1]), math.Max(d.maxY, pt[1])
			}
		}
		out = append(out, d)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s: tuman yo'q", path)
	}
	// CSV tartibi: viloyat nomi, keyin tuman nomi
	sort.Slice(out, func(i, j int) bool {
		if out[i].regionName != out[j].regionName {
			return out[i].regionName < out[j].regionName
		}
		return out[i].name < out[j].name
	})
	return out, nil
}

// slug — "Bandixon tumani" → "bandixon-tumani" (tuman kodi qoidasiga mos, ≤16 belgi).
func slug(name string) string {
	var b []byte
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b = append(b, byte(r))
		case r == ' ' || r == '-':
			if len(b) > 0 && b[len(b)-1] != '-' {
				b = append(b, '-')
			}
		}
	}
	if len(b) > 16 {
		b = b[:16]
	}
	return strings.Trim(string(b), "-")
}

// locate — nuqta qaysi tuman ichida (topilmasa nil).
func locate(ds []*district, x, y float64) *district {
	for _, d := range ds {
		if x < d.minX || x > d.maxX || y < d.minY || y > d.maxY {
			continue
		}
		for _, pg := range d.polys {
			if inRing(pg[0], x, y) && !inHoles(pg[1:], x, y) {
				return d
			}
		}
	}
	return nil
}

func inHoles(holes []ring, x, y float64) bool {
	for _, h := range holes {
		if inRing(h, x, y) {
			return true
		}
	}
	return false
}

func inRing(r ring, x, y float64) bool {
	in := false
	for i, j := 0, len(r)-1; i < len(r); j, i = i, i+1 {
		xi, yi, xj, yj := r[i][0], r[i][1], r[j][0], r[j][1]
		if (yi > y) != (yj > y) && x < (xj-xi)*(y-yi)/(yj-yi)+xi {
			in = !in
		}
	}
	return in
}

// centroid — obyekt markazi (lon, lat). Poligon uchun yuza markazi, ko'p poligonda eng kattasi.
func centroid(typ string, coords json.RawMessage) (x, y float64, ok bool) {
	switch typ {
	case "Point":
		var p [2]float64
		if json.Unmarshal(coords, &p) != nil {
			return 0, 0, false
		}
		return p[0], p[1], true
	case "LineString":
		var l ring
		if json.Unmarshal(coords, &l) != nil || len(l) == 0 {
			return 0, 0, false
		}
		return mean(l)
	case "Polygon":
		var pg []ring
		if json.Unmarshal(coords, &pg) != nil || len(pg) == 0 {
			return 0, 0, false
		}
		x, y, _, ok = ringCentroid(pg[0])
		return x, y, ok
	case "MultiPolygon":
		var mp [][]ring
		if json.Unmarshal(coords, &mp) != nil {
			return 0, 0, false
		}
		best := -1.0
		for _, pg := range mp {
			if len(pg) == 0 {
				continue
			}
			if cx, cy, a, k := ringCentroid(pg[0]); k && a > best {
				x, y, best, ok = cx, cy, a, true
			}
		}
		return x, y, ok
	}
	return 0, 0, false
}

func ringCentroid(r ring) (x, y, area float64, ok bool) {
	if len(r) < 3 {
		return 0, 0, 0, false
	}
	var a, cx, cy float64
	for i, j := 0, len(r)-1; i < len(r); j, i = i, i+1 {
		f := r[j][0]*r[i][1] - r[i][0]*r[j][1]
		a += f
		cx += (r[j][0] + r[i][0]) * f
		cy += (r[j][1] + r[i][1]) * f
	}
	if math.Abs(a) < 1e-14 { // juda kichik / buzilgan — o'rtacha nuqta
		x, y, ok = mean(r)
		return x, y, 0, ok
	}
	return cx / (3 * a), cy / (3 * a), math.Abs(a) / 2, true
}

func mean(r ring) (x, y float64, ok bool) {
	for _, p := range r {
		x += p[0]
		y += p[1]
	}
	n := float64(len(r))
	return x / n, y / n, len(r) > 0
}

// Maktab nomidagi tuman: "Baxmal tumani 31-maktab", "Namangan shahar 51-maktab",
// "Xo'jaobod tuman ixtisoslashtirilgan maktabi". Xaritadagi chegaralar soddalashtirilgan, shuning
// uchun chegara yaqinidagi maktab qo'shni tumanga tushib qolishi mumkin; nomida tuman aniq
// yozilgan bo'lsa — o'sha ishonchliroq.
var namePrefix = regexp.MustCompile(`(?i)^\s*([a-z'][a-z' -]*?)\s+(tumani|tuman|shahri|shahar|sh\.)(?:\s|$)`)

type nameIndex map[string][]*district // "baxmal|t" → tumanlar

func nameKey(base, kind string) string {
	k := strings.NewReplacer("'", "", " ", "", "-", "").Replace(strings.ToLower(base))
	if strings.HasPrefix(kind, "sh") {
		return k + "|s"
	}
	return k + "|t"
}

func buildNameIndex(ds []*district) nameIndex {
	idx := nameIndex{}
	for _, d := range ds {
		base, kind := d.name, "tumani"
		if b, ok := strings.CutSuffix(d.name, " shahri"); ok {
			base, kind = b, "shahri"
		} else if b, ok := strings.CutSuffix(d.name, " tumani"); ok {
			base = b
		}
		k := nameKey(base, kind)
		idx[k] = append(idx[k], d)
	}
	return idx
}

// byName — nomdagi tuman; nuqta o'sha tumandan ~35 km dan uzoq bo'lsa ishonilmaydi (nil).
// Bir xil nomli tumanlar (turli viloyatda) bo'lsa — nuqtaga yaqini.
func (idx nameIndex) byName(raw string, x, y float64) *district {
	m := namePrefix.FindStringSubmatch(apostrophes.Replace(raw))
	if m == nil {
		return nil
	}
	const pad = 0.35 // daraja, ~35 km
	var best *district
	bestDist := math.Inf(1)
	for _, d := range idx[nameKey(m[1], strings.ToLower(m[2]))] {
		if x < d.minX-pad || x > d.maxX+pad || y < d.minY-pad || y > d.maxY+pad {
			continue
		}
		if dist := math.Hypot(x-(d.minX+d.maxX)/2, y-(d.minY+d.maxY)/2); dist < bestDist {
			best, bestDist = d, dist
		}
	}
	return best
}
