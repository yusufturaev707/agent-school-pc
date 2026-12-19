# LOYIHA PROMPTI: Maktab kompyuterlari uchun markazlashgan nazorat tizimi (Endpoint Management)

> Bu hujjat tizimni quruvchi dasturchi yoki AI (masalan Claude Code) uchun to'liq texnik topshiriq.
> Tizimni bosqichma-bosqich qurish talab qilinadi — oxiridagi "VAZIFA" bo'limiga qarang.

---

## 1. KONTEKST VA MAQSAD

Respublika miqyosidagi barcha maktab kompyuterlari davlat mulki. Ularni markazdan nazorat
qilish uchun endpoint management (MDM-ga o'xshash) tizim kerak. Maqsad: kompyuter qachon
ishlagani/o'chiq turganini, qaysi dasturlar ishlatilganini, qanday dasturlar o'rnatilganini
va hardware o'zgarmaganini (qism almashtirilishi/olib qo'yilishining oldini olish) markazdan
kuzatish.

Tizim uch qismdan iborat:
1. Kompyuterlarda background rejimida ishlaydigan agent
2. Markaziy backend + API
3. React admin panel

**Miqyos:** ~10 000 maktab, jami 100 000–500 000 kompyuter.
**OS:** aralash — asosan Windows (Win7/10/11), qisman Linux va macOS.

---

## 2. UMUMIY ARXITEKTURA

```
Agent (Go) ──MQTT/TLS──> Broker (EMQX) ──> Ingestion worker (Python) ──> DB qatlami
                                                                          ├─ PostgreSQL   (ierarxiya, inventar)
                                                                          ├─ TimescaleDB  (vaqt hodisalari)
                                                                          └─ Redis        (jonli status)
Admin panel (React) ──REST + WebSocket──> FastAPI
```

---

## 3. AGENT DASTURI (Go / Golang)

### 3.1 Umumiy talablar
- Til: **Go**. Bitta kod bazadan Windows/Linux/macOS uchun cross-compile.
- Static binary, tashqi runtime talab qilmasin, kam resurs yesin.
- OS xizmati sifatida ishlasin:
  - Windows: Windows Service
  - Linux: systemd service
  - macOS: launchd daemon
- Service kutubxonasi: `github.com/kardianos/service` (cross-platform) yoki
  Windows uchun `golang.org/x/sys/windows/svc`.

### 3.2 Windows arxitekturasi — minimal huquq (least privilege)

Agent bitta emas, 3 ta komponentga bo'linsin. Sababi texnik: Windows service Session 0 da
ishlaydi va foydalanuvchining qaysi oynada ishlayotganini ko'ra olmaydi, shuning uchun
foreground dasturni kuzatish uchun user sessiyasida alohida jarayon kerak. Shuningdek,
tarmoqqa chiqadigan kod iloji boricha kam huquqga ega bo'lishi kerak.

**1) Guardian (guardian.exe) — Windows Service, LocalSystem**
- Vazifasi: watchdog, update o'rnatish/rollback, ACL/DACL himoyasini tiklash, user
  sessiyasida Helper'ni ishga tushirish.
- Tarmoqqa UMUMAN chiqmaydi, port ochmaydi.
- Update faylini Collector yuklaydi; Guardian faqat faqat SYSTEM/Administrators yoza oladigan
  papkadagi nusxada imzo va SHA-256 ni tekshirib, o'rnatadi.
- Collector'dan faqat qat'iy belgilangan buyruqlarni qabul qiladi; ixtiyoriy buyruq yoki
  fayl yo'lini bajarmaydi.
- Kodi iloji boricha kichik bo'lsin (hujum yuzasini kamaytirish uchun).

**2) Collector (agent.exe) — Windows Service, NT SERVICE\SchoolAgent (virtual account)**
- Vazifasi: hardware inventari, o'rnatilgan dasturlar, on/off hodisalari, lokal bufer,
  MQTT aloqasi, update faylini yuklab olish.
- Faqat kerakli privilegiyalar, administrator emas. Keraksiz privilegiyalar
  `RequiredPrivileges` orqali olib tashlansin.
- Biror ma'lumotga huquq yetmasa, butun service huquqi oshirilmaydi: faqat o'sha amal
  Guardian'ga tor buyruq sifatida qo'shiladi.

**3) Helper (agent.exe --helper) — login qilgan foydalanuvchi huquqida**
- Vazifasi: faqat aktiv dastur (foreground window) va ishlatilish vaqtini kuzatish.
- Ma'lumotni Collector'ga ACL bilan himoyalangan named pipe orqali yuboradi; Collector
  uni ishonchsiz manba deb qabul qilib tekshiradi.
- Helper o'ldirilsa, Collector qayd qiladi va Guardian qayta ishga tushiradi.

> **Muhim:** service'ni oddiy user to'xtata olmasligi uning qaysi account ostida
> ishlashiga emas, **service DACL** (ruxsatlar) ga bog'liq. Minimal huquqli Collector ham
> to'g'ri DACL bilan oddiy userga to'xtatilmaydigan bo'ladi.

### 3.3 Linux / macOS
- Shu tamoyil: root faqat Guardian'da; Collector alohida system user ostida.
- Linux: systemd (Guardian root, Collector alohida user). macOS: launchd daemon + user agent.

### 3.4 Himoya va ko'rinmaslik (tamper-resistance)

**Ko'rinmasligi:**
- Rabochiy stolda yorliq (shortcut) YARATILMASIN.
- Start menu papkasi/yorlig'i YO'Q. Tray (soat yonidagi) ikonka YO'Q.
- Settings → Apps / "Add or Remove Programs" ro'yxatida KO'RINMASIN: installer
  `HKLM\...\Uninstall\` registr kalitini YOZMASIN. Shunda GUI orqali uninstall tugmasi
  umuman bo'lmaydi.
- Service nomi aniq va halol (masalan "School Device Agent"), lekin Windows tizim
  komponenti sifatida NIQOBLANMASIN.
- Jarayon Task Manager'da ko'rinadi — uni yashirish (rootkit usullari) QILINMAYDI
  (bu zararli dastur hisoblanadi).

**O'chirishdan himoya (oddiy foydalanuvchiga qarshi):**
- Service DACL: oddiy userga STOP, PAUSE, CHANGE_CONFIG, DELETE huquqlari berilmaydi —
  services.msc yoki Task Manager orqali to'xtata/o'chira olmaydi.
- EXE va config papkalari ACL: faqat SYSTEM va Administrators yoza/o'chira oladi;
  Collector hatto o'z faylini o'zgartira olmaydi.
- Watchdog: jarayon o'ldirilsa yoki fayl o'chirilsa Guardian qayta tiklaydi.
- Uninstaller admin huquqi talab qiladi; oddiy userda UAC o'tmaydi.

**Boshqariladigan o'chirish (faqat admin uchun):**
- Uninstaller FAQAT o'rnatish papkasida turadi (C:\Program Files\SchoolAgent\), Apps
  ro'yxatida emas — admin uni shu joydan qo'lda ishga tushiradi.
- Ishga tushganda admin huquqini (UAC) so'raydi va serverdan olinadigan bir martalik
  imzolangan **ruxsat kodini** talab qiladi. Kod bo'lmasa o'chirmaydi — markaz ruxsatisiz,
  hatto admin ham o'chira olmaydi.
- Uninstaller ikkala service'ni to'xtatadi, himoyani oladi, fayllar va lokal buferni
  tozalaydi, serverga "o'chirildi" xabarini yuboradi.

### 3.5 Agent to'playdigan ma'lumotlar
- Yoqilish/o'chirish hodisalari (power on/off, sleep, wake) — aniq timestamp bilan.
  Windows: `SERVICE_CONTROL_PRESHUTDOWN`/`SHUTDOWN` ushlab, o'chish vaqti aniq yoziladi.
- Ishlagan jarayonlar va qaysi dasturda qancha vaqt ishlangani (foreground window tracking,
  Helper orqali).
- O'rnatilgan dasturlar ro'yxati (Windows: registry Uninstall kalitlari; Linux: dpkg/rpm;
  macOS: /Applications) — o'zgarsa yangilansin.
- Hardware inventari (3.6).
- Heartbeat: har 30–60 soniyada "tirikman" signali.

### 3.6 Hardware inventari va nazorati
- O'rnatish paytida har bir komponent serial raqami bilan yozilsin:
  CPU, motherboard, RAM modullari, disk(lar), video karta, tarmoq adapteri (MAC).
  - Windows: WMI (Win32_Processor, Win32_BaseBoard, Win32_PhysicalMemory, Win32_DiskDrive,
    Win32_VideoController, Win32_NetworkAdapter)
  - Linux: lshw / dmidecode
  - macOS: system_profiler
- Agent davriy tekshiradi: biror komponent serial raqami o'zgarsa yoki yo'qolsa
  (almashtirildi / olib qo'yildi) → darhol serverga OGOHLANTIRISH yuboradi.

---

## 4. INSTALL (o'rnatish) JARAYONI
- O'rnatish vaqtida agent API ga ulanib ierarxik tanlov ko'rsatadi: Viloyat → Tuman → Maktab
  (ma'lumotlar API dan keladi, hardcode emas).
- Tanlangandan so'ng kompyuter maktabga biriktiriladi va unikal `device_id` oladi.
- Shu zahoti hardware inventari to'liq ro'yxatga olinib serverga yuboriladi.
- Server/MQTT endpoint sozlanadi, service'lar o'rnatiladi va ishga tushiriladi.

---

## 5. TRANSPORT (real-time) — MQTT
- Broker: **EMQX** (yuz minglab ulanishga chidaydi).
- Telemetriya (hodisalar, dastur ishlatilishi, hardware o'zgarishi) MQTT topic'lariga yuboriladi.
- Topic strukturasi ierarxik: `schools/{region}/{district}/{school}/{device_id}/...`
- Online/offline aniqlash:
  - Heartbeat + Redis TTL → online holat
  - MQTT **Last Will & Testament** → aloqa uzilsa broker avtomatik "offline/aloqa yo'q" belgilaydi
- Barcha aloqa **MQTT over TLS (mTLS)**.

---

## 6. BACKEND (Python / FastAPI)
- FastAPI: REST API + admin panel uchun WebSocket (jonli dashboard).
- Alohida MQTT ingestion worker: broker'dan hodisalarni olib DB ga yozadi.
- Ma'lumotlar qatlami:
  - **PostgreSQL** → viloyat/tuman/maktab ierarxiyasi, kompyuter kartochkasi, hardware
    inventari, o'rnatilgan dasturlar ro'yxati.
  - **TimescaleDB** (PostgreSQL extension) → vaqt bo'yicha hodisalar: yoqilish/o'chirish,
    dastur ishlatilishi (yil/oy/kun/soat/minut darajasida saqlansin va so'ralsin).
  - **Redis** → jonli online/offline status, tezkor hisoblagichlar.

---

## 7. API / ADMIN PANEL FUNKSIYALARI

**Bitta kompyuter bo'yicha (detal ko'rinish):**
- Timeline: yil/oy/kun/soat/minut bo'yicha qachon o'chiq, qachon yoniq turgani.
- Shu vaqt oralig'ida qaysi dasturlarda, qancha vaqt ishlangani.
- Kompyuterda hozirda o'rnatilgan barcha dasturlar ro'yxati.
- Hardware kartochkasi + o'zgarishlar/ogohlantirishlar tarixi.

**Statistikalar (dinamik, ierarxik: Respublika → Viloyat → Tuman → Maktab):**
- Kompyuterlar holati: ishchi / buzuq, online / offline / aloqa yo'q — sonlar va foizlar.
- Kun davomida eng ko'p ishlatilgan dasturlar (reyting).
- Faol/nofaol kompyuterlar, o'rtacha ishlash vaqti va boshqa kesimlar.
- Hardware o'zgarishi/ogohlantirishlar hisoboti.
- Har bir statistikani sana oralig'i va ierarxiya darajasi bo'yicha filtrlash.
- Agent versiyasi, update holati, rollback tarixi (10.6).

---

## 8. INSTALLER (desktop build, standalone)
- **Windows: Inno Setup** — standalone installer; o'rnatishda viloyat/tuman/maktab tanlash,
  service'larni o'rnatish, hardware ro'yxatga olish, server manzilini sozlash, DACL/ACL va
  auto-restart'ni sozlash.
  Direktivlar: `Uninstallable=yes`, `CreateUninstallRegKey=no` (Apps'da ko'rinmaydi),
  `PrivilegesRequired=admin`, `[Icons]` bo'sh (yorliq yo'q).
- **Linux:** `.deb` va `.rpm` paketlar + systemd service unit.
- **macOS:** `.pkg` installer + launchd daemon.
- Har uchala platformada ham o'rnatish logikasi (maktab tanlash + inventar) bir xil bo'lsin.

---

## 9. XAVFSIZLIK
- Agent ↔ server aloqasi TLS (MQTT over TLS, mTLS — har device o'z sertifikati).
- Serverdan keladigan barcha buyruqlar imzo (signature) bilan tekshiriladi.
- Admin panelga rol asosidagi kirish (RBAC): respublika/viloyat/tuman/maktab darajalari.
- Uninstall va update komandalari server tomonidan imzolanadi.
- Maxfiy ma'lumotlar (device token, kalit) ochiq matnda saqlanmaydi (10.4).

---

## 10. PRODUCTION TALABLARI (agent uchun majburiy)

### 10.1 Graceful shutdown
- Barcha goroutine'lar bitta root `context.Context` dan boshqarilsin; stop signalida context
  cancel qilinadi, `errgroup`/`sync.WaitGroup` bilan hammasi tugashi kutiladi.
- Windows: SCM ga `SERVICE_STOP_PENDING` + wait hint; to'xtash 15 soniyadan oshmasin.
- `SERVICE_CONTROL_PRESHUTDOWN`/`SHUTDOWN` ushlansin ("kompyuter o'chirildi" hodisasini aniq
  yozish uchun).
- To'xtashdan oldin xotiradagi hodisalar lokal buferga flush qilinsin, MQTT toza yopilsin.
- Linux: SIGTERM (systemd `TimeoutStopSec=15`). macOS: SIGTERM (launchd).

### 10.2 Auto restart
- Windows Service Recovery: 1-xato → 5s, 2-xato → 30s, keyingilar → 60s; failure counter
  24 soatda reset. Installer `sc failure` orqali sozlasin; non-crash failure'larda ham restart.
- Linux: systemd `Restart=always`, `RestartSec=5`. macOS: launchd `KeepAlive=true`.
- Guardian va Collector bir-birini kuzatsin (watchdog).

### 10.3 Logging
- Strukturali log (`log/slog`, JSON), darajalar: DEBUG/INFO/WARN/ERROR.
- Fayl: Windows → `C:\ProgramData\SchoolAgent\logs\`, Linux → `/var/log/school-agent/`,
  macOS → `/Library/Logs/SchoolAgent/`.
- Rotation: `lumberjack` — har fayl max 10 MB, 5 ta zaxira, siqilgan, 30 kundan eski
  o'chiriladi. Umumiy log ≤ 100 MB.
- ERROR va undan yuqori loglar serverga ham yuborilsin.
- Log papkasiga oddiy user yoza olmasin.

### 10.4 Configuration
- EXE ichida emas, alohida faylda: Windows → `C:\ProgramData\SchoolAgent\config.yaml`,
  Linux → `/etc/school-agent/config.yaml`, macOS → `/Library/Application Support/SchoolAgent/config.yaml`.
- Tarkibi: server/MQTT manzili, device_id, school_id, heartbeat intervali, log darajasi,
  update kanali.
- ACL: faqat service account va Administrators yoza oladi; oddiy user o'qiy olmaydi.
- Maxfiy ma'lumotlar: Windows → DPAPI (machine scope), macOS → System Keychain,
  Linux → root:600 fayl.
- Server konfiguratsiyaning ayrim qismlarini masofadan yangilay olsin.
- Config buzilsa agent oxirgi ishlagan nusxaga (`config.yaml.bak`) qaytsin.

### 10.5 Least privilege
3.2-bandga qarang (Guardian/Collector/Helper). Qisqacha: SYSTEM faqat kichik Guardian'da;
tarmoq bilan ishlaydigan Collector minimal huquqda; foreground kuzatuv oddiy user Helper'ida.

### 10.6 Auto update + rollback
- Agent davriy update manifestini tekshiradi: versiya, URL, SHA-256, Ed25519 imzo.
  Imzo/hash mos kelmasa — o'rnatilmaydi.
- O'rnatishni Guardian qiladi (Collector o'zini o'zi almashtirmaydi).
- A/B sxema: `versions/{versiya}/`, joriy versiya "current" ko'rsatkichi orqali; eski versiya
  kamida bitta saqlanadi.
- Health check: yangi versiya 10 daqiqada muvaffaqiyatli heartbeat yubormasa yoki 3 marta
  crash bo'lsa → avtomatik rollback va serverga xabar.
- Staged rollout: canary 1% → 10% → 50% → 100%; viloyat/tuman bo'yicha cheklash mumkin.
- Yuklab olishda jitter + tezlik cheklovi (tarmoqni bo'g'masligi uchun).

### 10.7 Code signing
- Windows: barcha EXE/DLL/installer/uninstaller Authenticode (signtool + RFC3161 timestamp),
  EV yoki OV sertifikat (SmartScreen uchun).
- macOS: Developer ID codesign + Apple notarization (notarytool).
- Linux: `.deb`/`.rpm` va repo GPG bilan imzolansin.
- Update fayllari alohida Ed25519 kalit bilan ham imzolanadi (kalit build serverda, repoda emas).
- Imzolash CI/CD'da avtomatik.

### 10.8 Administrator huquqi
- Installer ishga tushganda UAC orqali admin huquqini bir marta so'raydi:
  Inno Setup → `PrivilegesRequired=admin`; Linux → sudo/root; macOS → `.pkg` admin paroli.
- Agent UAC'ni CHETLAB O'TMAYDI va admin huquqini o'zi olmaydi — elevatsiya faqat o'rnatishda,
  texnik xodim tasdig'i bilan.
- O'rnatishdan keyin service'lar o'z account'lari ostida avtomatik ishlaydi; kompyuterdagi
  oddiy foydalanuvchiga admin kerak emas.
- Installer admin huquqisiz ishga tushirilsa — tushunarli xabar bilan to'xtasin.

### 10.9 Offline bufer (internet uzilishi uchun)
- Barcha hodisalar avval lokal buferga yoziladi (**bbolt** yoki **SQLite**), keyin MQTT
  (QoS 1) orqali yuboriladi; server tasdiqlagandan keyingina buferdan o'chiriladi.
- Internet yo'qligida hodisalar saqlanadi, aloqa tiklanganda tartib bilan yuboriladi.
- Bufer cheklangan (masalan 200 MB / 30 kun); to'lsa eng eski past-muhim hodisalar o'chiriladi,
  on/off va hardware hodisalari saqlanib qoladi.
- Server "offline davr" bilan "o'chiq davr"ni farqlay olsin: heartbeat yo'q edi, lekin keyin
  kelgan buferda ishlash hodisalari bor → "yoniq, lekin aloqa yo'q edi".

### 10.10 Yashirin ishlash va o'chirishdan himoya
3.4-bandga qarang (ko'rinmaslik, oddiy userga qarshi himoya, boshqariladigan o'chirish).

---

## 11. TEXNIK STACK XULOSASI
- **Agent:** Go (cross-platform, OS service, Guardian/Collector/Helper, watchdog)
- **Transport:** MQTT (EMQX) + mTLS, heartbeat, Last Will
- **Backend:** Python FastAPI (REST + WebSocket) + alohida MQTT ingestion worker
- **DB:** PostgreSQL + TimescaleDB + Redis
- **Admin panel:** React + chart kutubxonasi
- **Lokal bufer:** bbolt / SQLite
- **Installer:** Inno Setup (Win), `.deb`/`.rpm` + systemd (Linux), `.pkg` + launchd (macOS)

---

## 12. REALISTIK CHEGARALAR (ortiqcha va'da bermaslik uchun)
- **100% o'chirib bo'lmaydigan dastur yo'q.** Admin huquqi + jismoniy kirish bor odam diskni
  tozalab OS'ni qayta o'rnatsa — har qanday agent yo'qoladi. Maqsad: oddiy userga qarshi
  qattiq himoya, adminga qarshi esa markaz ruxsatisiz o'chirishni qiyinlashtirish.
- **Local administrator** baribir `sc delete`, services.msc'da ownership olish yoki PowerShell
  orqali DACL'ni qayta yozib o'chira oladi. Buni to'liq to'sish faqat Microsoft ELAM/PPL
  sertifikati bilan mumkin (oddiy loyihaga berilmaydi). Shuning uchun uninstall uchun serverdan
  imzolangan ruxsat kodi talab qilinadi.
- **Jarayon Task Manager'da ko'rinadi** — yashirish rootkit/zararli dastur usuli, qilinmaydi.
- **Apps ro'yxatidan yashirish** faqat GUI uninstall'ni to'sadi, boshqa yo'llarni emas.

---

## 13. VAZIFA (bosqichma-bosqich)
Tizimni quyidagi tartibda quring, har bosqichda kod + izoh bering:
1. **Ma'lumotlar bazasi sxemasi va ierarxiya modeli** (PostgreSQL + TimescaleDB): viloyat/
   tuman/maktab/kompyuter, hardware inventari, hodisa jadvallari.
2. **Agent (Go):** Guardian + Collector skeleti — service hayot sikli, graceful shutdown,
   logging, config, watchdog.
3. **Hardware inventari + on/off + dastur kuzatuvi** (Helper orqali) va **lokal bufer**.
4. **MQTT aloqa** (TLS, heartbeat, Last Will, QoS 1 + bufer).
5. **Backend ingestion worker + FastAPI** (REST + WebSocket).
6. **Admin panel (React):** kompyuter timeline'i va ierarxik statistika.
7. **Installer** (Inno Setup + Linux/macOS paketlari), auto-update, code signing.
