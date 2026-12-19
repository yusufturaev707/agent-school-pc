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
┌─────────────── Maktab kompyuteri ───────────────┐          ┌──────────────── Server ────────────────┐
│ Guardian (LocalSystem/root, tarmoqsiz)          │          │                                        │
│   watchdog · update · ACL himoya · Helper ishga │          │  EMQX (mTLS) ──► ingest worker ──► PG  │
│        ▲ IPC (pipe/socket, ACL bilan)           │  MQTT    │                  │   (TimescaleDB)     │
│ Collector (NT SERVICE\SchoolAgent / school-agent)├─────────►│                  ▼                     │
│   inventar · power · bufer (bbolt) · MQTT       │  mTLS    │                Redis ◄── FastAPI ◄── React
│        ▲ IPC                                    │          │           (online holat)  REST + WS    │
│ Helper (foydalanuvchi sessiyasida)              │  HTTPS   │                                        │
│   faol dastur + harakatsizlik                   ├─────────►│  enroll · update manifest · uninstall  │
└─────────────────────────────────────────────────┘          └────────────────────────────────────────┘
```

## Papkalar

| Papka | Nima bor | Til |
|---|---|---|
| [`backend/`](backend) | REST API, WebSocket, MQTT ingestion worker, migratsiyalar | Python 3.12, FastAPI, asyncpg |
| [`client/`](client) | Agent (Guardian, Collector, Helper) va installerlar | Go |
| [`frontend/`](frontend) | Admin panel | React + TypeScript (Vite) |
| [`docs/protocol.md`](docs/protocol.md) | Agent ↔ server protokoli (MQTT topic'lar, xabarlar, imzolar) | — |

## Bosqichlar (spec, 13-bo'lim) va ular qayerda

1. **DB sxema.** `backend/migrations/001_hierarchy.sql` ierarxiya, qurilmalar, hardware tarixi,
   foydalanuvchilar va relizlarni saqlaydi. `002_timeseries.sql` TimescaleDB hypertable'lari, kunlik va
   soatlik continuous aggregate'lar, siqish va saqlash muddatlaridan iborat.
2. **Agent skeleti.** `client/internal/svcrun` xizmat hayot siklini boshqaradi (to'g'ri to'xtash 15 soniyada).
   `logging` JSON log yozadi va rotatsiya qiladi, ERROR loglar serverga ketadi. `config` faylni `.bak`
   nusxasidan tiklaydi. `guardian` watchdog vazifasini bajaradi.
3. **Inventar, on/off va dasturlar.** `inventory` (WMI / sysfs / system_profiler), `power` (boot, shutdown,
   sleep, crash) va `usage` + `helper` (faol oyna) shu ishni qiladi. Oflayn bufer `buffer` paketida
   (bbolt, 200 MB / 30 kun). U to'lganda muhim hodisalar oxirgi bo'lib o'chadi.
4. **MQTT.** `mqttc` paketi: mTLS, heartbeat, Last Will (`no_connection`), QoS 1. Hodisa buferdan faqat
   server `ack` bergandan keyin o'chadi.
5. **Backend.** `app/ingest/worker.py` hodisalarni 16 shard bo'yicha ketma-ket yozadi. `status.py`
   online / offline / no_connection holatlarini kuzatadi. `app/routers/*` REST va WebSocket API'ni beradi.
6. **Admin panel.** `frontend/` qismida ierarxik statistika, kompyuter kartochkasi (kunlik timeline, ish
   vaqti, dasturlar, hardware, ogohlantirishlar), jonli holat va staged rollout boshqaruvi bor.
7. **Installer va update.** `client/installer/` ichida Inno Setup, deb/rpm (nfpm) va macOS pkg bor.
   `update` paketi Ed25519 imzo va SHA-256 tekshiradi, A/B versiyalarni boshqaradi. 10 daqiqalik health
   check yoki 3 marta qulash bo'lsa rollback qiladi. CI: `.github/workflows/agent-release.yml`.

## Serverga o'rnatish (backend + admin panel)

Backend Debian / Ubuntu serverda to'g'ridan-to'g'ri ishlaydi: apt paketlari, systemd va nginx.
To'liq qadamma-qadam qo'llanma: **[docs/deploy-debian.md](docs/deploy-debian.md)**.

Kod serverga yopiq GitHub repozitoriyidan, faqat o'qish huquqi bor deploy key orqali olinadi
(qo'llanmaning 3-bo'limi):

```bash
sudo git clone github-school:yusufturaev707/agent-school-pc.git /opt/school-src
```

Qisqacha:

| Komponent | Qanday ishlaydi |
|---|---|
| PostgreSQL 16 + TimescaleDB | apt (`timescaledb-2-postgresql-16`) |
| Redis | apt (`redis-server`) |
| EMQX 5.8 | apt / `.deb`, konfiguratsiya `backend/emqx/` dan `/etc/emqx/` ga ko'chiriladi |
| API | systemd: `backend/deploy/school-api.service` (uvicorn, 127.0.0.1:8000) |
| Worker | systemd: `backend/deploy/school-worker.service` |
| Admin panel | `npm run build` natijasi (`frontend/dist`) nginx orqali beriladi: `backend/deploy/nginx-school.conf` |

Migratsiyalar `school-api` har ishga tushganda avtomatik qo'llanadi. Kod yangilangach,
`sudo systemctl restart school-api school-worker` buyrug'i yetarli.

Python paketlari **uv** bilan boshqariladi. Ro'yxat `backend/pyproject.toml` da, aniq versiyalar
`backend/uv.lock` da turadi (ikkalasi ham git'ga qo'shiladi).

```bash
cd backend
uv sync                      # .venv + hamma paketlar (testlar bilan)
uv run pytest -q             # testlar
uv run ruff check .          # lint
uv add paket==1.2.3          # yangi paket qo'shish (uv.lock avtomatik yangilanadi)
```

## Agent

Build qilish, installer yasash va yangi versiya chiqarish bo'yicha qadamma-qadam qo'llanma:
**[docs/build-client.md](docs/build-client.md)**.

```powershell
cd client
go test ./...
.\build.ps1 -Version 1.0.0 -Installer -ApiUrl https://panel.example.uz -EnrollToken TOKEN   # Windows
```

Linux/macOS'da `make build VERSION=1.0.0 RELEASE_PUBKEY=$(cat release.pub)` ishlatiladi.

O'rnatmasdan sinab ko'rish uchun `SCHOOLAGENT_HOME` beriladi. Shunda hamma fayllar shu papkaga yoziladi:

```bash
SCHOOLAGENT_HOME=./devhome go run ./cmd/agent enroll --server https://panel.example.uz --token <ENROLL_TOKEN>
SCHOOLAGENT_HOME=./devhome go run ./cmd/agent service       # Ctrl+C bilan to'xtatiladi
go run ./cmd/agent inventory                                 # bu kompyuter hardware'ini ko'rsatadi
```

## Production'ga chiqarish

| Qadam | Qayerda |
|---|---|
| Server kalitlari (`ca.key`, `command.key`) | `scripts/gen_keys.py`. Ularni Vault/HSM'da saqlang |
| Update imzolash kaliti | `go run ./cmd/signtool keygen`. Faqat CI secret'ida turadi, serverda **emas** |
| EMQX | `backend/emqx/emqx.conf`. Tashqariga faqat 8883 (mTLS) ochiq; 1883 va dashboard faqat 127.0.0.1 da |
| Windows installer | `client\build.ps1 -Version … -Installer -ApiUrl … -EnrollToken …` (ichida Inno Setup) |
| Ommaviy o'rnatish | `SchoolAgentSetup.exe /VERYSILENT /SCHOOLID=1205` (GPO / SCCM orqali) |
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
* Backend unit testlari va ruff.
* Go testlari (buffer, signing, inventory, power, usage, update, config).
* Agent Windows, Linux va macOS uchun (amd64/arm64) kompilyatsiya bo'ladi.
* Windows'da haqiqiy hardware inventari olindi.
* Collector ishga tushib, 0,5 soniyada to'g'ri to'xtadi. Buzilgan config `.bak`dan tiklandi.
* `signtool` imzosi Python (cryptography) tomonida mustaqil tekshirildi.
* Admin panelning typecheck'i va build'i o'tdi. Sahifalar soxta ma'lumot bilan yorug' va qorong'i rejimda
  chizilib, ko'z bilan tekshirildi.

**Tekshirilmagan (muhit yo'q edi):**
* Serverdagi to'liq stek: ingest worker, EMQX ACL, TimescaleDB aggregate'lari, systemd va nginx fayllari
  (`docs/deploy-debian.md` bo'yicha birinchi o'rnatishda tekshiring).
* Inno Setup kompilyatsiyasi.
* Windows xizmati sifatida haqiqiy o'rnatish (SCM, DACL, recovery).
* Linux paketlari va macOS pkg/notarizatsiya.
* CI workflow.

Pilot maktabda sinashdan oldin bularni alohida tekshiring.
