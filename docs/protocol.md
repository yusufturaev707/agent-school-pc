# Agent ↔ server protokoli

Hamma vaqtlar **UTC, RFC 3339** formatida. Ko'rsatishda Toshkent vaqti (UTC+5) ishlatiladi.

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
  "agent_version": "1.4.2", "csr_pem": "-----BEGIN CERTIFICATE REQUEST-----...",
  "hardware": [{ "kind": "ram", "serial": "...", "model": "...", "vendor": "...", "slot": "DIMM0", "capacity_bytes": 17179869184 }] }
// javob
{ "device_id": "uuid", "device_token": "...", "topic_prefix": "schools/{r}/{d}/{s}/{device_id}",
  "mqtt_url": "ssl://mqtt.example.uz:8883", "cert_pem": "...", "ca_pem": "...",
  "command_public_key": "<base64 Ed25519>", "heartbeat_interval_sec": 60 }
```

Shaxsiy kalit (ECDSA P-256) kompyuterda yaratiladi va **tashqariga chiqmaydi**. Server CSR'ni
o'z CA'si bilan imzolaydi, sertifikatdagi `CN` = `device_id` bo'ladi. EMQX `CN`ni
`clientid` sifatida oladi, ACL esa har bir qurilmani faqat o'z topic'lari bilan cheklaydi.

## 2. MQTT (mTLS, MQTT v5, `clean_session=false`)

### Agent → server (`{prefix}` = `topic_prefix`)

| Topic | QoS | Payload |
|---|---|---|
| `{prefix}/heartbeat` | 0 | `{"ts": "...", "v": "1.4.2", "sid": "<ulanish id>"}`. Har `heartbeat_interval_sec` soniyada yuboriladi |
| `{prefix}/status` | 1 | `{"status": "online" \| "offline" \| "no_connection", "reason": "...", "sid": "..."}` |
| `{prefix}/events` | 1 | `{"batch_id": "uuid", "events": [{"id": "uuid", "type": "...", "ts": "...", "data": {...}}]}` |

**Last Will:** `{prefix}/status` → `{"status": "no_connection", "reason": "lwt", "sid": "..."}`.
Har ulanishda yangi `sid` yaratiladi. Shu sababli eski ulanishdan kechikib kelgan LWT yangi
"online" holatni buzmaydi.

Holatlar qanday farqlanadi:
* `offline` — kompyuter to'g'ri o'chirildi (agent `offline/shutdown` yubordi).
* `no_connection` — kompyuter yoniq bo'lishi mumkin, lekin aloqa yo'q (LWT yoki heartbeat timeout).

### Server → agent

| Topic | Payload |
|---|---|
| `devices/{device_id}/ack` | `{"batch_id": "..."}`. Agent shu batch'ni buferdan **faqat shundan keyin** o'chiradi |
| `devices/{device_id}/cmd` | imzolangan token (4-bo'lim) |

### Hodisa turlari (`events[].type`)

| type | data |
|---|---|
| `power` | `{"kind": "boot" \| "shutdown" \| "sleep" \| "wake" \| "agent_start" \| "agent_stop" \| "unclean_shutdown"}`. Hodisa vaqti `ts` maydonida. Windows Fast Startup bilan "o'chirib-yoqish" ham `shutdown` + `boot` bo'lib keladi. Lekin bu juftlik yoqilgandan keyin (≤ 2 daqiqa) yuboriladi, `ts` esa haqiqiy o'chirilgan vaqtni ko'rsatadi. `sleep` + `wake` ham shu tarzda kechikib keladi |
| `uptime` | `{"start": "...", "end": "..."}`. 5 daqiqalik bo'laklarda keladi. Server ulardan "yoniq" vaqtni yig'adi |
| `app_usage` | `{"app": "chrome.exe", "path": "C:\\...\\chrome.exe", "start": "...", "end": "...", "seconds": 120}`. Har bir sessiya alohida hodisa |
| `hardware_snapshot` | `{"components": [...]}` |
| `hardware_alert` | `{"change": "replaced" \| "removed" \| "added", "kind": "ram", "old": {...}, "new": {...}}`. Har bir o'zgarish alohida hodisa |
| `software_snapshot` | `{"hash": "...", "items": [{"name", "version", "publisher", "installed_on"}]}` |
| `tamper` | `{"what": "helper_killed" \| "guardian_down" \| "collector_stopped" \| "binary_missing" \| "config_restored" \| "bad_command_signature", "detail": "..."}` |
| `agent_log` | `{"level": "ERROR", "msg": "...", "attrs": {...}}` |
| `update_status` | `{"result": "installed" \| "rolled_back" \| "failed", "from_version": "...", "to_version": "...", "reason": "..."}`. Rollback'da `from_version` muammoli versiya, `to_version` esa qaytarilgan versiya bo'ladi |
| `agent_status` | `{"agent_version": "...", "os_version": "...", "hostname": "..."}`. Har ishga tushishda yuboriladi |

Server hodisalarni `event_id` bo'yicha idempotent yozadi (`ON CONFLICT DO NOTHING`).
Shu sababli qayta yuborish xavfsiz.

## 3. Oflayn bufer

* bbolt bazasidan iborat, chegarasi 200 MB va 30 kun.
* To'lganda avval `Low`, keyin `Normal`, eng oxirida `Critical` (power, hardware) hodisalar o'chiriladi.
* Batch'da ko'pi bilan 200 hodisa yoki 256 KB bo'ladi. Bir vaqtda 4 ta batch javob kutishi mumkin.
  60 soniyada `ack` kelmasa, batch qayta yuboriladi.

## 4. Imzolangan tokenlar (buyruq va o'chirish kodi)

Format: `base64url(payload_json) + "." + base64url(ed25519_signature(payload_bytes))`.
Agent avval baytlar imzosini tekshiradi, JSON'ni faqat shundan keyin o'qiydi.
Kalit `command.key` serverda turadi, `command.pub` enroll paytida agentga beriladi.

```jsonc
{"t": "cmd", "d": "<device_id>", "cmd": "resend_inventory" | "check_update" | "config_update",
 "args": {...}, "n": "<nonce>", "e": <unix muddat>}

{"t": "uninstall", "d": "<device_id>", "n": "<nonce>", "e": <unix muddat>}
```

Agent quyidagilarni tekshiradi: `t` turi, `d` o'z ID'si bilan mosligi, `e` muddati o'tmaganligi
va `n` takrorlanmaganligi (replay himoyasi). O'chirish kodi qo'shimcha ravishda
`POST /api/agent/uninstall {"nonce"}` orqali server tomonida "ishlatildi" deb belgilanadi.

## 5. Avtomatik yangilanish

`GET /api/agent/update-manifest?platform=windows-amd64&channel=stable` so'rovi
`Authorization: Bearer <device_token>` sarlavhasi bilan yuboriladi.
Yangilanish bo'lmasa `204`, bo'lsa quyidagi javob keladi:

```json
{"version": "1.4.3", "platform": "windows-amd64", "url": "https://...", "sha256": "<hex>",
 "size_bytes": 13755392, "signature": "<base64 Ed25519>"}
```

* Imzolanadigan xabar: `version + "\n" + platform + "\n" + sha256hex`. Release kaliti faqat
  build serverda turadi. Public kalit binary ichiga build vaqtida yoziladi.
* Kim yangilanishini server hal qiladi: `sha256(device_id + ":" + version) % 100 < rollout_percent`,
  ustiga viloyat va tuman filtrlari qo'llanadi. Bir kompyuter har bosqichda bir xil "guruhda" qoladi,
  shu sababli 1% → 10% → 50% bosqichlari bir-birini o'z ichiga oladi.
* Collector faylni yuklab, imzosini tekshiradi va Guardian'ga topshiradi. Guardian nusxani o'zining
  himoyalangan papkasiga oladi va **qayta tekshiradi**. Keyin `versions/{v}/` ga o'rnatib,
  Collector'ni qayta ishga tushiradi.
* Yangi versiya 10 daqiqa ichida sog'lom heartbeat bermasa yoki 3 marta qulasa, Guardian oldingi
  versiyaga qaytaradi (rollback) va `update_status` yuboradi.
* Ishga tushishda 30 daqiqagacha tasodifiy kechikish (jitter) beriladi, keyin tekshiruv har 6 soatda
  bo'ladi. Yuklash tezligi 512 KB/s bilan cheklangan, shuning uchun 500 000 kompyuter bir vaqtda serverga
  yopirilmaydi.
