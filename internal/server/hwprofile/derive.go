// Package hwprofile — kompyuterning uskuna profili: komponentlar ro'yxatidan "bir qarashda"
// ma'lumot (protsessor ishlab chiqaruvchisi, avlodi, modeli; videokarta; RAM va disk hajmi/turi;
// kamera). Natija device_hw_profile jadvaliga yoziladi — Kompyuterlar sahifasi filtrlari va
// analitika kesimlari shu jadvaldan o'qiydi.
//
// Agent xom nomlarni yuboradi ("Intel(R) Core(TM) i5-8400 CPU @ 2.80GHz"), avlod va turni
// server aniqlaydi: qoida o'zgarsa yoki yangi protsessor chiqsa — faqat server yangilanadi,
// 500 ming kompyuterdagi agentlarni yangilash shart emas (Logic oshiriladi → qayta hisoblanadi).
package hwprofile

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

// Logic — hisoblash mantig'i versiyasi. Qoidalar o'zgarganda oshiring: server ishga tushganda
// eski versiyadagi profillar qayta hisoblanadi (Backfill).
const Logic = 1

// GPU turlari (device_hw_profile.gpu_type).
const (
	GPUIntegrated = "integrated"
	GPUDiscrete   = "discrete"
)

// Component — profil hisoblash uchun kerakli maydonlar.
type Component struct {
	Kind          string
	Model         string
	Vendor        string
	Type          string
	CapacityBytes int64
}

// Profile — device_hw_profile qatori. Bo'sh satr / nil — noma'lum.
type Profile struct {
	CPUVendor  string
	CPUGen     string
	CPUGenSort int
	CPUModel   string
	GPUModel   string
	GPUVendor  string
	GPUType    string
	RAMGB      *int
	RAMType    string
	DiskType   string
	DiskGB     *int
	Cameras    int
}

// Derive — komponentlardan profil.
func Derive(comps []Component) Profile {
	var p Profile
	var cpus, gpus, rams, disks []Component
	for _, c := range comps {
		switch c.Kind {
		case protocol.HWCPU:
			cpus = append(cpus, c)
		case protocol.HWGPU:
			gpus = append(gpus, c)
		case protocol.HWRAM:
			rams = append(rams, c)
		case protocol.HWDisk:
			disks = append(disks, c)
		case protocol.HWCamera:
			p.Cameras++
		}
	}
	if len(cpus) > 0 {
		c := ParseCPU(cpus[0].Model, cpus[0].Vendor)
		p.CPUVendor, p.CPUGen, p.CPUGenSort, p.CPUModel = c.Vendor, c.Gen, c.GenSort, c.Model
	}
	if g, ok := primaryGPU(gpus); ok {
		p.GPUModel, p.GPUVendor, p.GPUType = g.Model, g.Vendor, g.Type
	}
	p.RAMGB, p.RAMType = ram(rams)
	p.DiskType, p.DiskGB = disk(disks)
	return p
}

// ---------------------------------------------------------------- protsessor

// CPU — protsessor nomidan olingan ma'lumot.
type CPU struct {
	Vendor  string // Intel | AMD | Apple | xom nom
	Gen     string // "Intel Core 8-avlod", "AMD Ryzen 5000", "Intel Celeron" ...
	GenSort int    // katta — yangiroq (bir ishlab chiqaruvchi ichida)
	Model   string // "Core i5-8400"
}

var (
	trademarks  = regexp.MustCompile(`(?i)\((?:r|tm|c)\)|®|™`)
	cpuNoise    = regexp.MustCompile(`(?i)\s*(?:@\s*[\d.]+\s*[gm]hz.*|,?\s*\d+\s*compute cores.*|\b(?:cpu|processor|apu)\b|\bwith radeon.*|\bw/ radeon.*|\bradeon\s+r\d\b|\b\w+-core\b|\b\d+(?:st|nd|rd|th) gen\b)`)
	spacesRe    = regexp.MustCompile(`\s+`)
	intelCoreRe = regexp.MustCompile(`(?i)\bcore\s*(?:i[3579]|ultra\s*[3579])\s*-?\s*(\d{3,5})([a-z]*)`)
	ultraRe     = regexp.MustCompile(`(?i)\bultra\s*[3579]\s+(\d)\d{2}`)
	ryzenRe     = regexp.MustCompile(`(?i)\bryzen\s+(?:threadripper\s+)?(?:pro\s+)?(?:[3579]\s+)?(?:pro\s+)?(\d)\d{3}`)
	ryzenAIRe   = regexp.MustCompile(`(?i)\bryzen\s+ai\b`)
	appleRe     = regexp.MustCompile(`(?i)\b(m\d+)\b`)
)

// amdFamilies — Ryzen'dan oldingi va server AMD oilalari.
type amdFamily struct {
	re   *regexp.Regexp
	name string
}

var amdFamilies = func() []amdFamily {
	var out []amdFamily
	for _, fam := range []string{"Athlon", "FX", "Phenom", "Sempron", "Opteron", "EPYC", "A4", "A6", "A8", "A9", "A10", "A12", "E1", "E2"} {
		name := fam
		if fam != "FX" && len(fam) <= 3 && (fam[0] == 'A' || fam[0] == 'E') {
			name = "A/E-seriya (APU)"
		}
		out = append(out, amdFamily{regexp.MustCompile(`(?i)\b` + fam + `\b`), name})
	}
	return out
}()

// ParseCPU — "Intel(R) Core(TM) i5-8400 CPU @ 2.80GHz" → Intel / "Intel Core 8-avlod" / 8 / "Core i5-8400".
func ParseCPU(model, vendor string) CPU {
	raw := spacesRe.ReplaceAllString(trademarks.ReplaceAllString(model, " "), " ")
	low := strings.ToLower(raw + " " + vendor)
	var c CPU
	switch {
	case strings.Contains(low, "intel"):
		c.Vendor = "Intel"
	case strings.Contains(low, "amd"):
		c.Vendor = "AMD"
	case strings.Contains(low, "apple"):
		c.Vendor = "Apple"
	default:
		c.Vendor = strings.TrimSpace(vendor)
	}

	clean := strings.TrimSpace(spacesRe.ReplaceAllString(cpuNoise.ReplaceAllString(raw, " "), " "))
	for _, prefix := range []string{"Intel ", "AMD ", "Apple "} {
		clean = strings.TrimPrefix(clean, prefix)
	}
	clean = strings.ReplaceAll(clean, " -", "-")         // "FX(tm)-8350" → "FX-8350"
	clean = strings.ReplaceAll(clean, "Core 2", "Core2") // "Core(TM)2 Duo" → bir xil ko'rinish
	clean = strings.ReplaceAll(clean, "Core2", "Core 2")
	c.Model = strings.TrimSpace(clean)

	l := strings.ToLower(c.Model)
	switch c.Vendor {
	case "Intel":
		switch {
		case ultraRe.MatchString(c.Model):
			s, _ := strconv.Atoi(ultraRe.FindStringSubmatch(c.Model)[1])
			c.Gen, c.GenSort = "Intel Core Ultra "+strconv.Itoa(s)+"-seriya", 100+s
		case intelCoreRe.MatchString(c.Model):
			m := intelCoreRe.FindStringSubmatch(c.Model)
			if g := intelGen(m[1], m[2]); g > 0 {
				c.Gen, c.GenSort = "Intel Core "+strconv.Itoa(g)+"-avlod", g
			}
		case strings.Contains(l, "core 2"):
			c.Gen, c.GenSort = "Intel Core 2", 0
		}
		if c.Gen == "" {
			for _, fam := range []string{"Xeon", "Pentium", "Celeron", "Atom"} {
				if strings.Contains(l, strings.ToLower(fam)) {
					c.Gen, c.GenSort = "Intel "+fam, -1
				}
			}
		}
	case "AMD":
		switch {
		case ryzenAIRe.MatchString(c.Model):
			c.Gen, c.GenSort = "AMD Ryzen AI", 100
		case ryzenRe.MatchString(c.Model):
			s, _ := strconv.Atoi(ryzenRe.FindStringSubmatch(c.Model)[1])
			c.Gen, c.GenSort = "AMD Ryzen "+strconv.Itoa(s)+"000", s
		default:
			for _, f := range amdFamilies {
				if f.re.MatchString(c.Model) {
					c.Gen, c.GenSort = "AMD "+f.name, -1
					break
				}
			}
		}
	case "Apple":
		if m := appleRe.FindStringSubmatch(c.Model); m != nil {
			n, _ := strconv.Atoi(m[1][1:])
			c.Gen, c.GenSort = "Apple "+strings.ToUpper(m[1]), n
		}
	}
	return c
}

// intelGen — Core i-seriya model raqamidan avlod:
//
//	650, 920       → 1 (3 xonali)
//	2400 ... 9700  → birinchi raqam
//	1035G1, 1135G7, 1235U, 1335U → 10, 11, 12, 13 (noutbuk: 4 xonali, "1" bilan boshlanadi va harf bilan tugaydi)
//	10400, 12400F, 14700KF       → birinchi ikki raqam
func intelGen(num, suffix string) int {
	switch len(num) {
	case 3:
		return 1
	case 4:
		if num[0] == '1' && suffix != "" && strings.ContainsAny(strings.ToLower(suffix[:1]), "guhpy") {
			g, _ := strconv.Atoi(num[:2])
			return g
		}
		g, _ := strconv.Atoi(num[:1])
		return g
	case 5:
		g, _ := strconv.Atoi(num[:2])
		return g
	}
	return 0
}

// ---------------------------------------------------------------- videokarta

// virtualGPU — masofaviy ulanish va virtual monitor drayverlari (haqiqiy videokarta emas).
var virtualGPU = []string{"remote display", "virtual", "parsec", "vmware", "virtualbox", "citrix", "dameware",
	"radmin", "mirage", "spacedesk", "hyper-v", "indirect display", "displaylink", "rdp", "teamviewer", "anydesk"}

var (
	amdDiscrete   = regexp.MustCompile(`(?i)\b(?:rx\s?\d|r9\b|r7\s+\d{3}\b|pro\s+w\d|firepro|radeon\s+pro|hd\s+\d{4}\b(?:[^dg]|$))`)
	amdIntegrated = regexp.MustCompile(`(?i)radeon(?:\s*\(tm\))?\s+graphics|vega|\br[2-7]\s+graphics|radeon\s+\d{3}m\b|hd\s+\d{4}[dg]\b`)
	intelArcDGPU  = regexp.MustCompile(`(?i)\barc\s+[ab]\d`)
)

// GPU — videokarta: nomi, ishlab chiqaruvchisi, turi (integrated | discrete | "").
type GPU struct{ Model, Vendor, Type string }

// ParseGPU — "NVIDIA GeForce GTX 1050 Ti" → NVIDIA, discrete. ok=false — virtual adapter.
func ParseGPU(model, vendor string) (GPU, bool) {
	name := strings.TrimSpace(spacesRe.ReplaceAllString(trademarks.ReplaceAllString(model, " "), " "))
	low := strings.ToLower(name + " " + vendor)
	for _, v := range virtualGPU {
		if strings.Contains(low, v) {
			return GPU{}, false
		}
	}
	if name == "" {
		return GPU{}, false
	}
	g := GPU{Model: name}
	switch {
	case strings.Contains(low, "nvidia") || strings.Contains(low, "geforce") || strings.Contains(low, "quadro"):
		g.Vendor, g.Type = "NVIDIA", GPUDiscrete
	case strings.Contains(low, "intel"):
		g.Vendor, g.Type = "Intel", GPUIntegrated
		if intelArcDGPU.MatchString(name) {
			g.Type = GPUDiscrete
		}
	case strings.Contains(low, "amd") || strings.Contains(low, "radeon") || strings.Contains(low, "ati "):
		g.Vendor = "AMD"
		switch {
		case amdIntegrated.MatchString(name):
			g.Type = GPUIntegrated
		case amdDiscrete.MatchString(name):
			g.Type = GPUDiscrete
		}
	case strings.Contains(low, "microsoft basic display"):
		g.Vendor = "Microsoft" // drayver o'rnatilmagan — haqiqiy kartani bilib bo'lmaydi
	default:
		g.Vendor = strings.TrimSpace(vendor)
	}
	return g, true
}

func primaryGPU(list []Component) (GPU, bool) {
	var best GPU
	rank := -1
	for _, c := range list {
		g, ok := ParseGPU(c.Model, c.Vendor)
		if !ok {
			continue
		}
		r := map[string]int{GPUDiscrete: 3, GPUIntegrated: 2}[g.Type]
		if g.Vendor == "Microsoft" {
			r = 0
		} else if r == 0 {
			r = 1
		}
		if r > rank {
			best, rank = g, r
		}
	}
	return best, rank >= 0
}

// ---------------------------------------------------------------- RAM va disk

const gib = 1 << 30

func ram(list []Component) (*int, string) {
	var total int64
	types := map[string]int{}
	for _, c := range list {
		total += c.CapacityBytes
		if c.Type != "" {
			types[c.Type]++
		}
	}
	var gb *int
	if total > 0 {
		v := int(math.Round(float64(total) / gib))
		if v == 0 {
			v = 1 // 512 MB va kichik — 1 GB deb ko'rsatiladi
		}
		gb = &v
	}
	return gb, mostCommon(types)
}

var diskRank = map[string]int{protocol.DiskNVMe: 3, protocol.DiskSSD: 2, protocol.DiskHDD: 1}

// disk — asosiy disk: eng tez turdagisi (NVMe > SSD > HDD > noma'lum), teng bo'lsa — kattasi.
// Hajm — ishlab chiqaruvchi yozadigan o'nlik GB (256 GB SSD = 256·10⁹ bayt).
func disk(list []Component) (string, *int) {
	var best *Component
	for i := range list {
		c := &list[i]
		if c.CapacityBytes <= 0 && c.Type == "" {
			continue
		}
		if best == nil || diskRank[c.Type] > diskRank[best.Type] ||
			diskRank[c.Type] == diskRank[best.Type] && c.CapacityBytes > best.CapacityBytes {
			best = c
		}
	}
	if best == nil {
		return "", nil
	}
	var gb *int
	if best.CapacityBytes > 0 {
		v := int(math.Round(float64(best.CapacityBytes) / 1e9))
		gb = &v
	}
	return best.Type, gb
}

func mostCommon(m map[string]int) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if m[keys[i]] != m[keys[j]] {
			return m[keys[i]] > m[keys[j]]
		}
		return keys[i] < keys[j]
	})
	if len(keys) == 0 {
		return ""
	}
	return keys[0]
}
