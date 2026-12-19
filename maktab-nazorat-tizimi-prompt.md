# Maktab kompyuterlari nazorat tizimi — WebSocket (bitta domen) versiyasi

> Bu hujjat tizimni quruvchi dasturchi yoki AI (masalan Claude Code) uchun to’liq texnik topshiriq. Oldingi versiyadan farqi: **EMQX (MQTT broker) va alohida MQTT ingestion worker ishlatilmaydi**. Ularning o’rniga **bitta domen orqali ishlaydigan WebSocket (WSS)** transporti qo’llaniladi — telemetriyani to’g’ridan-to’g’ri Go’da yozilgan backend server qabul qiladi va bazaga yozadi.

## 1. Kontekst va maqsad

Respublika miqyosidagi barcha maktab kompyuterlari davlat mulki. Ularni markazdan nazorat qilish uchun endpoint management (MDM-ga o’xshash) tizim kerak. Maqsad: kompyuter qachon ishlagani/o’chiq turganini, qaysi dasturlar ishlatilganini, qanday dasturlar o’rnatilganini va hardware o’zgarmaganini (qism almashtirilishi/olib qo’yilishining oldini olish) markazdan kuzatish.

Tizim uch qismdan iborat:

1. Kompyuterlarda background rejimida ishlaydigan agent
2. Markaziy backend + API (Go, bitta domen orqali, WebSocket bilan)
3. React admin panel

**Miqyos:** \~10 000 maktab, jami 100 000–500 000 kompyuter.\
**OS:** aralash — asosan Windows (Win7/10/11), qisman Linux va macOS.

**Oldingi versiyadan farqi:** EMQX (MQTT broker) va alohida ingestion worker olib tashlandi, backend esa Python/FastAPI o’rniga **Go**’da yoziladi. Telemetriya bitta domen ustidagi WebSocket (WSS) orqali to’g’ridan-to’g’ri Go serverga keladi va server uni o’zi bazaga yozadi. Go goroutine’lari ko’p sonli doimiy ulanishni kam xotira bilan ushlaydi, agent bilan bir tilda bo’lgani uchun protokol kodi umumiy bo’ladi. Juda katta miqyosda baribir bir nechta instance kerak (12-bo’limga qarang).

## 2. Umumiy arxitektura (bitta domen, WebSocket)

Hamma narsa — React admin panel, REST API, agent WebSocket va dashboard WebSocket — **bitta domen** ostida ishlaydi (masalan `monitoring.example.uz`). Oldida reverse proxy (Nginx yoki Caddy) turadi: u bitta TLS sertifikat bilan 443-portni tutadi va so’rovlarni yo’l (path) bo’yicha Go backend serverga uzatadi.

```
                   bitta domen: monitoring.example.uz  (443 / TLS)
                                     |
  Agent (Go)  ======= WSS /ws/agent =========+
                                             v
  Admin panel (React) --- REST /api --->  Nginx / Caddy  (reverse proxy, TLS)
                      +-- WSS /ws/dashboard --+
                                             v
                                        Go backend server  (bitta binary, N instance)
                                        |- /ws/agent      -> agent telemetriyasi -> DB
                                        |- /api/...        -> admin panel (REST)
                                        |- /ws/dashboard   -> jonli dashboard
                                        \- DB qatlami
                                            |- PostgreSQL   (ierarxiya, inventar, dasturlar)
                                            |- TimescaleDB  (vaqt hodisalari)
                                            \- Redis        (jonli status + pub/sub)
```

**Yo’llar (paths) bitta domen ostida:**

- `/` yoki `/admin` → React admin panel (statik fayllar)
- `/api/...` → REST API
- `/ws/agent` → agentlar uchun WebSocket
- `/ws/dashboard` → admin dashboard uchun WebSocket

**Nega bitta domen:** bitta TLS sertifikat (Let’s Encrypt yoki ichki CA), oddiy proxy sozlamasi, va agent faqat chiquvchi 443 (WSS) portga muhtoj — bu maktab tarmoqlari/proksilaridan osongina o’tadi (MQTT’ning 8883-porti ko’pincha bloklangan bo’ladi).

## 3. Agent dasturi (Go / Golang)

### 3.1 Umumiy talablar

- Til: **Go**. Bitta kod bazadan Windows/Linux/macOS uchun cross-compile.
- Static binary, tashqi runtime talab qilmasin, kam resurs yesin.
- OS xizmati sifatida ishlasin: Windows — Windows Service; Linux — systemd service; macOS — launchd daemon.
- Service kutubxonasi: `github.com/kardianos/service` (cross-platform) yoki Windows uchun `golang.org/x/sys/windows/svc`.

### 3.2 Windows arxitekturasi — minimal huquq (least privilege)

Agent bitta emas, 3 ta komponentga bo’linsin. Sababi texnik: Windows service Session 0 da ishlaydi va foydalanuvchining qaysi oynada ishlayotganini ko’ra olmaydi, shuning uchun foreground dasturni kuzatish uchun user sessiyasida alohida jarayon kerak. Shuningdek, tarmoqqa chiqadigan kod iloji boricha kam huquqga ega bo’lishi kerak.

**1) Guardian (guardian.exe) — Windows Service, LocalSystem**

- Vazifasi: watchdog, update o’rnatish/rollback, ACL/DACL himoyasini tiklash, user sessiyasida Helper’ni ishga tushirish.
- Tarmoqqa UMUMAN chiqmaydi, port ochmaydi.
- Update faylini Collector yuklaydi; Guardian faqat SYSTEM/Administrators yoza oladigan papkadagi nusxada imzo va SHA-256 ni tekshirib o’rnatadi.
- Collector’dan faqat qat’iy belgilangan buyruqlarni qabul qiladi; ixtiyoriy buyruq yoki fayl yo’lini bajarmaydi.
- Kodi iloji boricha kichik bo’lsin (hujum yuzasini kamaytirish uchun).

**2) Collector (agent.exe) — Windows Service, NT SERVICE\\SchoolAgent (virtual account)**

- Vazifasi: hardware inventari, o’rnatilgan dasturlar, on/off hodisalari, lokal bufer, **WebSocket (WSS) aloqasi**, update faylini yuklab olish.
- Faqat kerakli privilegiyalar, administrator emas. Keraksiz privilegiyalar `RequiredPrivileges` orqali olib tashlansin.
- Biror ma’lumotga huquq yetmasa, butun service huquqi oshirilmaydi: faqat o’sha amal Guardian’ga tor buyruq sifatida qo’shiladi.

**3) Helper (agent.exe --helper) — login qilgan foydalanuvchi huquqida**

- Vazifasi: faqat aktiv dastur (foreground window) va ishlatilish vaqtini kuzatish.
- Ma’lumotni Collector’ga ACL bilan himoyalangan named pipe orqali yuboradi; Collector uni ishonchsiz manba deb qabul qilib tekshiradi.
- Helper o’ldirilsa, Collector qayd qiladi va Guardian qayta ishga tushiradi.

> **Muhim:** service’ni oddiy user to’xtata olmasligi uning qaysi account ostida ishlashiga emas, **service DACL** (ruxsatlar) ga bog’liq. Minimal huquqli Collector ham to’g’ri DACL bilan oddiy userga to’xtatilmaydigan bo’ladi.

### 3.3 Linux / macOS

- Shu tamoyil: root faqat Guardian’da; Collector alohida system user ostida.
- Linux: systemd (Guardian root, Collector alohida user). macOS: launchd daemon + user agent.

### 3.4 Himoya va ko’rinmaslik (tamper-resistance)

**Ko’rinmasligi:**

- Rabochiy stolda yorliq (shortcut) YARATILMASIN.
- Start menu papkasi/yorlig’i YO’Q. Tray (soat yonidagi) ikonka YO’Q.
- Settings → Apps / “Add or Remove Programs” ro’yxatida KO’RINMASIN: installer `HKLM\...\Uninstall\` registr kalitini YOZMASIN. Shunda GUI orqali uninstall tugmasi umuman bo’lmaydi.
- Service nomi aniq va halol (masalan “School Device Agent”), lekin Windows tizim komponenti sifatida NIQOBLANMASIN.
- Jarayon Task Manager’da ko’rinadi — uni yashirish (rootkit usullari) QILINMAYDI (bu zararli dastur hisoblanadi).

**O’chirishdan himoya (oddiy foydalanuvchiga qarshi):**

- Service DACL: oddiy userga STOP, PAUSE, CHANGE\_CONFIG, DELETE huquqlari berilmaydi — services.msc yoki Task Manager orqali to’xtata/o’chira olmaydi.
- EXE va config papkalari ACL: faqat SYSTEM va Administrators yoza/o’chira oladi; Collector hatto o’z faylini o’zgartira olmaydi.
- Watchdog: jarayon o’ldirilsa yoki fayl o’chirilsa Guardian qayta tiklaydi.
- Uninstaller admin huquqi talab qiladi; oddiy userda UAC o’tmaydi.

**Boshqariladigan o’chirish (faqat admin uchun):**

- Uninstaller FAQAT o’rnatish papkasida turadi (`C:\Program Files\SchoolAgent\`), Apps ro’yxatida emas — admin uni shu joydan qo’lda ishga tushiradi.
- Ishga tushganda admin huquqini (UAC) so’raydi va serverdan olinadigan bir martalik imzolangan **ruxsat kodini** talab qiladi. Kod bo’lmasa o’chirmaydi — markaz ruxsatisiz, hatto admin ham o’chira olmaydi.
- Uninstaller ikkala service’ni to’xtatadi, himoyani oladi, fayllar va lokal buferni tozalaydi, serverga “o’chirildi” xabarini yuboradi.

### 3.5 Agent to’playdigan ma’lumotlar

- Yoqilish/o’chirish hodisalari (power on/off, sleep, wake) — aniq timestamp bilan. Windows: `SERVICE_CONTROL_PRESHUTDOWN`/`SHUTDOWN` ushlab, o’chish vaqti aniq yoziladi.
- Ishlagan jarayonlar va qaysi dasturda qancha vaqt ishlangani (foreground window tracking, Helper orqali).
- O’rnatilgan dasturlar ro’yxati (Windows: registry Uninstall kalitlari; Linux: dpkg/rpm; macOS: /Applications) — o’zgarsa yangilansin.
- Hardware inventari (3.6).
- Heartbeat: har 30–60 soniyada WebSocket orqali “tirikman” xabari.

### 3.6 Hardware inventari va nazorati

- O’rnatish paytida har bir komponent serial raqami bilan yozilsin: CPU, motherboard, RAM modullari, disk(lar), video karta, tarmoq adapteri (MAC).
  - Windows: WMI (`Win32_Processor`, `Win32_BaseBoard`, `Win32_PhysicalMemory`, `Win32_DiskDrive`, `Win32_VideoController`, `Win32_NetworkAdapter`)
  - Linux: `lshw` / `dmidecode`
  - macOS: `system_profiler`
- Agent davriy tekshiradi: biror komponent serial raqami o’zgarsa yoki yo’qolsa (almashtirildi / olib qo’yildi) → darhol serverga OGOHLANTIRISH yuboradi.

## 4. Install (o’rnatish) jarayoni

- O’rnatish vaqtida agent API ga ulanib ierarxik tanlov ko’rsatadi: Viloyat → Tuman → Maktab (ma’lumotlar API dan keladi, hardcode emas).
- Tanlangandan so’ng kompyuter maktabga biriktiriladi va unikal `device_id` oladi.
- Shu zahoti hardware inventari to’liq ro’yxatga olinib serverga yuboriladi.
- Server manzili (bitta domen) va WebSocket (WSS) endpoint sozlanadi, service’lar o’rnatiladi va ishga tushiriladi.

## 5. Transport (real-time) — WebSocket (WSS)

EMQX yoki boshqa alohida broker YO’Q. Agent bitta doimiy **WebSocket (WSS)** ulanishini ushlab turadi; telemetriyani to’g’ridan-to’g’ri Go backend qabul qiladi.

**Ulanish:**

- Agent `wss://monitoring.example.uz/ws/agent` ga ulanadi (bitta domen, 443-port, TLS).
- Ulangach birinchi xabarda autentifikatsiya qiladi (device token yoki client sertifikat — 9-bo’limga qarang). Server tokenni tekshirib, ulanishni `device_id` ga bog’laydi.
- Qayta ulanish: eksponensial backoff + jitter (masalan 1s → 2s → ... → max 60s), tarmoqni bo’g’masligi uchun.

**Xabar protokoli (WebSocket ustidan JSON):**

| Yo’nalish | `type` | Tarkibi |
| --- | --- | --- |
| Agent → Server | `auth` | device\_id, token |
| Agent → Server | `heartbeat` | timestamp |
| Agent → Server | `event` | event\_id (ULID), kind (on/off/app\_usage), payload, timestamp |
| Agent → Server | `inventory` | o’rnatilgan dasturlar / hardware ro’yxati |
| Agent → Server | `hw_alert` | o’zgargan yoki yo’qolgan komponent |
| Server → Agent | `ack` | tasdiqlangan event\_id(lar) |
| Server → Agent | `command` | imzolangan buyruq (update, uninstall, config) |

**Online/offline aniqlash:**

- **To’g’ridan-to’g’ri uzilish aniqlash:** WebSocket uzilsa (disconnect handler) server kompyuterni darhol “offline” deb belgilaydi — bu MQTT’ning Last Will & Testament funksiyasining o’rnini bosadi, hatto undan tezroq.
- **Heartbeat + Redis TTL:** har heartbeat Redis’dagi `device:{id}:alive` kalitini yangilaydi (TTL masalan 90s). Server qulab tushsa yoki ulanish “yarim ochiq” qolsa, TTL tugaydi → offline. Bu ikkinchi himoya qatlami.
- Server “aloqa yo’q” (heartbeat kelmayapti) va “o’chiq” (keyin kelgan buferda ishlash hodisasi yo’q) ni farqlaydi (10.9-bandga qarang).

**Ishonchli yetkazish (MQTT QoS 1 o’rniga):**

- Har `event` agent tomonidan generatsiya qilingan `event_id` (ULID / monoton) bilan yuboriladi va lokal buferda saqlanadi.
- Server qabul qilib DB ga yozgach `ack` yuboradi; agent faqat o’shandan keyin buferdan o’chiradi.
- Qayta ulanishda agent `ack` olinmagan hodisalarni tartib bilan qayta yuboradi.

**Barcha aloqa WSS (WebSocket over TLS).** `ping`/`pong` freymlari ulanish tirikligini tekshirish uchun (TCP keepalive’dan tashqari).

## 6. Backend (Go)

Backend ham agent kabi **Go**’da yoziladi — bitta static binary: REST API, agent WebSocket va dashboard WebSocket bitta jarayonda. Alohida MQTT broker yoki ingestion worker YO’Q.

**Nega Go:**

- Har WebSocket ulanishi bitta goroutine (bir necha KB stek) — Python asyncio’ga nisbatan bitta serverda ancha ko’p doimiy ulanishni kam xotira bilan ushlaydi.
- Agent bilan bir til: xabar turlari (`auth`, `heartbeat`, `event`, `ack`, `command`...) va imzo tekshiruvi umumiy `pkg/protocol` paketida — ikki tomonda bir xil struct, nomuvofiqlik bo’lmaydi.
- Deploy oddiy: bitta binary + config, tashqi runtime yo’q.

**Endpointlar:**

- REST API `/api/...` — admin panel uchun (RBAC bilan).
- WebSocket `/ws/agent` — telemetriyani qabul qiladi, tekshiradi, bazaga yozadi, `ack` qaytaradi.
- WebSocket `/ws/dashboard` — admin panelga jonli yangilanish (online/offline o’zgarishi, yangi ogohlantirishlar).

**Tavsiya etilgan kutubxonalar:**

| Vazifa | Kutubxona |
| --- | --- |
| HTTP router | `net/http` (Go 1.22+ ServeMux) yoki `github.com/go-chi/chi/v5` |
| WebSocket | `github.com/coder/websocket` (sobiq nhooyr.io/websocket) yoki `github.com/gorilla/websocket` |
| PostgreSQL / TimescaleDB | `github.com/jackc/pgx/v5` (`pgxpool`, batch uchun `CopyFrom`) |
| SQL kod generatsiyasi | `github.com/sqlc-dev/sqlc` |
| Migratsiya | `github.com/pressly/goose` yoki `golang-migrate/migrate` |
| Redis | `github.com/redis/go-redis/v9` |
| Admin autentifikatsiya | `github.com/golang-jwt/jwt/v5` |
| Logging | `log/slog` (JSON) |
| Imzo | `crypto/ed25519` (standart kutubxona) |

**Har ulanish uchun goroutine sxemasi:**

- Har agent ulanishi: bitta o’qish goroutine (xabarlarni qabul qiladi) + bitta yozish goroutine (buffered channel’dan `ack`/`command` yuboradi). WebSocket’ga bir vaqtda faqat bitta goroutine yozadi.
- Ulanish `context.Context` ga bog’langan: uzilganda yoki server to’xtaganda hammasi tozalanadi (goroutine leak bo’lmasin).
- Read deadline (masalan 90s): heartbeat yoki pong kelmasa ulanish yopiladi → offline.
- Connection manager: `map[deviceID]*Conn` + `sync.RWMutex` (yoki sharded map); buyruq shu orqali yuboriladi. Bir device ikkinchi marta ulansa — eski ulanish yopiladi.

**DB yozuvini optimallashtirish (yuk ostida):**

- Heartbeat’lar Redis’ga yoziladi (DB ga emas), pipeline bilan — jonli status uchun.
- Hodisalar channel orqali **batch writer goroutine**’ga boradi: har 1s yoki har 5 000 hodisada `pgx.CopyFrom` bilan TimescaleDB’ga bitta batch yoziladi. `ack` faqat DB yozuvi muvaffaqiyatli bo’lgandan keyin agentga yuboriladi.
- Channel to’lsa — backpressure: agentdan o’qish sekinlashadi, hodisalar yo’qolmaydi (agent buferida kutadi).
- Taxminiy yuk: 500 000 kompyuter × har 30–60s heartbeat ≈ 8 000–16 000 xabar/sekund.

**Ko’p instance va masshtab:**

- Bitta Go instance OS sozlamalari bilan (`ulimit -n`, `net.core.somaxconn`, fayl deskriptor limitlari) o’n minglab–yuz minglab doimiy ulanishni ushlay oladi; aniq son hardware va xabar chastotasiga bog’liq — load test bilan aniqlansin.
- 500 000 ulanish va failover uchun bir nechta instance reverse proxy orqasida ishlaydi. Holat Redis’da → sticky session shart emas.
- **Instance’lararo buyruq yo’naltirish — Redis pub/sub:** buyruq `commands:{device_id}` kanaliga publish qilinadi, o’sha agentni ushlab turgan instance uni WebSocket orqali yetkazadi.
- Graceful shutdown: SIGTERM → yangi ulanish qabul qilinmaydi, batch writer flush qiladi, ulanishlar close frame bilan yopiladi; agentlar jitter bilan boshqa instance’ga qayta ulanadi.

**Loyiha tuzilishi (monorepo tavsiya etiladi):**

```
/cmd/agent       -> agent (Guardian / Collector / Helper)
/cmd/server      -> backend server
/pkg/protocol    -> umumiy xabar turlari, imzo tekshiruvi (agent + server)
/internal/...    -> server ichki paketlari (ws, api, store, auth)
/migrations      -> SQL migratsiyalar
/web             -> React admin panel
```

**Deploy:** bitta static binary; systemd service yoki Docker. Config: YAML + environment o’zgaruvchilari (DB/Redis manzili, Ed25519 kalit yo’li). React build fayllarini Nginx/Caddy beradi (yoki `embed` orqali binary ichiga joylanadi).

**Ma’lumotlar qatlami:**

- **PostgreSQL** → viloyat/tuman/maktab ierarxiyasi, kompyuter kartochkasi, hardware inventari, o’rnatilgan dasturlar ro’yxati.
- **TimescaleDB** (PostgreSQL extension) → vaqt bo’yicha hodisalar: yoqilish/o’chirish, dastur ishlatilishi (yil/oy/kun/soat/minut darajasida saqlansin va so’ralsin).
- **Redis** → jonli online/offline status, tezkor hisoblagichlar, instance’lararo pub/sub.

## 7. API / Admin panel funksiyalari

**Bitta kompyuter bo’yicha (detal ko’rinish):**

- Timeline: yil/oy/kun/soat/minut bo’yicha qachon o’chiq, qachon yoniq turgani.
- Shu vaqt oralig’ida qaysi dasturlarda, qancha vaqt ishlangani.
- Kompyuterda hozirda o’rnatilgan barcha dasturlar ro’yxati.
- Hardware kartochkasi + o’zgarishlar/ogohlantirishlar tarixi.

**Statistikalar (dinamik, ierarxik: Respublika → Viloyat → Tuman → Maktab):**

- Kompyuterlar holati: ishchi / buzuq, online / offline / aloqa yo’q — sonlar va foizlar.
- Kun davomida eng ko’p ishlatilgan dasturlar (reyting).
- Faol/nofaol kompyuterlar, o’rtacha ishlash vaqti va boshqa kesimlar.
- Hardware o’zgarishi/ogohlantirishlar hisoboti.
- Har bir statistikani sana oralig’i va ierarxiya darajasi bo’yicha filtrlash.
- Agent versiyasi, update holati, rollback tarixi (10.6-bandga qarang).

**Jonli yangilanish:** dashboard `/ws/dashboard` WebSocket orqali online/offline o’zgarishi va yangi ogohlantirishlarni real-time oladi.

## 8. Installer (desktop build, standalone)

- **Windows: Inno Setup** — standalone installer; o’rnatishda viloyat/tuman/maktab tanlash, service’larni o’rnatish, hardware ro’yxatga olish, server manzilini (bitta domen / WSS endpoint) sozlash, DACL/ACL va auto-restart’ni sozlash.
  - Direktivlar: `Uninstallable=yes`, `CreateUninstallRegKey=no` (Apps’da ko’rinmaydi), `PrivilegesRequired=admin`, `[Icons]` bo’sh (yorliq yo’q).
- **Linux:** `.deb` va `.rpm` paketlar + systemd service unit.
- **macOS:** `.pkg` installer + launchd daemon.
- Har uchala platformada ham o’rnatish logikasi (maktab tanlash + inventar) bir xil bo’lsin.

## 9. Xavfsizlik

- Agent ↔ server aloqasi **WSS (WebSocket over TLS)**, bitta domen — bitta TLS sertifikat (Let’s Encrypt yoki ichki CA).
- **Device autentifikatsiyasi:** har device o’rnatishda unikal token oladi (tasodifiy token serverda hashlab saqlanadi, yoki JWT). Agent ulangach birinchi `auth` xabarida (yoki WS upgrade’ning `Authorization` header’ida) tokenni yuboradi. Maxfiy ma’lumot URL/query’da UZATILMAYDI.
  - Ixtiyoriy qattiqroq himoya: mTLS (har device o’z client sertifikati). Lekin 500 000 device uchun sertifikat boshqaruvi og’ir — default sifatida token yetarli, mTLS keyin qo’shilishi mumkin.
- Serverdan keladigan barcha buyruqlar (command) **Ed25519 imzo** bilan tekshiriladi.
- Admin panelga rol asosidagi kirish (RBAC): respublika/viloyat/tuman/maktab darajalari.
- Uninstall va update komandalari server tomonidan imzolanadi.
- Maxfiy ma’lumotlar (device token, kalit) ochiq matnda saqlanmaydi (10.4-bandga qarang).
- Reverse proxy darajasida: rate limiting, ulanishlar soni cheklovi, va `/ws/agent` ga faqat autentifikatsiyadan o’tgan ulanishlar.

## 10. Production talablari (agent uchun majburiy)

### 10.1 Graceful shutdown

- Barcha goroutine’lar bitta root `context.Context` dan boshqarilsin; stop signalida context cancel qilinadi, `errgroup`/`sync.WaitGroup` bilan hammasi tugashi kutiladi.
- Windows: SCM ga `SERVICE_STOP_PENDING` + wait hint; to’xtash 15 soniyadan oshmasin.
- `SERVICE_CONTROL_PRESHUTDOWN`/`SHUTDOWN` ushlansin (“kompyuter o’chirildi” hodisasini aniq yozish uchun).
- To’xtashdan oldin xotiradagi hodisalar lokal buferga flush qilinsin, WebSocket toza yopilsin (close frame).
- Linux: SIGTERM (systemd `TimeoutStopSec=15`). macOS: SIGTERM (launchd).

### 10.2 Auto restart

- Windows Service Recovery: 1-xato → 5s, 2-xato → 30s, keyingilar → 60s; failure counter 24 soatda reset. Installer `sc failure` orqali sozlasin; non-crash failure’larda ham restart.
- Linux: systemd `Restart=always`, `RestartSec=5`. macOS: launchd `KeepAlive=true`.
- Guardian va Collector bir-birini kuzatsin (watchdog).

### 10.3 Logging

- Strukturali log (`log/slog`, JSON), darajalar: DEBUG/INFO/WARN/ERROR.
- Fayl: Windows → `C:\ProgramData\SchoolAgent\logs\`, Linux → `/var/log/school-agent/`, macOS → `/Library/Logs/SchoolAgent/`.
- Rotation: `lumberjack` — har fayl max 10 MB, 5 ta zaxira, siqilgan, 30 kundan eski o’chiriladi. Umumiy log ≤ 100 MB.
- ERROR va undan yuqori loglar serverga ham yuborilsin.
- Log papkasiga oddiy user yoza olmasin.

### 10.4 Configuration

- EXE ichida emas, alohida faylda: Windows → `C:\ProgramData\SchoolAgent\config.yaml`, Linux → `/etc/school-agent/config.yaml`, macOS → `/Library/Application Support/SchoolAgent/config.yaml`.
- Tarkibi: server WSS manzili (`wss://monitoring.example.uz/ws/agent`), device\_id, school\_id, heartbeat intervali, log darajasi, update kanali.
- ACL: faqat service account va Administrators yoza oladi; oddiy user o’qiy olmaydi.
- Maxfiy ma’lumotlar: Windows → DPAPI (machine scope), macOS → System Keychain, Linux → root:600 fayl.
- Server konfiguratsiyaning ayrim qismlarini masofadan yangilay olsin.
- Config buzilsa agent oxirgi ishlagan nusxaga (`config.yaml.bak`) qaytsin.

### 10.5 Least privilege

3.2-bandga qarang (Guardian/Collector/Helper). Qisqacha: SYSTEM faqat kichik Guardian’da; tarmoq bilan ishlaydigan Collector minimal huquqda; foreground kuzatuv oddiy user Helper’ida.

### 10.6 Auto update + rollback

- Agent davriy update manifestini tekshiradi: versiya, URL, SHA-256, Ed25519 imzo. Imzo/hash mos kelmasa — o’rnatilmaydi.
- O’rnatishni Guardian qiladi (Collector o’zini o’zi almashtirmaydi).
- A/B sxema: `versions/{versiya}/`, joriy versiya “current” ko’rsatkichi orqali; eski versiya kamida bitta saqlanadi.
- Health check: yangi versiya 10 daqiqada muvaffaqiyatli heartbeat yubormasa yoki 3 marta crash bo’lsa → avtomatik rollback va serverga xabar.
- Staged rollout: canary 1% → 10% → 50% → 100%; viloyat/tuman bo’yicha cheklash mumkin.
- Yuklab olishda jitter + tezlik cheklovi (tarmoqni bo’g’masligi uchun).

### 10.7 Code signing

- Windows: barcha EXE/DLL/installer/uninstaller Authenticode (signtool + RFC3161 timestamp), EV yoki OV sertifikat (SmartScreen uchun).
- macOS: Developer ID codesign + Apple notarization (notarytool).
- Linux: `.deb`/`.rpm` va repo GPG bilan imzolansin.
- Update fayllari alohida Ed25519 kalit bilan ham imzolanadi (kalit build serverda, repoda emas).
- Imzolash CI/CD’da avtomatik.

### 10.8 Administrator huquqi

- Installer ishga tushganda UAC orqali admin huquqini bir marta so’raydi: Inno Setup → `PrivilegesRequired=admin`; Linux → sudo/root; macOS → `.pkg` admin paroli.
- Agent UAC’ni CHETLAB O’TMAYDI va admin huquqini o’zi olmaydi — elevatsiya faqat o’rnatishda, texnik xodim tasdig’i bilan.
- O’rnatishdan keyin service’lar o’z account’lari ostida avtomatik ishlaydi; kompyuterdagi oddiy foydalanuvchiga admin kerak emas.
- Installer admin huquqisiz ishga tushirilsa — tushunarli xabar bilan to’xtasin.

### 10.9 Offline bufer (internet uzilishi uchun)

- Barcha hodisalar avval lokal buferga yoziladi (**bbolt** yoki **SQLite**), keyin WebSocket orqali yuboriladi; server `ack` qilgandan keyingina buferdan o’chiriladi (MQTT QoS 1 o’rniga app darajasidagi tasdiqlash).
- Internet yo’qligida (yoki WebSocket uzilganda) hodisalar saqlanadi, aloqa tiklanganda tartib bilan qayta yuboriladi.
- Bufer cheklangan (masalan 200 MB / 30 kun); to’lsa eng eski past-muhim hodisalar o’chiriladi, on/off va hardware hodisalari saqlanib qoladi.
- Server “offline davr” bilan “o’chiq davr”ni farqlay olsin: heartbeat yo’q edi, lekin keyin kelgan buferda ishlash hodisalari bor → “yoniq, lekin aloqa yo’q edi”.

### 10.10 Yashirin ishlash va o’chirishdan himoya

3.4-bandga qarang (ko’rinmaslik, oddiy userga qarshi himoya, boshqariladigan o’chirish).

## 11. Texnik stack xulosasi

- **Agent:** Go (cross-platform, OS service, Guardian/Collector/Helper, watchdog)
- **Transport:** WebSocket (WSS) — bitta domen ustidan, heartbeat + ping/pong, disconnect orqali offline aniqlash, app darajasidagi ACK. EMQX/MQTT YO’Q.
- **Reverse proxy:** Nginx yoki Caddy — bitta domen, TLS termination, path bo’yicha yo’naltirish, rate limiting.
- **Backend:** Go — bitta binary: REST + `/ws/agent` (telemetriya + bazaga yozish, alohida worker YO’Q) + `/ws/dashboard` (jonli); `coder/websocket`, `pgx`, `sqlc`, `go-redis`; batch writer goroutine, Redis pub/sub (ko’p instance uchun).
- **Umumiy kod:** `pkg/protocol` — agent va server bir xil xabar turlari va imzo tekshiruvidan foydalanadi.
- **DB:** PostgreSQL + TimescaleDB + Redis
- **Admin panel:** React + chart kutubxonasi
- **Lokal bufer:** bbolt / SQLite
- **Installer:** Inno Setup (Win), `.deb`/`.rpm` + systemd (Linux), `.pkg` + launchd (macOS)

## 12. Realistik chegaralar (ortiqcha va’da bermaslik uchun)

- **100% o’chirib bo’lmaydigan dastur yo’q.** Admin huquqi + jismoniy kirish bor odam diskni tozalab OS’ni qayta o’rnatsa — har qanday agent yo’qoladi. Maqsad: oddiy userga qarshi qattiq himoya, adminga qarshi esa markaz ruxsatisiz o’chirishni qiyinlashtirish.
- **Local administrator** baribir `sc delete`, services.msc’da ownership olish yoki PowerShell orqali DACL’ni qayta yozib o’chira oladi. Buni to’liq to’sish faqat Microsoft ELAM/PPL sertifikati bilan mumkin (oddiy loyihaga berilmaydi). Shuning uchun uninstall uchun serverdan imzolangan ruxsat kodi talab qilinadi.
- **Jarayon Task Manager’da ko’rinadi** — yashirish rootkit/zararli dastur usuli, qilinmaydi.
- **Apps ro’yxatidan yashirish** faqat GUI uninstall’ni to’sadi, boshqa yo’llarni emas.

**WebSocket masshtabi bo’yicha (EMQX olib tashlangani uchun muhim):**

- 100 000–500 000 doimiy WebSocket ulanishi og’ir yuk. Go bu borada Python’dan ancha yaxshi (goroutine arzon), lekin hammasini bitta serverga yuklash xavfli: bir nechta instance + reverse proxy load balancing + Redis (status va pub/sub) kerak. Bitta instance necha ulanish ko’tarishini load test (masalan Go’da yozilgan agent simulyatori) bilan aniqlang.
- Reverse proxy ham har ulanishni ushlab turadi: Nginx `worker_connections` va fayl deskriptor limitlarini shunga moslang.
- Agar keyinchalik ulanishlar soni muammo bo’lsa, muqobil yo’l: telemetriya uchun doimiy WebSocket o’rniga davriy **HTTP batch POST** (har N soniyada to’plangan hodisalarni bitta so’rovda yuborish), offline’ni “N vaqt POST kelmadi” orqali aniqlash. Bu ulanish yukini keskin kamaytiradi, lekin buyruqlar (command) real-time yetkazilmaydi — agent keyingi POST paytida oladi. Hozircha topshiriq WebSocket bo’yicha; bu faqat kelajak uchun eslatma.

## 13. Vazifa (bosqichma-bosqich)

Tizimni quyidagi tartibda quring, har bosqichda kod + izoh bering:

1. **Ma’lumotlar bazasi sxemasi va ierarxiya modeli** (PostgreSQL + TimescaleDB): viloyat/tuman/maktab/kompyuter, hardware inventari, hodisa jadvallari, migratsiyalar.
2. **Umumiy protokol paketi** (`pkg/protocol`): xabar turlari, JSON formati, Ed25519 imzo/tekshiruv — agent va server uchun.
3. **Agent (Go):** Guardian + Collector skeleti — service hayot sikli, graceful shutdown, logging, config, watchdog.
4. **Hardware inventari + on/off + dastur kuzatuvi** (Helper orqali) va **lokal bufer** (bbolt/SQLite).
5. **Agent tomonida WebSocket aloqa** (WSS, auth, heartbeat, qayta ulanish, app darajasidagi ACK + bufer qayta yuborish).
6. **Backend server (Go):** `/ws/agent` (qabul qilish, batch writer `CopyFrom`, `ack`), `/ws/dashboard`, REST API (`sqlc` + `pgx`), connection manager, Redis status + pub/sub, graceful shutdown.
7. **Admin panel (React):** kompyuter timeline’i va ierarxik statistika.
8. **Installer** (Inno Setup + Linux/macOS paketlari), reverse proxy (Nginx/Caddy) + TLS, server deploy (systemd/Docker), auto-update, code signing.
