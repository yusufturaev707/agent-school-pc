// Package analytics — dinamik statistika: istalgan ko'rsatkichni istalgan kesimda va filtr bilan hisoblaydi.
//
// Admin panel "nima" (ko'rsatkich: onlayn ulushi, ish soati, ogohlantirishlar ...),
// "qaysi kesimda" (hudud, OS, RAM hajmi, kun, soat ...) va "qaysi filtr bilan" ekanini yuboradi,
// server shu katalog asosida SQL quradi.
//
// Xavfsizlik: SQL'ga faqat shu fayldagi oldindan yozilgan ifodalar kiradi.
// Foydalanuvchidan kelgan qiymatlar (filtr qiymatlari, sanalar, ID'lar) faqat $1, $2 ...
// parametrlari orqali uzatiladi. Ko'rsatkich yoki kesim ID'si katalogda bo'lmasa — so'rov rad etiladi.
package analytics

import (
	"strings"
)

// Unit — ko'rsatkich qiymatining birligi (admin panel shunga qarab formatlaydi).
type Unit string

const (
	UnitCount   Unit = "count"
	UnitPercent Unit = "percent"
	UnitHours   Unit = "hours"
	UnitGB      Unit = "gb"
)

// source — fakt jadvali. Har bir manbada kompyuter jadvali `d` nomi bilan ulangan bo'ladi,
// shuning uchun joylashuv va qurilma kesimlari hamma manbada ishlaydi.
type source struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	// Snapshot — hozirgi holat (vaqt oralig'i ishlatilmaydi, vaqt kesimlari yo'q).
	Snapshot bool `json:"snapshot"`
	// Soatlik kesim (soat, kun soati) mumkinmi.
	Hourly bool `json:"hourly"`

	from     string   // kunlik (yoki yagona) variant: FROM ...
	time     string   // vaqt ustuni (timestamptz)
	hourFrom string   // soatlik variant (bo'sh — from'ning o'zi yetadi: vaqt ustuni aniq vaqt)
	hourTime string   // soatlik variantdagi vaqt ustuni
	where    []string // doimiy shartlar
}

// metric — ko'rsatkich. expr ichida {day} — kompyuter-kun hisoblash uchun kun ifodasi.
type metric struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Unit   Unit   `json:"unit"`
	Source string `json:"source"`
	Desc   string `json:"desc"`
	expr   string
}

// dimension — kesim (GROUP BY). key/name ichida {t} — manbaning lokal (Toshkent) vaqti.
type dimension struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Group string `json:"group"`
	// Time — vaqt kesimi (snapshot manbalarda ishlamaydi, filtr sifatida ishlatilmaydi).
	Time bool `json:"time"`
	// Hour — soatlik ma'lumot talab qiladi (oraliq ko'pi bilan 31 kun).
	Hour bool `json:"hour"`
	// Sources — faqat shu manbalarda (bo'sh — hamma manbada, chunki `d` har doim bor).
	Sources []string `json:"sources,omitempty"`

	key   string   // guruhlash kaliti (filtr ham shu bo'yicha)
	name  string   // ko'rsatiladigan nom ("" — key'ning o'zi)
	meta  string   // qo'shimcha qiymat (masalan, hudud kodi — xarita uchun)
	joins []string // kerakli qo'shimcha JOIN'lar (joins xaritasidagi kalitlar)
}

const tz = "'Asia/Tashkent'"

var sources = []*source{
	{
		ID: "devices", Label: "Kompyuterlar (hozirgi holat)", Snapshot: true,
		from:  "devices d",
		where: []string{"d.uninstalled_at IS NULL"},
	},
	{
		ID: "uptime", Label: "Ish vaqti", Hourly: true,
		from: "uptime_daily f JOIN devices d ON d.id = f.device_id", time: "f.day",
		hourFrom: "uptime_samples f JOIN devices d ON d.id = f.device_id", hourTime: "f.time",
	},
	{
		ID: "apps", Label: "Dasturlar ishlatilishi", Hourly: true,
		from: "app_usage_daily f JOIN devices d ON d.id = f.device_id", time: "f.day",
		hourFrom: "app_usage_hourly f JOIN devices d ON d.id = f.device_id", hourTime: "f.hour",
	},
	{
		ID: "alerts", Label: "Ogohlantirishlar", Hourly: true,
		from: "device_alerts f JOIN devices d ON d.id = f.device_id", time: "f.occurred_at",
	},
	{
		ID: "power", Label: "Yoqish va o'chirish", Hourly: true,
		from: "power_events f JOIN devices d ON d.id = f.device_id", time: "f.time",
	},
	{
		ID: "connectivity", Label: "Aloqa", Hourly: true,
		from: "status_events f JOIN devices d ON d.id = f.device_id", time: "f.time",
	},
	{
		ID: "updates", Label: "Agent yangilanishlari", Hourly: true,
		from: "agent_update_events f JOIN devices d ON d.id = f.device_id", time: "f.occurred_at",
	},
	{
		ID: "logs", Label: "Agent xatolari", Hourly: true,
		from: "agent_logs f JOIN devices d ON d.id = f.device_id", time: "f.time",
	},
	{
		ID: "software", Label: "O'rnatilgan dasturlar (hozir)", Snapshot: true,
		from:  "installed_software f JOIN devices d ON d.id = f.device_id",
		where: []string{"d.uninstalled_at IS NULL"},
	},
	{
		ID: "hardware", Label: "Hardware komponentlar (hozir)", Snapshot: true,
		from:  "hardware_components f JOIN devices d ON d.id = f.device_id",
		where: []string{"d.uninstalled_at IS NULL", "f.removed_at IS NULL"},
	},
}

var metrics = []*metric{
	// --- hozirgi holat
	{ID: "devices", Label: "Kompyuterlar soni", Unit: UnitCount, Source: "devices",
		Desc: "Tizimga ulangan kompyuterlar", expr: "count(*)"},
	{ID: "online", Label: "Onlayn", Unit: UnitCount, Source: "devices",
		Desc: "Hozir serverga ulangan", expr: "count(*) FILTER (WHERE d.status = 'online')"},
	{ID: "offline", Label: "O'chiq", Unit: UnitCount, Source: "devices",
		Desc: "To'g'ri o'chirilgan", expr: "count(*) FILTER (WHERE d.status = 'offline')"},
	{ID: "no_connection", Label: "Aloqa yo'q", Unit: UnitCount, Source: "devices",
		Desc: "Aloqa kutilmaganda uzilgan: yoniq yoki o'chiqligi noma'lum", expr: "count(*) FILTER (WHERE d.status = 'no_connection')"},
	{ID: "online_pct", Label: "Onlayn ulushi", Unit: UnitPercent, Source: "devices",
		Desc: "Onlayn kompyuterlar foizi",
		expr: "round(100.0 * count(*) FILTER (WHERE d.status = 'online') / NULLIF(count(*), 0), 1)"},
	{ID: "broken", Label: "Buzuq", Unit: UnitCount, Source: "devices",
		Desc: "Admin \"buzuq\" deb belgilagan", expr: "count(*) FILTER (WHERE d.condition = 'broken')"},

	// --- ish vaqti
	{ID: "uptime_hours", Label: "Ish soati (jami)", Unit: UnitHours, Source: "uptime",
		Desc: "Kompyuterlar yoniq bo'lgan vaqt yig'indisi", expr: "round(sum(f.seconds) / 3600.0, 1)"},
	{ID: "active_devices", Label: "Faol kompyuterlar", Unit: UnitCount, Source: "uptime",
		Desc: "Oraliqda kamida bir marta yoqilgan", expr: "count(DISTINCT f.device_id)"},
	{ID: "avg_uptime_hours", Label: "O'rtacha kunlik ish soati", Unit: UnitHours, Source: "uptime",
		Desc: "Bir kompyuter yoqilgan kunda o'rtacha necha soat ishlagan",
		expr: "round(sum(f.seconds) / 3600.0 / NULLIF(count(DISTINCT (f.device_id, {day})), 0), 2)"},

	// --- dasturlar
	{ID: "app_hours", Label: "Dasturda ishlangan soat", Unit: UnitHours, Source: "apps",
		Desc: "Faol oynada o'tkazilgan vaqt", expr: "round(sum(f.seconds) / 3600.0, 1)"},
	{ID: "app_devices", Label: "Dastur ishlatgan kompyuterlar", Unit: UnitCount, Source: "apps",
		expr: "count(DISTINCT f.device_id)"},
	{ID: "apps_count", Label: "Turli dasturlar soni", Unit: UnitCount, Source: "apps",
		expr: "count(DISTINCT f.app_name)"},

	// --- ogohlantirishlar
	{ID: "alerts", Label: "Ogohlantirishlar", Unit: UnitCount, Source: "alerts", expr: "count(*)"},
	{ID: "open_alerts", Label: "Hal qilinmagan ogohlantirishlar", Unit: UnitCount, Source: "alerts",
		expr: "count(*) FILTER (WHERE f.resolved_at IS NULL)"},
	{ID: "alert_devices", Label: "Ogohlantirishli kompyuterlar", Unit: UnitCount, Source: "alerts",
		expr: "count(DISTINCT f.device_id)"},

	// --- yoqish / o'chirish
	{ID: "boots", Label: "Yoqishlar", Unit: UnitCount, Source: "power",
		expr: "count(*) FILTER (WHERE f.kind = 'boot')"},
	{ID: "shutdowns", Label: "To'g'ri o'chirishlar", Unit: UnitCount, Source: "power",
		expr: "count(*) FILTER (WHERE f.kind = 'shutdown')"},
	{ID: "unclean_shutdowns", Label: "Kutilmagan o'chishlar", Unit: UnitCount, Source: "power",
		Desc: "Tok o'chishi yoki qotib qolish", expr: "count(*) FILTER (WHERE f.kind = 'unclean_shutdown')"},

	// --- aloqa
	{ID: "disconnects", Label: "Aloqa uzilishlari", Unit: UnitCount, Source: "connectivity",
		expr: "count(*) FILTER (WHERE f.status = 'no_connection')"},

	// --- yangilanishlar
	{ID: "updates_installed", Label: "O'rnatilgan yangilanishlar", Unit: UnitCount, Source: "updates",
		expr: "count(*) FILTER (WHERE f.result = 'installed')"},
	{ID: "updates_rolled_back", Label: "Rollback'lar", Unit: UnitCount, Source: "updates",
		expr: "count(*) FILTER (WHERE f.result = 'rolled_back')"},
	{ID: "updates_failed", Label: "Muvaffaqiyatsiz yangilanishlar", Unit: UnitCount, Source: "updates",
		expr: "count(*) FILTER (WHERE f.result = 'failed')"},

	// --- agent xatolari
	{ID: "agent_errors", Label: "Agent xatolari", Unit: UnitCount, Source: "logs", expr: "count(*)"},

	// --- o'rnatilgan dasturlar
	{ID: "software_devices", Label: "Dastur o'rnatilgan kompyuterlar", Unit: UnitCount, Source: "software",
		expr: "count(DISTINCT f.device_id)"},
	{ID: "software_installs", Label: "O'rnatishlar soni", Unit: UnitCount, Source: "software", expr: "count(*)"},

	// --- hardware
	{ID: "components", Label: "Komponentlar soni", Unit: UnitCount, Source: "hardware", expr: "count(*)"},
	{ID: "hw_devices", Label: "Komponentli kompyuterlar", Unit: UnitCount, Source: "hardware",
		expr: "count(DISTINCT f.device_id)"},
	{ID: "capacity_gb", Label: "Umumiy hajm (GB)", Unit: UnitGB, Source: "hardware",
		Desc: "RAM yoki disk hajmi (komponent turi bo'yicha filtrlang)",
		expr: "round(sum(f.capacity_bytes) / 1073741824.0, 1)"},
}

// joins — kesimlar uchun qo'shimcha JOIN'lar (shu tartibda qo'shiladi).
var joinOrder = []string{"region", "district", "school", "hw"}

var joins = map[string]string{
	"region":   "JOIN regions r ON r.id = d.region_id",
	"district": "JOIN districts ds ON ds.id = d.district_id",
	"school":   "JOIN schools sc ON sc.id = d.school_id",
	// Uskuna profili — komponentlardan oldindan hisoblangan (internal/server/hwprofile)
	"hw": "LEFT JOIN device_hw_profile hp ON hp.device_id = d.id",
}

// unknown — bo'sh matnli qiymat "Noma'lum" bo'lib ko'rinadi (filtr kaliti ham shu).
func unknown(col string) string { return "coalesce(nullif(" + col + ", ''), 'Noma''lum')" }

var dimensions = buildDimensions()

func buildDimensions() []*dimension {
	hw := []string{"hw"}
	return []*dimension{
		// --- joylashuv
		{ID: "region", Label: "Hudud", Group: "Joylashuv", key: "d.region_id", name: "r.name", meta: "r.code", joins: []string{"region"}},
		{ID: "district", Label: "Tuman", Group: "Joylashuv", key: "d.district_id", name: "ds.name", joins: []string{"district"}},
		{ID: "school", Label: "Maktab", Group: "Joylashuv", key: "d.school_id", name: "sc.name", joins: []string{"school"}},

		// --- qurilma
		{ID: "status", Label: "Holat", Group: "Qurilma", key: "d.status",
			name: "CASE d.status WHEN 'online' THEN 'Onlayn' WHEN 'offline' THEN 'O''chiq' ELSE 'Aloqa yo''q' END"},
		{ID: "condition", Label: "Texnik holat", Group: "Qurilma", key: "d.condition",
			name: "CASE d.condition WHEN 'working' THEN 'Ishchi' ELSE 'Buzuq' END"},
		{ID: "os", Label: "OS oilasi", Group: "Qurilma", key: "d.os",
			name: "CASE d.os WHEN 'windows' THEN 'Windows' WHEN 'linux' THEN 'Linux' ELSE 'macOS' END"},
		// "Windows 11 Pro 26H2 (build 26300)" → "Windows 11"; "Ubuntu 22.04.4 LTS" → "Ubuntu 22.04"; "macOS 14.5" → "macOS 14"
		{ID: "os_name", Label: "Operatsion tizim", Group: "Qurilma", key: "CASE d.os " +
			"WHEN 'windows' THEN coalesce(substring(d.os_version FROM '^(Windows(?: Server)? \\S+)'), 'Windows') " +
			"WHEN 'macos' THEN coalesce(substring(d.os_version FROM '^(macOS \\d+)'), 'macOS') " +
			"ELSE coalesce(substring(d.os_version FROM '^([^0-9]*[0-9]+(?:\\.[0-9]+)?)'), nullif(d.os_version, ''), 'Linux') END"},
		{ID: "os_version", Label: "OS versiyasi", Group: "Qurilma", key: "coalesce(nullif(d.os_version, ''), 'Noma''lum')"},
		{ID: "agent_version", Label: "Agent versiyasi", Group: "Qurilma", key: "coalesce(nullif(d.agent_version, ''), 'Noma''lum')"},
		{ID: "camera", Label: "Kamera", Group: "Qurilma", joins: hw,
			key:  "CASE hp.has_camera WHEN TRUE THEN 'yes' WHEN FALSE THEN 'no' ELSE 'unknown' END",
			name: "CASE hp.has_camera WHEN TRUE THEN 'Bor' WHEN FALSE THEN 'Yo''q' ELSE 'Noma''lum' END"},

		// --- uskuna (device_hw_profile). Kalit — filtr qiymati; meta — tartiblash uchun.
		{ID: "cpu_vendor", Label: "Protsessor ishlab chiqaruvchisi", Group: "Uskuna", key: unknown("hp.cpu_vendor"), joins: hw},
		{ID: "cpu_gen", Label: "Protsessor avlodi", Group: "Uskuna", key: unknown("hp.cpu_gen"),
			meta: "coalesce(hp.cpu_vendor, '') || ':' || lpad((coalesce(hp.cpu_gen_sort, -1) + 10)::text, 4, '0')", joins: hw},
		{ID: "cpu_model", Label: "Protsessor modeli", Group: "Uskuna", key: unknown("hp.cpu_model"), joins: hw},
		{ID: "gpu_model", Label: "Videokarta", Group: "Uskuna", key: unknown("hp.gpu_model"), joins: hw},
		{ID: "gpu_type", Label: "Videokarta turi", Group: "Uskuna", key: unknown("hp.gpu_type"), joins: hw,
			name: "CASE hp.gpu_type WHEN 'integrated' THEN 'Integratsiyalashgan' WHEN 'discrete' THEN 'Diskret' ELSE 'Noma''lum' END"},
		{ID: "ram_size", Label: "RAM hajmi", Group: "Uskuna", key: "coalesce(hp.ram_gb, 0)", joins: hw,
			name: "CASE WHEN hp.ram_gb IS NULL THEN 'Noma''lum' ELSE hp.ram_gb || ' GB' END"},
		{ID: "ram_type", Label: "RAM turi", Group: "Uskuna", key: unknown("hp.ram_type"), joins: hw},
		{ID: "disk_type", Label: "Disk turi", Group: "Uskuna", key: unknown("hp.disk_type"), joins: hw,
			name: "CASE hp.disk_type WHEN 'NVMe' THEN 'NVMe SSD' WHEN 'SSD' THEN 'SSD' WHEN 'HDD' THEN 'HDD' ELSE 'Noma''lum' END"},
		{ID: "disk_size", Label: "Disk hajmi", Group: "Uskuna", key: "coalesce(hp.disk_gb, 0)", joins: hw,
			name: "CASE WHEN hp.disk_gb IS NULL THEN 'Noma''lum' WHEN hp.disk_gb >= 1000 THEN " +
				"trim(trailing '.' FROM trim(trailing '0' FROM round(hp.disk_gb / 1000.0, 1)::text)) || ' TB' ELSE hp.disk_gb || ' GB' END"},

		// --- vaqt
		{ID: "day", Label: "Kun", Group: "Vaqt", Time: true, key: "to_char(date_trunc('day', {t}), 'YYYY-MM-DD')"},
		{ID: "week", Label: "Hafta", Group: "Vaqt", Time: true, key: "to_char(date_trunc('week', {t}), 'YYYY-MM-DD')"},
		{ID: "month", Label: "Oy", Group: "Vaqt", Time: true, key: "to_char(date_trunc('month', {t}), 'YYYY-MM')"},
		{ID: "weekday", Label: "Hafta kuni", Group: "Vaqt", Time: true, key: "extract(isodow FROM {t})::int",
			name: "(ARRAY['Dushanba','Seshanba','Chorshanba','Payshanba','Juma','Shanba','Yakshanba'])[extract(isodow FROM {t})::int]"},
		{ID: "hour", Label: "Soat (sana bilan)", Group: "Vaqt", Time: true, Hour: true,
			key: "to_char(date_trunc('hour', {t}), 'YYYY-MM-DD\"T\"HH24:00')"},
		{ID: "hour_of_day", Label: "Kun soati", Group: "Vaqt", Time: true, Hour: true, key: "extract(hour FROM {t})::int",
			name: "lpad(extract(hour FROM {t})::int::text, 2, '0') || ':00'"},

		// --- manbaga xos
		{ID: "app", Label: "Dastur", Group: "Dastur", Sources: []string{"apps"}, key: "f.app_name"},
		{ID: "software_name", Label: "O'rnatilgan dastur", Group: "Dastur", Sources: []string{"software"}, key: "f.name"},
		{ID: "software_publisher", Label: "Dastur ishlab chiqaruvchisi", Group: "Dastur", Sources: []string{"software"},
			key: "coalesce(nullif(f.publisher, ''), 'Noma''lum')"},
		{ID: "alert_category", Label: "Ogohlantirish toifasi", Group: "Ogohlantirish", Sources: []string{"alerts"}, key: "f.category",
			name: "CASE f.category WHEN 'hardware' THEN 'Hardware o''zgarishi' WHEN 'tamper' THEN 'Himoya buzilishi' WHEN 'update' THEN 'Yangilanish' ELSE f.category END"},
		{ID: "alert_kind", Label: "Ogohlantirish turi", Group: "Ogohlantirish", Sources: []string{"alerts"}, key: "f.kind"},
		{ID: "power_kind", Label: "Hodisa turi", Group: "Hodisa", Sources: []string{"power"}, key: "f.kind",
			name: "CASE f.kind WHEN 'boot' THEN 'Yoqildi' WHEN 'shutdown' THEN 'O''chirildi' WHEN 'sleep' THEN 'Uxladi' WHEN 'wake' THEN 'Uyg''ondi' " +
				"WHEN 'unclean_shutdown' THEN 'Kutilmagan o''chish' WHEN 'agent_start' THEN 'Agent ishga tushdi' WHEN 'agent_stop' THEN 'Agent to''xtadi' ELSE f.kind END"},
		{ID: "disconnect_reason", Label: "Holat sababi", Group: "Hodisa", Sources: []string{"connectivity"}, key: "coalesce(nullif(f.reason, ''), 'Noma''lum')"},
		{ID: "update_result", Label: "Yangilanish natijasi", Group: "Yangilanish", Sources: []string{"updates"}, key: "f.result",
			name: "CASE f.result WHEN 'installed' THEN 'O''rnatildi' WHEN 'rolled_back' THEN 'Rollback' ELSE 'Xato' END"},
		{ID: "update_version", Label: "Yangi versiya", Group: "Yangilanish", Sources: []string{"updates"}, key: "f.to_version"},
		{ID: "hw_kind", Label: "Komponent turi", Group: "Hardware", Sources: []string{"hardware"}, key: "f.kind",
			name: "CASE f.kind WHEN 'cpu' THEN 'Protsessor' WHEN 'ram' THEN 'RAM' WHEN 'disk' THEN 'Disk' WHEN 'gpu' THEN 'Videokarta' " +
				"WHEN 'motherboard' THEN 'Ona plata' WHEN 'nic' THEN 'Tarmoq kartasi' ELSE f.kind END"},
		{ID: "hw_model", Label: "Komponent modeli", Group: "Hardware", Sources: []string{"hardware"}, key: "coalesce(nullif(f.model, ''), 'Noma''lum')"},
		{ID: "hw_vendor", Label: "Ishlab chiqaruvchi", Group: "Hardware", Sources: []string{"hardware"}, key: "coalesce(nullif(f.vendor, ''), 'Noma''lum')"},
	}
}

var (
	sourceByID = index(sources, func(s *source) string { return s.ID })
	metricByID = index(metrics, func(m *metric) string { return m.ID })
	dimByID    = index(dimensions, func(d *dimension) string { return d.ID })
)

func index[T any](items []T, id func(T) string) map[string]T {
	m := make(map[string]T, len(items))
	for _, it := range items {
		m[id(it)] = it
	}
	return m
}

// Catalog — admin panel shu ro'yxatdan konstruktor quradi.
type Catalog struct {
	Sources    []*source    `json:"sources"`
	Metrics    []*metric    `json:"metrics"`
	Dimensions []*dimension `json:"dimensions"`
}

func GetCatalog() Catalog {
	return Catalog{Sources: sources, Metrics: metrics, Dimensions: dimensions}
}

// supports — kesim shu manbada ishlaydimi.
func (d *dimension) supports(s *source) bool {
	if d.Time && s.Snapshot {
		return false
	}
	if d.Hour && !s.Hourly {
		return false
	}
	if len(d.Sources) == 0 {
		return true
	}
	for _, id := range d.Sources {
		if id == s.ID {
			return true
		}
	}
	return false
}

// sqlString — katalogdagi doimiy matnni SQL literaliga aylantiradi (apostrof ikkilanadi).
// Faqat shu fayldagi matnlar uchun: foydalanuvchi qiymatlari doim parametr orqali uzatiladi.
func sqlString(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}
