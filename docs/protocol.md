# Agent ↔ server protokoli

Hamma vaqtlar **UTC, RFC 3339** formatida. Ko'rsatishda Toshkent vaqti (UTC+5) ishlatiladi.
Xabarlarning Go struct'lari [`pkg/protocol`](../pkg/protocol) paketida: agent ham, server ham shu
paketni import qiladi, shuning uchun ikki tomon formati har doim bir xil.

Hamma narsa **bitta domen**, bitta port (443) orqali ishlaydi:

| Kanal | Manzil | Nima uchun |
|---|---|---|
| HTTPS | `/api/agent/...` | enrollment (bir marta), update manifesti, uninstall tasdig'i |
| WSS | `/ws/agent` | doimiy ulanish: heartbeat, hodisalar, inventar, ack, buyruqlar |

## 1. Enrollment (HTTPS, bir marta, o'rnatish paytida)

Sarlavhada `X-Enroll-Token: <installer bilan tarqatilgan token>` yuboriladi.

| So'rov | Javob |
|---|---|
| `GET /api/agent/regions` | `[{id, name}]` |
| `GET /api/agent/regions/{id}/districts` | `[{id, name}]` |
| `GET /api/agent/districts/{id}/schools` | `[{id, name}]` |
| `POST /api/agent/enroll` | quyida |

```jsonc
// so'rov
{ "school_id": 1205, "hostname": "PC-07", "os": "windows", "os_version": "...",
  "agent_version": "1.4.2",
  "hardware": [{ "kind": "ram", "serial": "...", "model": "...", "vendor": "...", "slot": "DIMM0", "capacity_bytes": 17179869184 }] }
// javob
{ "device_id": "uuid", "device_token": "<maxfiy>", "command_public_key": "<base64 Ed25519>",
  "heartbeat_interval_sec": 60 }
```

* `device_token` faqat bir marta, shu javobda keladi. Serverda uning faqat SHA-256 xeshi saqlanadi.
  Agent tokenni Windows'da DPAPI, macOS'da Keychain, Linux'da 0600 huquqli fayl ichida saqlaydi.
* WebSocket manzili server manzilidan hosil qilinadi: `https://<domen>` → `wss://<domen>/ws/agent`.

## 2. WebSocket ulanishi (`wss://<domen>/ws/agent`)

Har bir WebSocket matn xabari bitta JSON obyektdan iborat va `type` maydoniga ega.

```
agent                                   server
  │── WebSocket handshake ─────────────►│
  │── {"type":"auth", ...} ────────────►│   10 soniya ichida kelishi shart (aks holda 4408)
  │◄──────────────── {"type":"auth_ok"} │   token noto'g'ri bo'lsa: yopish 4401
  │── event / inventory / hw_alert ────►│   (avval buferdagi eski hodisalar)
  │◄──────── {"type":"ack", event_ids}  │   faqat DB'ga yozilgandan keyin
  │── heartbeat (har 30–60 s) ─────────►│
  │◄──────────────────── command ───────│   imzolangan buyruq (istalgan payt)
  │◄──────── ping / pong (har 30 s) ───►│
```

### Agent → server

| `type` | Maydonlar | Izoh |
|---|---|---|
| `auth` | `device_id`, `token`, `version` | Ulanishdagi birinchi xabar. Token URL'da **uzatilmaydi** |
| `heartbeat` | `ts` | Har `heartbeat_interval_sec` (30–60) soniyada. Server faqat Redis'ga yozadi |
| `event` | `event_id`, `kind`, `ts`, `payload` | Vaqt bo'yicha hodisa (3-bo'lim) |
| `inventory` | `event_id`, `ts`, `hardware?`, `software?`, `peripherals?` | To'liq ro'yxat. Qismlardan biri yoki bir nechtasi bo'ladi |
| `hw_alert` | `event_id`, `ts`, `change`, `kind`, `old?`, `new?` | `change`: `replaced` \| `removed` \| `added` |

```jsonc
{"type":"auth","device_id":"8c1e…","token":"…","version":"1.4.2"}
{"type":"heartbeat","ts":"2026-12-19T08:00:00Z"}
{"type":"event","event_id":"01JF…","kind":"power","ts":"2026-12-19T07:58:12Z","payload":{"kind":"boot"}}
{"type":"inventory","event_id":"01JF…","ts":"…","software":{"hash":"…","items":[{"name":"7-Zip","version":"24.08","publisher":"Igor Pavlov","installed_on":"2025-03-01","size_bytes":5939200,"location":"C:\\Program Files\\7-Zip\\","scope":"machine","icon_key":"exe:7zfm.exe"}]}}
{"type":"inventory","event_id":"01JF…","ts":"…","caps":["peripherals"],"peripherals":{"hash":"…","items":[{"id":"{6d2a…}","kind":"mouse","name":"Mouse 2.4G Receiver","vendor":"VGN","bus":"usb","usb_id":"3554:F58A"}]}}
{"type":"hw_alert","event_id":"01JF…","ts":"…","change":"replaced","kind":"ram","old":{…},"new":{…}}
```

`event_id` agentda yaratiladigan **ULID** (vaqt bo'yicha tartiblanadigan 26 belgili ID).

**Dastur maydonlari (agent 1.2+, ixtiyoriy):** `size_bytes` — registrdagi `EstimatedSize`; `location` —
`InstallLocation`; `scope` — `machine` (HKLM, barcha foydalanuvchilar) yoki `user` (bitta profil);
`icon_key` — ikonka kaliti (7-bo'lim). Eski agent bu maydonlarni yubormaydi — server bo'sh saqlaydi.

**Tashqi qurilmalar (`peripherals`, agent 1.2+).** Agent har daqiqada ulangan qurilmalarni yig'adi va
ro'yxat `hash`'i o'zgarganda (yoki `resend_inventory` buyrug'ida) yuboradi. `kind`: `keyboard`, `mouse`,
`storage`, `phone`, `camera`, `monitor`, `printer`, `audio`, `gamepad`, `scanner`, `reader`, `biometric`,
`network`, `other`; `bus`: `usb`, `bluetooth`, `internal`, `network`, `display`, `other`. Qurilma kaliti —
`kind:id` (`id` — Windows ContainerId, USB VID:PID+seriya yoki monitor EDID seriyasi). Server oldingi
ro'yxat bilan solishtirib `connected` / `disconnected` hodisalarini yozadi (birinchi ro'yxatda hodisa
yozilmaydi); `ts` oxirgi saqlangandan eski bo'lsa ro'yxat e'tiborsiz qoldiriladi. Xato bilan yig'ilgan
(bo'sh) ro'yxat yuborilmaydi — aks holda barcha qurilmalar "uzildi" bo'lib ko'rinardi.

### Server → agent

| `type` | Maydonlar | Izoh |
|---|---|---|
| `auth_ok` | — | Token qabul qilindi. Agent shundan keyin buferni yubora boshlaydi |
| `ack` | `event_ids` | Shu hodisalar DB'ga yozildi. Bitta xabarda ko'pi bilan 5000 ta ID bo'ladi |
| `command` | `signed` | Imzolangan buyruq (5-bo'lim) |

### Yopilish kodlari

| Kod | Kim yopadi | Ma'nosi | Agent nima qiladi |
|---|---|---|---|
| 1000 + sabab `shutdown` | agent | kompyuter o'chyapti (Windows Fast Startup ham) | yoqilguncha ulanmaydi (server: **offline**) |
| 1000 + sabab `sleep` | agent | kompyuter uyquga ketyapti | uyg'onguncha ulanmaydi (server: **offline**, sababi `sleep`) |
| 1000 + sabab `agent_stop` | agent | faqat agent to'xtadi | — (server: **no_connection**) |
| 1001 | server | server qayta ishga tushyapti | odatdagi backoff bilan qayta ulanadi |
| 4401 | server | token noto'g'ri yoki kompyuter tizimdan o'chirilgan | 60 soniyada bir urinadi |
| 4408 | server | `auth` 10 soniyada kelmadi | qayta ulanadi |
| 4409 | server | shu kompyuter yangi ulanish ochdi, eskisi yopildi | (eski ulanish) |

## 3. Hodisa turlari (`event.kind`)

| kind | payload |
|---|---|
| `power` | `{"kind": "boot" \| "shutdown" \| "sleep" \| "wake" \| "agent_start" \| "agent_stop" \| "unclean_shutdown"}`. Hodisa vaqti `ts` maydonida. Windows Fast Startup bilan "o'chirib-yoqish" ham `shutdown` + `boot` bo'lib keladi. `shutdown` o'chish paytida darhol yuboriladi: Suspend signali kelganda agent System jurnalida oxirgi 2 daqiqadagi `User32/1074` ("o'chirish so'raldi") yozuvini qidiradi. Topilmasa, juftlik yoqilgandan keyin (≤ 2 daqiqa) Kernel-Boot/27 bo'yicha aniqlanadi, `ts` esa haqiqiy o'chirilgan vaqtni ko'rsatadi. `sleep` + `wake` har doim uyg'ongandan keyin keladi |
| `uptime` | `{"start": "...", "end": "..."}`. Ko'pi bilan 5 daqiqalik bo'laklar. Server ulardan "yoniq" vaqtni yig'adi |
| `app_usage` | `{"app": "chrome.exe", "path": "C:\\...\\chrome.exe", "start": "...", "end": "...", "seconds": 120}`. Har sessiya alohida hodisa |
| `tamper` | `{"what": "helper_killed" \| "guardian_down" \| "collector_stopped" \| "binary_missing" \| "config_restored" \| "bad_command_signature", "detail": "..."}`. `helper_killed` faqat foydalanuvchi seansi davom etayotganda Helper yo'qolsa yuboriladi; o'chirish, qayta yuklash va hisobdan chiqishda (Windows hamma dasturni to'xtatadi) yuborilmaydi |
| `agent_log` | `{"level": "ERROR", "msg": "...", "attrs": {...}}` |
| `update_status` | `{"result": "installed" \| "rolled_back" \| "failed", "from_version": "...", "to_version": "...", "reason": "..."}`. Rollback'da `from_version` muammoli versiya, `to_version` esa qaytarilgan versiya bo'ladi |
| `agent_status` | `{"agent_version": "...", "os_version": "...", "hostname": "...", "machine_uuid": "4C4C4544-...", "local_ip": "192.168.1.23", "mac": "AA:BB:CC:DD:EE:FF", "net_iface": "Ethernet"}`. Har ishga tushishda va tarmoq manzili o'zgarganda (har 5 daqiqada tekshiriladi) yuboriladi. `machine_uuid` — SMBIOS tizim UUID'i (Linux'da root bo'lmasa `/etc/machine-id`); `local_ip`/`mac`/`net_iface` — serverga chiqadigan faol tarmoq kartasi. Bo'sh maydon — aniqlanmadi (server avvalgisini saqlaydi). Public IP agentdan kelmaydi: server uni ulanish manzilidan oladi (nginx ortida — `X-Real-IP`, faqat loopback'dan kelganda) |

Server noto'g'ri hodisani (masalan, `ts` 400 kundan eski yoki uptime bo'lagi 5 daqiqadan uzun) DB'ga
yozmaydi, lekin baribir `ack` qiladi: aks holda agent uni abadiy qayta yuborgan bo'lardi.

## 4. Ishonchli yetkazish va holat

**Agent tomoni:**
* Har hodisa **avval** lokal buferga (bbolt, 200 MB / 30 kun) yoziladi, keyin yuboriladi.
* Buferdan faqat `ack` kelgandan keyin o'chiriladi. Bir vaqtda ko'pi bilan 1000 ta hodisa javob kutadi.
* 60 soniya ichida hech qanday `ack` kelmasa yoki ulanish uzilsa, tasdiqlanmagan hodisalar qayta yuboriladi.
* Bufer to'lganda avval `Low`, keyin `Normal` va eng oxirida `Critical` (power, hardware) hodisalar o'chadi.
* Qayta ulanish: 1 s → 2 s → 4 s … → 60 s, har biriga tasodifiy kechikish (jitter) qo'shiladi. Shu
  sababli server qayta ishga tushganda 500 000 agent bir soniyada yopirilib kelmaydi. Ulanish 1 daqiqa
  barqaror ishlasa, kechikish yana 1 soniyadan boshlanadi.

**Server tomoni:**
* Hodisalar navbatga tushadi va har 1 soniyada (yoki 5000 ta to'planganda) bitta `COPY` bilan yoziladi.
  `ack` faqat tranzaksiya muvaffaqiyatli tugagandan keyin yuboriladi.
* Yozish `event_id` bo'yicha idempotent (`ON CONFLICT DO NOTHING`), shuning uchun qayta yuborish xavfsiz.
* Navbat to'lsa, server ulanishdan o'qishni to'xtatib turadi (backpressure). TCP orqali agent ham sekinlashadi.

**Holatlar** (`devices.status`):

| Holat | Qachon |
|---|---|
| `online` | ulanish ochiq, `device:{id}:alive` kaliti Redis'da bor (TTL 90 s, har heartbeat'da yangilanadi) |
| `offline` | kompyuter o'chirildi yoki uyquga ketdi (agent `shutdown` yoki `sleep` sababi bilan yopdi). Farqi `status_events.reason` da; kartochkada `status_reason` |
| `no_connection` | kompyuter yoniqmi yoki o'chiqmi — **noma'lum**: ulanish kutilmaganda uzildi (internet, tok), agent to'xtatildi yoki 90 soniya heartbeat kelmadi |

Agent uyqu yoki o'chish haqida 2–4 soniya ichida xabar berishi kerak. Tarmoq bundan oldin uzilsa, holat
`no_connection` bo'ladi, aniq hodisa esa kompyuter yoqilgach keladi. Xronologiyada (`/timeline`) kompyuter
qaytguncha bo'lgan vaqt `off` emas, `unknown`.

Ulanish uzilishi bilan holat **darhol** yangilanadi. Uzilish sezilmagan holatlar uchun (masalan, tarmoq
kabeli sug'urib olinganda) server har 15 soniyada muddati o'tgan kalitlarni tekshiradi.

## 5. Imzolangan tokenlar (buyruq va o'chirish kodi)

Format: `base64url(payload_json) + "." + base64url(ed25519_signature(payload_bytes))`.
Agent avval baytlar imzosini tekshiradi, JSON'ni faqat shundan keyin o'qiydi.
`command.key` serverda turadi, unga mos public key enrollment paytida agentga beriladi.

```jsonc
// buyruq — {"type":"command","signed":"<token>"} ichida keladi
{"t": "cmd", "d": "<device_id>", "cmd": "update" | "config" | "resend_inventory",
 "args": {...}, "n": "<nonce>", "e": <unix muddat>}

// o'chirish kodi — admin paneldan olinadi va kompyuterda kiritiladi
{"t": "uninstall", "d": "<device_id>", "n": "<nonce>", "e": <unix muddat>}
```

* Agent quyidagilarni tekshiradi: `t` turi, `d` o'z ID'si bilan mosligi, `e` muddati o'tmaganligi va
  `n` takrorlanmaganligi (replay himoyasi).
* `config` buyrug'i faqat `heartbeat_interval_sec`, `log_level`, `update_channel` kalitlarini o'zgartira
  oladi. Server manzili va device_id masofadan o'zgartirilmaydi.
* Buyruq kompyuter oflayn bo'lsa, Redis'da 10 daqiqa saqlanadi va agent ulanganda yetkaziladi.
  Bir nechta server instance bo'lsa, buyruq Redis pub/sub (`commands:{device_id}`) orqali agent ulangan
  instance'ga yetadi.
* O'chirish kodi qo'shimcha ravishda `POST /api/agent/uninstall {"nonce"}` orqali server tomonida
  "ishlatildi" deb belgilanadi.

## 6. Avtomatik yangilanish

`GET /api/agent/update-manifest?platform=windows-amd64&channel=stable` so'rovi
`Authorization: Bearer <device_token>` sarlavhasi bilan yuboriladi.
Yangilanish bo'lmasa `204`, bo'lsa quyidagi javob keladi:

```json
{"version": "1.4.3", "platform": "windows-amd64", "url": "https://...", "sha256": "<hex>",
 "size_bytes": 13755392, "signature": "<base64 Ed25519>"}
```

* Imzolanadigan xabar: `version + "\n" + platform + "\n" + sha256hex`. Release kaliti faqat build
  kompyuterida (yoki CI secret'ida) turadi. Public kalit binary ichiga build vaqtida yoziladi.
* Kim yangilanishini server hal qiladi: `sha256(device_id + ":" + version)` ning birinchi 4 bayti
  `% 100 < rollout_percent`. Ustiga viloyat va tuman filtrlari qo'llanadi. Bir kompyuter har bosqichda
  bir xil "guruhda" qoladi, shuning uchun 1% → 10% → 50% bosqichlari bir-birini o'z ichiga oladi.
* Collector faylni yuklab oladi, imzosini tekshiradi va Guardian'ga topshiradi. Guardian nusxani o'zining
  himoyalangan papkasiga oladi va **qayta tekshiradi**. Keyin `versions/{v}/` ga o'rnatib, Collector'ni
  qayta ishga tushiradi.
* Yangi versiya 10 daqiqa ichida sog'lom ishlamasa yoki 3 marta qulasa, Guardian oldingi versiyaga
  qaytaradi (rollback) va `update_status` yuboradi.
* Ishga tushishda 30 daqiqagacha tasodifiy kechikish beriladi, keyin tekshiruv har 6 soatda bo'ladi.
  `update` buyrug'i tekshiruvni darhol boshlaydi. Yuklash tezligi 512 KB/s bilan cheklangan.

## 7. Dastur ikonkalari (HTTPS, qurilma tokeni bilan)

Agent o'rnatilgan dasturlarning (registrdagi `DisplayIcon`) va foydalanuvchi ishlatgan dasturlarning
(helper, faol oyna jarayoni) ikonkasini 48×48 PNG qilib ajratadi va serverga yuboradi.

* **Kalit:** `exe:<fayl nomi kichik harfda>` (`exe:chrome.exe`) yoki `sw:<dastur nomi kichik harfda>`.
  O'rnatuvchi keshidagi (`Package Cache`, `Windows\Installer`) va `unins*.exe` fayllar `sw:` kalit oladi.
* `POST /api/agent/icons/check` — `{"items":[{"key":"exe:chrome.exe","sha256":"…"}]}` → `{"missing":["<sha>"]}`.
  Server kalit→sha bog'lanishini saqlaydi; bitta kompyuterda 5+ kalitga tegishli sha umumiy
  (o'rnatuvchi) ikonka deb belgilanadi va ko'rsatilmaydi.
* `POST /api/agent/icons` — `{"icons":[{"sha256":"…","png":"<base64>"}]}`; bir so'rovda ≤40 ta va ≤1 MB,
  bitta PNG ≤64 KB. Server sha va PNG imzosini tekshiradi.
* Agent yuborganlarini `icons.json`'da eslab qoladi: o'zgarmaganini qayta yubormaydi, to'liq tekshiruv
  sutkada bir marta.
* Panel: `POST /api/devices/{id}/app-icons` (shu kompyuter, bo'lmasa boshqa kompyuterlardagisi) va
  `POST /api/app-icons/map` → `{"icons":{"<kalit>":"<sha>"}}`; rasm — `GET /api/app-icons/{sha}`
  (ochiq, `immutable` kesh, `nosniff`).

## 8. Admin panel WebSocket'i (`wss://<domen>/ws/dashboard`)

Birinchi xabar: `{"type":"auth","token":"<JWT>"}` (10 soniya ichida). Javob: `{"type":"auth_ok"}`.
Keyin server foydalanuvchi ko'rish huquqiga ega bo'lgan kompyuterlar bo'yicha xabar yuboradi:

```jsonc
{"type":"status","device_id":"…","region_id":1,"district_id":5,"school_id":42,
 "ts":"…","status":"offline","reason":"shutdown"}
{"type":"alert","device_id":"…","alert_id":901,"category":"hardware","kind":"ram", …}
```
