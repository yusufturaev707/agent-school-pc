# Maktab kompyuterlari nazorat tizimi

O'zbekistondagi maktab kompyuterlarini (100 000 – 500 000 ta) markazdan kuzatish tizimi:
hardware inventari, yoqilgan/o'chirilgan vaqtlar, dasturlar ishlatilishi va
Respublika → Viloyat → Tuman → Maktab kesimidagi statistika.

Agent **ochiq ishlaydi**: xizmat nomi rost ("School Device Agent"), jarayon
yashirilmaydi. U faqat oddiy foydalanuvchi to'xtata yoki o'chira olmasligi
uchun himoyalangan. O'chirish uchun administrator huquqi **va** markaz bergan
bir martalik kod kerak. Oyna sarlavhalari, klaviatura yoki ekran ma'lumotlari
**yig'ilmaydi**. Faqat faol dastur nomi va vaqti yig'iladi.

```
┌─────────────── Maktab kompyuteri ───────────────┐            ┌──────────────── Server (bitta domen) ────────────────┐
│ Guardian (LocalSystem/root, tarmoqsiz)          │            │  nginx :443                                          │
│   watchdog · update · ACL himoya · Helper ishga │            │   ├─ /              admin panel (React, statik)      │
│        ▲ IPC (pipe/socket, ACL bilan)           │  WSS       │   ├─ /api/...       ─┐                               │
│ Collector (NT SERVICE\SchoolAgent / school-agent)├──────────►│   ├─ /ws/agent      ─┼─► school-server (Go, :5008)   │
│   inventar · power · bufer (bbolt) · WebSocket  │  HTTPS     │   └─ /ws/dashboard  ─┘     │            │            │
│        ▲ IPC                                    ├──────────►│                    PostgreSQL+Timescale   Redis       │
│ Helper (foydalanuvchi sessiyasida)              │            │                    (tarix, statistika)   (jonli holat)│
│   faol dastur + harakatsizlik                   │            │                                                      │
└─────────────────────────────────────────────────┘            └──────────────────────────────────────────────────────┘
```

Agent serverga bitta doimiy **WebSocket (WSS)** ulanishi ochadi: heartbeat, hodisalar, inventar shu
ulanish orqali ketadi, server esa `ack` va imzolangan buyruqlarni shu ulanish orqali yuboradi.
MQTT broker yoki alohida worker yo'q: hamma narsani bitta Go binary bajaradi.

## Papkalar

| Papka | Nima bor |
|---|---|
| [`cmd/server`](cmd/server) | `school-server`: REST API, WebSocket'lar, ingest (bitta binary) |
| [`cmd/agent`](cmd/agent), [`cmd/guardian`](cmd/guardian) | Agent (Collector + Helper) va Guardian |
| [`cmd/signtool`](cmd/signtool) | Update relizlarini Ed25519 bilan imzolash |
| [`pkg/protocol`](pkg/protocol) | Agent ↔ server umumiy protokoli: xabarlar, ULID, imzolar |
| [`internal/server`](internal/server) | Server paketlari (pastda) |
| [`internal/agent`](internal/agent) | Agent paketlari |
| [`migrations`](migrations) | goose migratsiyalari (binary ichiga joylanadi) |
| [`web`](web) | Admin panel: React + TypeScript (Vite) |
| [`installer`](installer) | Inno Setup (Windows), deb/rpm (nfpm), macOS pkg |
| [`deploy`](deploy) | nginx, systemd, config namunasi, `update.sh` |
| [`docs`](docs) | O'rnatish, build va protokol hujjatlari |

Server paketlari:

| Paket | Vazifasi |
|---|---|
| `ws` | `/ws/agent` (har ulanish: o'qish + yozish goroutine'lari, ulanishlar menejeri) va `/ws/dashboard` |
| `ingest` | hodisalarni paket qilib yozish (`COPY`, 1 s yoki 5000 ta), `ack` faqat DB'ga yozilgandan keyin |
| `presence` | online / offline (o'chirilgan yoki uyquda) / no_connection (yoniq yoki o'chiqligi noma'lum): Redis TTL kalitlari, heartbeat pipeline, sweeper |
| `commands` | buyruqlar navbati va Redis pub/sub (`commands:{device_id}`) |
| `api` | REST API (`net/http` ServeMux) |
| `store` | pgx pool, migratsiyalar; `store/queries/*.sql` dan sqlc generatsiya qilgan kod (`store/db`) |
| `auth` | JWT, bcrypt, device token, Ed25519 imzolovchi, ierarxiya bo'yicha ruxsatlar |
| `analytics` | dinamik statistika: ko'rsatkichlar × kesimlar katalogi, xavfsiz SQL quruvchi |
| `rollout`, `timeline` | staged rollout hisobi, kunlik on/off timeline |
| `config` | YAML + `SCHOOL_*` environment sozlamalari |

## Admin panel

Dizayn — Material Design 3 uslubida, yorug' va qorong'i mavzu (o'ng yuqorida almashtiriladi, tanlov eslab qolinadi).
Telefon (390px) dan 4K / keng (3440px) monitorgacha moslashadi: shrift va oraliqlar ekran kengligiga qarab silliq
kattalashadi (`rem` + `clamp`), 1500px dan tor ekranda yon menyu ixcham holatda ochiladi.
Tashqi CDN va shrift ishlatilmaydi. Yagona tashqi manba — xaritaning fon qatlami (OpenFreeMap, pastda);
internet bo'lmasa xarita fonsiz ishlaydi, qolgan hamma narsa ichki tarmoqda to'liq ishlaydi.

| Bo'lim | Nima bor |
|---|---|
| Xarita | O'zbekiston: viloyat, tuman, maktab, kompyuter; 2D / 3D; qatlamlarni yoqish-o'chirish (pastda) |
| Tumanlar | barcha tumanlar xaritada (rang — onlayn ulush, aloqa yo'q, o'chiq yoki kompyuterlar soni; 2D / 3D), tanlangan tuman kartasi (holat, xavflar, e'tibor talab maktablar) va saralanadigan reyting jadvali, CSV. Viloyat bo'yicha filtr; respublika va viloyat adminlari uchun |
| Maktablar | maktablar xaritada nuqta bo'lib (rang — kompyuterlarining hozirgi holati, joylashuvi kiritilmagani — taxminiy), filtrlar (viloyat, tuman, holat, joylashuv, xavfi bor, qidiruv) xaritaga ham, ro'yxatga ham qo'llanadi; tanlangan maktab kartasi, CSV |
| Umumiy panel | hozir onlayn (jonli), maktablar qamrovi, KPI, kun davomida faollik (bugun / kecha), tizim salomatligi (agent versiyalari), hududlar xaritasi va reytingi, dasturlar, OT (eskirganlari ogohlantirish bilan), qurilmalar holati, uskuna o'zgarishlari, e'tibor talab qiladigan maktablar (CSV), jonli hodisalar. Holat — 30 soniyada va jonli xabarda, grafiklar — 5 daqiqada yangilanadi; davr URL'da (`?range=`) |
| Boshqaruv markazi | rahbar uchun bir qarashda: bazadagi haqiqiy sonlardan qoida bo'yicha tuzilgan xulosalar (eng faol / eng past hudud, ogohlantirishlar o'sishi, buzilgan himoya, eskirgan OT, eski agent), "hozir ishlayapti" halqasi, hududlar reytingi (eng yaxshi / eng past / alifbo) va tanlangan hudud tafsiloti ("asosiy muammo"), xavfsizlik indeksi (tekshiruvlar o'rtachasi), hal qilinmagan ogohlantirishlar turi bo'yicha, jonli agent oqimi. Doira (respublika → viloyat → tuman → maktab) foydalanuvchi huquqiga qarab; 30 soniyada yangilanadi |
| Tahlil | **hisobot konstruktori** — istalgan ko'rsatkichni istalgan kesimda (pastda) |
| Hududlar | respublika → viloyat → tuman → maktab → kompyuterlar; xarita, saralanadigan jadval, CSV |
| Tuzilmani boshqarish | viloyat, tuman, maktab qo'shish / tahrirlash / ko'chirish / o'chirish (pastda) |
| Kompyuterlar | uskuna va holat bo'yicha faset filtrlar (pastda), xarita, jadval, CSV, tezkor ko'rish, kartochka |
| Xavflar | ogohlantirishlar ro'yxati xavf darajasi bilan (kritik / yuqori / o'rta / past — turidan qat'iy qoida bo'yicha), filtrlar (daraja, holat, toifa, hudud, qidiruv — URL'da), hududlar xaritasi, turlari, eng ko'p xavfli maktablar, tafsilot oynasi (oldingi / yangi komponent, versiya, sabab) va "hal qilindi", kunlik dinamika, CSV |
| Loglar | barcha hodisalar (holat o'zgarishi, ogohlantirish, agent logi) bitta jurnalda: darajalar bo'yicha jami, vaqt gistogrammasi, filtrlar (daraja, tur, hudud, vaqt, qidiruv), tafsilot oynasi, "yana yuklash", CSV; jonli rejim — 15 soniyada va jonli xabarda |
| Yangilanishlar | relizlar va bosqichma-bosqich tarqatish (faqat respublika) |
| Foydalanuvchilar | o'z doirasidagi foydalanuvchilar: qo'shish (login, boshlang'ich parol — tasodifiy yaratish mumkin), rol va doira (viloyat → tuman → maktab zanjiri) berish, bloklash, parolni tiklash, o'chirish; filtrlar va oxirgi kirish vaqti (pastda) |
| Rollar va ruxsatlar | rollar kartalari va ruxsatlar matritsasi (qatorlar — ruxsatlar, ustunlar — rollar): katakni bosib ruxsat berish yoki olish, qo'shimcha rol yaratish (boshqa roldan andoza bilan), o'chirish (pastda) |

Menyu, sahifalar va tugmalar foydalanuvchi ruxsatlariga qarab ko'rinadi; ruxsati yo'q sahifaga kirilsa,
foydalanuvchi o'zi ocha oladigan birinchi sahifaga yo'naltiriladi. Chap pastdagi ism — profil va parolni almashtirish.

Global qidiruv: `Ctrl K`. Hamma jadvallarni CSV'ga yuklab olish mumkin (Excel o'zbekcha harflarni to'g'ri ochadi).

### Tahlil (dinamik statistika)

Foydalanuvchi uchta narsani tanlaydi: **ko'rsatkich** (onlayn ulushi, ish soati, dastur vaqti, ogohlantirishlar,
kutilmagan o'chishlar, RAM hajmi ...), **kesim** (hudud, tuman, maktab, OS, CPU, RAM/disk hajmi, agent versiyasi,
kun, hafta, oy, hafta kuni, kun soati, dastur ...) va **filtr + davr**. Natija — avtomatik tanlangan grafik
(chiziqli, ustunli, xarita, halqa, issiqlik xaritasi) va jadval. Hudud yoki tumanni bossangiz — bir pog'ona ichkariga.
Hisobot holati URL'da: havolani yuborsangiz, hamkasbingiz aynan shu hisobotni ko'radi; brauzerda saqlab ham qo'yiladi.

API: `GET /api/analytics/catalog`, `POST /api/analytics/query`, `GET /api/analytics/values?dim=...`
(hammasi foydalanuvchi doirasi bilan cheklanadi; `?level=&id=` bilan tor doira tanlash mumkin).

**Yangi ko'rsatkich qo'shish** — faqat [`internal/server/analytics/catalog.go`](internal/server/analytics/catalog.go):

```go
{ID: "night_boots", Label: "Tunda yoqishlar", Unit: UnitCount, Source: "power",
    expr: "count(*) FILTER (WHERE f.kind = 'boot' AND extract(hour FROM f.time AT TIME ZONE 'Asia/Tashkent') < 6)"},
```

Admin panel uni avtomatik ko'radi (frontendni o'zgartirish shart emas). SQL'ga faqat katalogdagi ifodalar kiradi,
foydalanuvchi qiymatlari doim `$1, $2 ...` parametrlari orqali — SQL injection mumkin emas.
`go test ./internal/server/e2e` katalogdagi har bir ko'rsatkich va kesim SQL'ini haqiqiy bazada tekshiradi.

### Kompyuterlar: uskuna filtrlari

Filtrlar: hudud, tuman, holat, texnik holat, operatsion tizim (Windows 10 / 11, Ubuntu 22.04 ...),
protsessor ishlab chiqaruvchisi (Intel / AMD / Apple ...), protsessor avlodi ("Intel Core 8-avlod",
"AMD Ryzen 5000", "Intel Celeron" ...), protsessor modeli, videokarta va uning turi (integratsiyalashgan /
diskret), RAM hajmi va turi (DDR3 / DDR4 / DDR5 ...), disk turi (NVMe / SSD / HDD) va hajmi, kamera (bor / yo'q).
Bir bo'lim ichida bir nechta qiymat — "yoki", bo'limlar orasida — "va". Har bo'limdagi raqam: qolgan
filtrlar saqlangan holda shu qiymatni tanlasangiz nechta kompyuter chiqishi. Tanlov URL'da saqlanadi.

* Agent xom nomlarni yuboradi (`Intel(R) Core(TM) i5-8400 CPU @ 2.80GHz`), avlod va turni **server**
  aniqlaydi (`internal/server/hwprofile`) va `device_hw_profile` jadvaliga yozadi. Qoida o'zgarsa
  (`hwprofile.Logic` oshiriladi) — server ishga tushganda profillar fonda qayta hisoblanadi, agentlarni
  yangilash shart emas.
* RAM turi, disk turi va kamera faqat **shu o'zgarishdan keyin build qilingan agent**dan keladi. Eski agentli kompyuterlarda bu maydonlar
  "Noma'lum" (kamera — "Agent tekshirmagan"); agent yangilangach birinchi inventarda (≤ 1 soat) to'ladi.
* **Tartib muhim:** avval serverni, keyin agentlarni yangilang. Eski server `camera` komponentini
  tanimaydi va yangi agentning butun inventarini rad etadi.
* "Eskirgan protsessor" — Windows 11 talabiga mos kelmaydiganlar: Intel Core 7-avlod va undan eski,
  Core 2; AMD Ryzen 1000 va undan oldingilar. Pentium / Celeron / Athlon hisobga olinmaydi (modelga bog'liq).
* Kompyuterning xaritadagi joyi — maktab joylashuvi.

### Tuzilmani boshqarish (viloyat / tuman / maktab)

`/org` sahifasi — "Hududlar" kabi pog'onama-pog'ona: viloyatlar → tumanlar → maktablar jadvali, qidiruv,
qo'shish, tahrirlash va o'chirish.

Kiritish oynasi (`web/src/pages/OrgForm.tsx`):

- istalgan pog'onadan turib viloyat, tuman yoki maktab qo'shsa bo'ladi — viloyat va tuman shu oynada tanlanadi;
- viloyat va tuman nomi rasmiy ro'yxatdan (`web/public/geo`) taklif qilinadi, kodi (tuman uchun SOATO) o'zi to'ladi;
- maktab raqami yozilsa — to'liq nomi, tumanda hali yo'q raqamlar va kod (`1703209-77` yoki tumandagi mavjud
  uslub, masalan `AND-012`) taklif qilinadi. Takliflar majburiy emas;
- maktab joyi xaritada bosib yoki Google Maps / Yandex koordinatasini qo'yib belgilanadi;
- "Saqlab, yana qo'shish" — oyna yopilmaydi, ketma-ket kiritish uchun.

`org.manage` ruxsati kerak; nimani o'zgartira olishi foydalanuvchi darajasiga bog'liq:

| Daraja | Nima qila oladi |
|---|---|
| Respublika | hammasi: viloyat, tuman, maktab; tuman va maktabni boshqa viloyatga ko'chirish |
| Viloyat | o'z viloyatida tuman va maktab; maktabni viloyat ichida boshqa tumanga ko'chirish |
| Tuman | o'z tumanida maktab |
| Maktab | tuzilmani o'zgartirmaydi (menyuda ko'rinmaydi) |

- **O'chirish** faqat ichi bo'sh bo'lsa: tuman, maktab, kompyuter yoki foydalanuvchi bor bo'lsa server rad etadi
  (409) va nima xalaqit berayotganini aytadi — tasodifan ma'lumot yo'qolmaydi.
- **Ko'chirish:** maktab boshqa tumanga o'tkazilsa, uning kompyuterlari ham (statistika uchun saqlanadigan
  tuman/viloyat ID'lari) shu tranzaksiyada yangilanadi.
- **Kodlar:** viloyat — kichik lotin harflari (`andijon`; xarita shu bilan topadi), tuman — SOATO kodi tavsiya
  etiladi (`1703202` — xaritadagi chegaraga avtomatik bog'lanadi), maktab — masalan `AND-001`. Takroriy kod — 409.
- Har o'zgarish server jurnaliga yoziladi: `tuzilma o'zgardi user=... action=create|update|delete ...`.

API: `GET /api/org/children?level=&id=`, `POST|PUT|DELETE /api/org/{regions|districts|schools}[/{id}]`.

### Foydalanuvchilar, rollar va ruxsatlar

Har bir foydalanuvchida ikki narsa bor:

* **Daraja va doira** — QAYERNI ko'radi: respublika, yoki biriktirilgan viloyat / tuman / maktab. Doira barcha
  so'rovlarda serverda qo'llanadi: kompyuterlar ro'yxati, kartochka, xarita nuqtalari, statistika, hodisalar,
  ogohlantirishlar, foydalanuvchilar. Viloyat mas'uli boshqa viloyat kompyuterini ID bilan ochsa ham — 403.
* **Rol** — NIMA qila oladi: ruxsatlar to'plami. Rolning darajasi bor va foydalanuvchiga faqat shu darajadagi
  doira bilan beriladi (bazada `(role_id, role) → roles(id, level)` tashqi kaliti buni kafolatlaydi).

Tizim rollari (migratsiya `00008` yaratadi; nomi va tavsifi o'zgartiriladi, darajasi o'zgarmaydi, o'chirilmaydi):

| Rol | Daraja | Ruxsatlar |
|---|---|---|
| Tizim administratori | respublika | hammasi (18). Har doim hammasi — kodda majburlanadi, ruxsatlari qulflangan |
| Respublika boshqaruvchisi | respublika | hammasi, **rollarni boshqarish** va **agent relizlarini boshqarish**dan tashqari (16) |
| Viloyat mas'uli | viloyat | monitoring, tahlil, xarita, kompyuterlar (ko'rish, dasturlar, holat, buyruq, o'chirish kodi), xavflar va ularni hal qilish, loglar, tuzilma, maktab joylashuvi, foydalanuvchilar (15) |
| Tuman mas'uli | tuman | viloyat mas'uli kabi, lekin **buyruq yuborish** va **agentni o'chirish kodi**siz (13) |
| Maktab mas'uli | maktab | monitoring, tahlil, xarita, kompyuterlar (ko'rish, dasturlar, holatini belgilash), xavflar va ularni hal qilish, loglar (9) |

Ruxsatlar (`internal/server/auth/permissions.go`): `dashboard.view`, `analytics.view`, `map.view`,
`schools.location`, `org.manage`, `devices.view`, `devices.software`, `devices.edit`, `devices.command`,
`devices.uninstall`, `alerts.view`, `alerts.resolve`, `events.view`, `users.view`, `users.manage`, `roles.manage`,
`updates.view`, `updates.manage`. Ba'zilari boshqasini talab qiladi (masalan, buyruq yuborish — kompyuterlarni
ko'rishni; xarita — monitoringni, chunki xarita yig'ma ko'rsatkichlar bilan bo'yaladi); `roles.manage`,
`updates.*` faqat respublika darajasidagi rolga beriladi. Server rolni saqlashda buni tekshiradi, admin panel
matritsasi bog'liqlarini avtomatik qo'shadi yoki olib tashlaydi.

Eslatma: monitoring va tahlil ruxsatlari faqat **yig'ma** ma'lumot beradi (sonlar, foizlar, reytinglar). Alohida
kompyuterlar ro'yxati va kartochkasi uchun `devices.view` kerak.

Imtiyoz oshirishdan himoya (`internal/server/auth/policy.go`):

* foydalanuvchi faqat o'z doirasidagi (o'zi va undan pastdagi) foydalanuvchilarni boshqaradi;
* o'zida yo'q ruxsatli rolni bera olmaydi va bunday rolli foydalanuvchini tahrirlay olmaydi;
* o'zini foydalanuvchilar bo'limi orqali tahrirlay olmaydi (o'z parolini profil orqali almashtiradi);
* rollarni faqat respublika darajasida `roles.manage` bilan o'zgartirish mumkin; o'z rolini o'zgartirib bo'lmaydi;
* administrator roli ruxsatlarini o'zgartirishga urinish rad etiladi (403), jim e'tiborsiz qoldirilmaydi.

Sessiyalar: rol ruxsatlari o'zgarishi keyingi so'rovdayoq kuchga kiradi (ruxsatlar har so'rovda bazadan o'qiladi;
jonli kanal har daqiqada qayta tekshiradi). Parol tiklanganda, almashtirilganda yoki foydalanuvchi bloklanganda
uning barcha tokenlari darhol yaroqsiz bo'ladi (`users.token_version` ↔ JWT `ver`). Login katta-kichik harfni
farqlamaydi. Parol: kamida 8 belgi, harf va raqam, login bilan bir xil emas.

Yangilashda: migratsiya `00008` mavjud foydalanuvchilarni darajasidagi tizim roliga o'tkazadi (respublika
foydalanuvchisi — "Tizim administratori"). Seed yaratadigan `admin` ham shu rolda.

API: `GET /api/users`, `POST /api/users`, `PUT /api/users/{id}`, `PUT /api/users/{id}/password`,
`DELETE /api/users/{id}`, `GET /api/permissions`, `GET|POST /api/roles`, `PUT|DELETE /api/roles/{id}`,
`PUT /api/auth/password` (o'z paroli: `current_password`, `new_password`; javobda yangi token).

### Real maktablar ro'yxati

`deploy/data/uz-schools.csv` — 14 hudud, 199 tuman (SOATO kodi bilan, xaritaga to'liq bog'lanadi) va
OpenStreetMap'dagi ~5500 umumta'lim maktabi koordinatasi bilan. Qayta yaratish (HDX'dagi eng yangi eksportdan):

```bash
go run ./tools/osmschools          # → deploy/data/uz-schools.csv, statistikani chiqaradi
```

OSM to'liq emas (O'zbekistonda ~10 mingdan ortiq maktab bor) — qolganlarini admin paneldagi "Tuzilmani boshqarish"
sahifasidan yoki vazirlik ro'yxatidan CSV orqali qo'shing. Batafsil: `deploy/data/README.md`.

### Xarita

`/map` sahifasi (va "Hududlar" ichidagi kichik xarita) — [MapLibre GL JS](https://maplibre.org) (BSD-3, ochiq manbali
WebGL xarita kutubxonasi) + [OpenFreeMap](https://openfreemap.org) vektor tile'lari (OpenStreetMap asosida; bepul,
API kalit va so'rov limiti yo'q).

- **Asos xarita** (panelda tanlanadi, brauzerda eslab qolinadi):
  *Oddiy* — och fon, shaharlar va yo'llar; *Batafsil* — ko'chalar, binolar (maktab joyini topish uchun);
  *Fonsiz* — faqat chegaralar. Qorong'i mavzuda fon ham to'q bo'ladi. Joy nomlari o'zbekcha lotinda
  ("Toshkent", "Kattaqo'rg'on"), qo'shni davlatlar — "Qozog'iston", "Tojikiston"...
- **Internet yo'q bo'lsa** (yoki tile serveri ochilmasa) xarita avtomatik fonsiz rejimga o'tadi —
  chegaralar (`web/public/geo/*.json`: 14 viloyat, 199 tuman), ranglar, maktablar baribir ko'rinadi.
- **Tile'larni o'z serveringizda saqlash** (ichki tarmoq yoki maxfiylik uchun): OpenFreeMap ochiq manbali, o'rnatsa
  bo'ladi. Keyin `web/.env.production` ga `VITE_BASEMAP_URL=https://tiles.sizning-domen.uz/styles` yozib,
  admin panelni qayta build qiling. Eslatma: standart holatda foydalanuvchi brauzeri `tiles.openfreemap.org`
  ga murojaat qiladi (xaritaning qaysi qismi ko'rilayotgani shu serverga ma'lum bo'ladi; maktab ma'lumotlari yuborilmaydi).

- **Qatlamlar:** tumanlar, maktablar, kompyuterlar — panelda yoqib-o'chiriladi (URL'da saqlanadi: `?layers=dsc`).
  Kompyuterlar yaqinlashganda (≈ shahar masshtabi) ko'rinadi — ekrandagi maktablarniki yuklanadi.
- **Rang:** hudud — tanlangan ko'rsatkich (onlayn ulushi, ish soati, ogohlantirish ...); maktab — kompyuterlarining
  onlayn ulushi (yashil ≥ 80%, sariq 40–80%, qizil < 40%, kulrang — kompyuter yo'q).
- **2D / 3D:** 3D'da hudud balandligi ko'rsatkichga, maktab ustuni kompyuterlar soniga mutanosib.
- **Maktab joylashuvi:** maktabni bosing → "Joylashuvni belgilash" → xaritada nuqtani bosing. Ommaviy: CSV'dagi
  `latitude,longitude` ustunlari (`deploy/data/uz-schools.csv`da hammasida bor). Koordinatasi yo'q maktablar tuman markazi atrofida **taxminiy**
  (ichi bo'sh doira) ko'rsatiladi.
- **Tumanni bog'lash:** bazadagi `districts.code` SOATO kodi (`1703202` yoki `03202`) bo'lsa — avtomatik;
  aks holda nomi bo'yicha ("Asaka tumani", "Andijon shahri"). Bog'lanmaganlari panelda ko'rsatiladi.

API: `GET /api/geo/districts`, `GET /api/geo/schools`, `GET /api/geo/devices?school=1,2`,
`PUT /api/geo/schools/{id}/location` (`{"latitude":..,"longitude":..}`, ikkalasi `null` — o'chirish). Hammasi doira bilan cheklanadi.

Chegaralar: OCHA / HDX COD-AB Uzbekistan (CC BY-IGO), soddalashtirilgan. Fon: © OpenStreetMap contributors (ODbL),
OpenMapTiles, OpenFreeMap — manbalar xarita burchagida ko'rsatiladi (litsenziya talabi, olib tashlamang). Bu ma'lumot tuman chegaralarini
rasmiy tasdiqlamaydi — faqat statistikani ko'rsatish uchun.

## Serverga o'rnatish

Debian / Ubuntu serverda to'g'ridan-to'g'ri (Docker'siz): **[docs/deploy-debian.md](docs/deploy-debian.md)**.

Qisqacha:

```bash
sudo git clone https://github.com/yusufturaev707/agent-school-pc.git /opt/agent-school-pc
# PostgreSQL + TimescaleDB, Redis, nginx, Go, Node.js o'rnatiladi (qo'llanmada)
# /etc/school-server/config.yaml + command.key tayyorlanadi
cd /opt/agent-school-pc && ./deploy/update.sh      # build + o'rnatish + restart (yangilashda ham shu)
```

| Komponent | Qanday ishlaydi |
|---|---|
| school-server | systemd: `deploy/school-server.service`, 127.0.0.1:5008. Har ishga tushishda migratsiyalar avtomatik |
| PostgreSQL 16 + TimescaleDB | apt (`timescaledb-2-postgresql-16`) |
| Redis | apt (`redis-server`) |
| nginx | `deploy/nginx.conf`: bitta domen, 443-port, certbot bilan HTTPS |
| Admin panel | `web/dist` → `/var/www/school-admin` (statik fayllar) |

`school-server` buyruqlari:

```bash
school-server serve   -config /etc/school-server/config.yaml   # server (systemd ishlatadi; yangi migratsiyalarni o'zi qo'llaydi)
school-server migrate -config ...                              # migratsiyalar
school-server seed    -config ... -admin-password '...' -schools-csv deploy/data/uz-schools.csv
school-server import-schools -config ... -csv deploy/data/uz-schools.csv   # mavjud bazaga tuman/maktab qo'shish
school-server keygen  -out command.key                         # buyruqlarni imzolash kaliti
school-server version
```

## Dasturlash (lokal)

Kerak: Go (`go.mod` dagi versiya), Node.js 20+. Testlar uchun PostgreSQL + TimescaleDB va Redis.

```bash
go build ./...
go vet ./...
go test ./...                       # unit testlar

# E2E testlar (haqiqiy agent klienti + server + DB + Redis). Alohida test bazasi ishlating:
SCHOOL_TEST_DATABASE_URL=postgres://school:school@localhost:5432/school_test \
SCHOOL_TEST_REDIS_URL=redis://localhost:6379/15 \
go test ./internal/server/e2e/ -v

# Serverni lokal ishga tushirish
SCHOOL_JWT_SECRET=$(openssl rand -hex 32) SCHOOL_ENROLL_TOKEN=$(openssl rand -hex 24) \
SCHOOL_DATABASE_URL=postgres://... SCHOOL_COMMAND_KEY_FILE=./command.key \
go run ./cmd/server serve      # config fayli bo'lmasa, standart qiymatlar + environment

# Admin panel (Vite dev server, /api va /ws ni :5008 ga proxy qiladi)
cd web && npm ci && npm run dev
npm test                            # panel unit testlari (web/tests; qo'shimcha kutubxona kerak emas)
```

SQL so'rovlarini o'zgartirgandan keyin Go kodini qayta generatsiya qiling (`store/db` qo'lda tahrirlanmaydi):

```bash
make sqlc        # yoki: go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1 generate
```

sqlc C kompilyatorini (cgo) talab qiladi. Windows'da gcc bo'lmasa, Docker orqali:
`docker run --rm -v "$(pwd):/src" -w /src sqlc/sqlc:1.31.1 generate`.

Yangi migratsiya: `migrations/0000N_nom.sql` (goose formati: `-- +goose Up` / `-- +goose Down`).

## Agent

Build qilish, installer yasash va yangi versiya chiqarish: **[docs/build-client.md](docs/build-client.md)**.

```powershell
.\build.ps1 -Version 1.0.0 -Installer -ApiUrl https://monitoring.example.uz -EnrollToken TOKEN   # Windows
```

Linux/macOS'da: `make agent VERSION=1.0.0 RELEASE_PUBKEY=$(cat release.pub)`.

O'rnatmasdan sinab ko'rish uchun `SCHOOLAGENT_HOME` beriladi. Shunda hamma fayllar shu papkaga yoziladi:

```bash
SCHOOLAGENT_HOME=./devhome go run ./cmd/agent enroll --server https://monitoring.example.uz --token <ENROLL_TOKEN>
SCHOOLAGENT_HOME=./devhome go run ./cmd/agent service       # Ctrl+C bilan to'xtatiladi
go run ./cmd/agent inventory                                 # bu kompyuter hardware'ini ko'rsatadi
```

> **Windows 7 qo'llab-quvvatlanmaydi.** Go 1.21+ bilan yig'ilgan dasturlar Windows 7 / 8 / 8.1'da
> ishga tushmaydi. Agent Windows 10 / 11, Linux va macOS uchun. Batafsil: build-client.md, 8-bo'lim.

## Production'ga chiqarish

| Qadam | Qayerda |
|---|---|
| Buyruqlarni imzolash kaliti (`command.key`) | `school-server keygen`. Faqat serverda (`/etc/school-server/`), shifrlangan zaxira nusxasi bilan |
| Update imzolash kaliti (`release.key`) | `go run ./cmd/signtool keygen`. Faqat build kompyuterida / CI secret'ida, serverda **emas** |
| Windows installer | `build.ps1 -Version … -Installer -ApiUrl … -EnrollToken …` (ichida Inno Setup) |
| Ommaviy o'rnatish | `SchoolAgentSetup.exe /VERYSILENT /SUPPRESSMSGBOXES /SCHOOLID=1205` (GPO / SCCM orqali) |
| Linux | `sudo SCHOOL_AGENT_SERVER=… SCHOOL_AGENT_ENROLL_TOKEN=… SCHOOL_AGENT_SCHOOL_ID=… apt install ./school-agent.deb` |
| macOS | `/Library/Application Support/SchoolAgent/enroll.env` faylini MDM orqali joylab, keyin `.pkg` o'rnatiladi |
| Yangi versiya | `agent-vX.Y.Z` tag qo'yiladi. CI build qiladi, imzolaydi va relizni 0% bilan ro'yxatga oladi. Foiz admin panelning "Yangilanishlar" bo'limida oshiriladi |

### Agentni o'chirish

1. Admin panelda kompyuter kartochkasini oching, "Boshqaruv" bo'limida "Kod yaratish"ni bosing.
   Kod bir martalik, 1 soat amal qiladi va faqat shu kompyuter uchun ishlaydi.
2. Kompyuterda o'chirish administrator sifatida bajariladi:
   * **Windows:** `C:\Program Files\SchoolAgent\uninstall\unins000.exe` ishga tushiriladi va kod kiritiladi.
   * **Linux:** `sudo SCHOOL_AGENT_UNINSTALL_CODE=<kod> apt remove school-agent`
   * **macOS:** `sudo /Library/SchoolAgent/current/agent uninstall`

## Nima tekshirilgan, nima tekshirilmagan

**Tekshirilgan:**
* `go build`, `go vet` (agent: Windows/Linux/macOS × amd64/arm64; server).
* Unit testlar: protokol, bufer, imzolar, inventar, power, usage, config, auth, rollout, timeline;
  yangilanish (soxta yoki almashtirilgan fayl rad etiladi, ishlamagan versiyadan rollback), server buyruqlari
  (imzo, boshqa kompyuter, muddat, takror), Guardian buyruqlari, o'chirish kodi.
* E2E testlar haqiqiy PostgreSQL + TimescaleDB va Redis bilan: haqiqiy agent WebSocket klienti
  ulanadi, hodisalar yoziladi va `ack` qilinadi, dublikatlar tashlanadi, imzolangan buyruq yetkaziladi,
  to'g'ri o'chirish va uyqu → `offline` (sababi bilan), kutilmagan uzilish → `no_connection`, ikkinchi ulanish eskisini yopadi,
  update manifesti, bir martalik uninstall kodi, tashqi qurilmalar tarixi, dastur ikonkalari, ruxsatlar.
  Race detector bilan ham o'tadi.
* Rollar va ruxsatlar (`TestRBAC`): har bir daraja faqat o'z doirasini ko'radi (ro'yxat, kartochka, xarita,
  statistika — begona doira 403), ruxsatsiz amal 403, imtiyoz oshirish va doiradan tashqari boshqarish rad
  etiladi, ruxsat olinsa ochiq sessiyada darhol kuchga kiradi, parol tiklash / bloklash / o'z parolini
  almashtirish eski tokenlarni yopadi.
* Migratsiyalar haqiqiy TimescaleDB'da (hypertable'lar, continuous aggregate'lar).
* Binary: `keygen`, `migrate`, `seed`, `serve`, login, health, zaif sozlamalarni rad etish.
* Admin panel: typecheck, build va unit testlar (`npm test`); hamma sahifa brauzerda respublika, viloyat va
  tuman foydalanuvchisi bilan ochilgan.
* Installer: Inno Setup kompilyatsiyasi, oynalar (yorug' va qorong'i), jim o'rnatishning chiqish kodlari —
  administrator huquqisiz sinov nusxasida.

**Tekshirilmagan (muhit yo'q edi):**
* Haqiqiy serverdagi nginx va systemd fayllari, certbot (`docs/deploy-debian.md` bo'yicha birinchi
  o'rnatishda tekshiring).
* Brauzer orqali `/ws/dashboard` (nginx ortida).
* Down migratsiyalar.
* Ko'p ming ulanish bilan yuklama testi.
* Windows xizmati sifatida haqiqiy o'rnatish (SCM, DACL, recovery).
* Haqiqiy noutbukda Fast Startup va uyqu xabari serverga yetib borishi (Modern Standby noutbuklarda alohida).
* Linux paketlari, macOS pkg/notarizatsiya, CI workflow.

Pilot maktabda sinashdan oldin bularni alohida tekshiring.
