# Serverni Debian / Ubuntu'ga o'rnatish

Server tomoni quyidagilardan iborat: **bitta Go binary** (`school-server`), PostgreSQL + TimescaleDB,
Redis va nginx. Hammasi to'g'ridan-to'g'ri serverga o'rnatiladi (apt, systemd), Docker ishlatilmaydi.

**Talablar:**
* **Ubuntu 22.04 / 24.04** yoki **Debian 12**, root (sudo) huquqi.
* **Bitta domen** shu serverga qaratilgan bo'lishi kerak (masalan `monitoring.example.uz`).

Hamma narsa shu bitta domen orqali ishlaydi:

| Manzil | Nima | Kim ishlatadi |
|---|---|---|
| `https://monitoring.example.uz/` | admin panel (statik fayllar) | administratorlar |
| `https://monitoring.example.uz/api/...` | REST API | admin panel, installer, agent (update, uninstall) |
| `wss://monitoring.example.uz/ws/agent` | agentlarning doimiy ulanishi | maktab kompyuterlari |
| `wss://monitoring.example.uz/ws/dashboard` | jonli holat | admin panel |
| `https://monitoring.example.uz/downloads/` | agent yangilanish fayllari | agent |

Portlar:

| Xizmat | Port | Kim kira oladi |
|---|---|---|
| SSH | 22 | administrator |
| nginx | 80 (HTTPS'ga yo'naltiradi), 443 | hamma |
| school-server | 127.0.0.1:8080 | faqat nginx |
| PostgreSQL, Redis | 127.0.0.1 | faqat school-server |

---

## 1. Asosiy paketlar va tizim foydalanuvchisi

```bash
sudo apt update
sudo apt install -y nginx redis-server git rsync curl gnupg lsb-release ca-certificates
sudo useradd --system --no-create-home --shell /usr/sbin/nologin school
sudo systemctl enable --now redis-server      # sukut bo'yicha faqat 127.0.0.1 da tinglaydi
```

Redis faqat jonli holatni (online/offline) va buyruqlar navbatini saqlaydi. Redis qayta ishga tushsa,
tarixiy ma'lumot yo'qolmaydi: jonli holat agentlarning keyingi heartbeat'larida o'zi tiklanadi.

## 2. PostgreSQL 16 + TimescaleDB

```bash
# PostgreSQL rasmiy repozitoriyasi
sudo apt install -y postgresql-common
sudo /usr/share/postgresql-common/pgdg/apt.postgresql.org.sh -y

# TimescaleDB repozitoriyasi
. /etc/os-release
echo "deb https://packagecloud.io/timescale/timescaledb/$ID/ $(lsb_release -cs) main" \
  | sudo tee /etc/apt/sources.list.d/timescaledb.list
curl -fsSL https://packagecloud.io/timescale/timescaledb/gpgkey \
  | sudo gpg --dearmor -o /etc/apt/trusted.gpg.d/timescaledb.gpg

sudo apt update
sudo apt install -y timescaledb-2-postgresql-16 postgresql-client-16
sudo timescaledb-tune --quiet --yes          # xotira va CPU'ga qarab sozlaydi
sudo systemctl restart postgresql
```

Baza va foydalanuvchini yarating. `KUCHLI_PAROL` ni o'zingiznikiga almashtiring:

```bash
sudo -u postgres psql <<'SQL'
CREATE USER school WITH PASSWORD 'KUCHLI_PAROL';
CREATE DATABASE school OWNER school;
\c school
CREATE EXTENSION IF NOT EXISTS timescaledb;   -- superuser yaratadi, migratsiya faqat ishlatadi
SQL
```

## 3. Go va Node.js

Kod serverning o'zida yig'iladi (`deploy/update.sh`), shuning uchun Go va Node.js kerak.

**Go** rasmiy arxivdan o'rnatiladi (apt'dagi versiya eski). Kerakli versiya `go.mod` faylining
`go` qatorida yozilgan:

```bash
GOV=1.27.5      # go.mod dagi versiya
curl -fsSLO https://go.dev/dl/go$GOV.linux-amd64.tar.gz
sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf go$GOV.linux-amd64.tar.gz
rm go$GOV.linux-amd64.tar.gz
echo 'export PATH=$PATH:/usr/local/go/bin' | sudo tee /etc/profile.d/go.sh
source /etc/profile.d/go.sh
go version
```

> Keyinchalik `go.mod` dagi versiya oshsa, `go build` kerakli toolchain'ni o'zi yuklab oladi.
> Go'ni qo'lda yangilash shart emas.

**Node.js 22** admin panelni yig'ish uchun kerak (NodeSource repozitoriyasidan):

```bash
curl -fsSL https://deb.nodesource.com/setup_22.x | sudo bash -
sudo apt install -y nodejs
node --version
```

## 4. Kodni yuklab olish

Repozitoriy ochiq (public), shuning uchun SSH kalit, token yoki parol kerak emas:

```bash
sudo git clone https://github.com/yusufturaev707/agent-school-pc.git /opt/agent-school-pc
sudo chown -R "$USER": /opt/agent-school-pc      # git pull va build shu foydalanuvchidan bajariladi
```

Repozitoriyda maxfiy narsa yo'q. Sozlamalar va kalitlar repozitoriydan tashqarida, `/etc/school-server/`
papkasida turadi, shuning uchun `git pull` ularga hech qachon tegmaydi.

> Repozitoriy ochiq: undagi hamma narsani istalgan odam ko'radi. `config.yaml`, `*.key`, `release.pub`
> kabi maxfiy fayllar `.gitignore` orqali chiqarib tashlangan. Ularni hech qachon commit qilmang.

## 5. Sozlamalar va imzolash kaliti

```bash
sudo install -d -m 0750 -o root -g school /etc/school-server
sudo cp /opt/agent-school-pc/deploy/config.example.yaml /etc/school-server/config.yaml
sudo chown root:school /etc/school-server/config.yaml
sudo chmod 0640 /etc/school-server/config.yaml
sudo nano /etc/school-server/config.yaml
```

Albatta o'zgartiriladigan qatorlar (`change-me` qolsa, server ishga tushmaydi):

```yaml
database_url: postgres://school:KUCHLI_PAROL@localhost:5432/school
jwt_secret: <openssl rand -hex 32 natijasi>
enroll_token: <openssl rand -hex 24 natijasi>      # installer'ga yoziladi
```

Buyruqlar va uninstall kodlarini imzolash kaliti. Binary hali o'rnatilmagani uchun `go run` ishlatiladi:

```bash
cd /opt/agent-school-pc
go run ./cmd/server keygen -out /tmp/command.key
sudo install -m 0640 -o root -g school /tmp/command.key /etc/school-server/command.key
shred -u /tmp/command.key
```

> `command.key` tizimdagi eng maxfiy fayl: shu kalit bilan imzolangan buyruqni har bir agent bajaradi.
> Nusxasini serverdan tashqarida, shifrlangan holda saqlang. Kalitni **almashtirmang**: agentlar
> enrollment paytida olgan public key'ga ishonadi.

## 6. systemd xizmati

```bash
sudo cp /opt/agent-school-pc/deploy/school-server.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable school-server       # hozircha ishga tushirilmaydi: binary hali yo'q
```

## 7. Build va ishga tushirish

```bash
cd /opt/agent-school-pc
./deploy/update.sh
```

Skript quyidagilarni bajaradi:

1. `git pull`;
2. Go server build;
3. admin panel build (`web/dist` → `/var/www/school-admin`);
4. binary'ni `/usr/local/bin/school-server` ga o'rnatish;
5. `systemctl restart`.

Har ishga tushishda bajarilmagan DB migratsiyalari avtomatik qo'llanadi (`ExecStartPre=... migrate`, `serve` ham o'zi tekshiradi).

Boshlang'ich ma'lumotlar: 14 ta viloyat, 199 ta tuman (SOATO kodlari bilan), real maktablar va respublika
darajasidagi `admin` foydalanuvchi. Maktablar ro'yxati repo ichida — `deploy/data/uz-schools.csv`
(OpenStreetMap'dan, ~5500 maktab koordinatasi bilan; manba va cheklovlari: `deploy/data/README.md`):

```bash
sudo -u school school-server seed -config /etc/school-server/config.yaml \
    -admin-password 'KAMIDA-10-BELGILI-PAROL' \
    -schools-csv /opt/agent-school-pc/deploy/data/uz-schools.csv
```

`-schools-csv` berilmasa — har viloyatga 2 ta tuman va 3 tadan **namunaviy** maktab (faqat sinov uchun).

Keyinchalik ro'yxatni yangilash yoki boshqa (masalan, vazirlikdan olingan) CSV'ni qo'shish — admin paroliga
tegmaydi, takror ishga tushirish xavfsiz (kod bo'yicha yangilanadi):

```bash
sudo -u school school-server import-schools -config /etc/school-server/config.yaml \
    -csv /opt/agent-school-pc/deploy/data/uz-schools.csv
```

Tekshirish:

```bash
systemctl status school-server
curl -s http://127.0.0.1:8080/api/health          # {"ok":true}
journalctl -u school-server -f                     # loglar
```

## 8. nginx va HTTPS

```bash
sudo cp /opt/agent-school-pc/deploy/nginx.conf /etc/nginx/sites-available/school
sudo sed -i 's/monitoring.example.uz/SIZNING-DOMENINGIZ/' /etc/nginx/sites-available/school
sudo ln -s ../sites-available/school /etc/nginx/sites-enabled/school
sudo rm -f /etc/nginx/sites-enabled/default
sudo install -d -m 0755 /var/www/school-downloads      # agent yangilanish fayllari
sudo nginx -t && sudo systemctl reload nginx

sudo apt install -y certbot python3-certbot-nginx
sudo certbot --nginx -d SIZNING-DOMENINGIZ --redirect
```

certbot sertifikatni oladi, konfiguratsiyaga `listen 443 ssl` qo'shadi va 80-portni HTTPS'ga
yo'naltiradi. Sertifikat avtomatik yangilanadi (tekshirish: `systemctl list-timers | grep certbot`).

Brauzerda `https://SIZNING-DOMENINGIZ` manzilini oching va `admin` bilan kiring.

## 9. Firewall

```bash
sudo apt install -y ufw
sudo ufw allow OpenSSH
sudo ufw allow 80,443/tcp
sudo ufw enable
sudo ufw status
```

Boshqa port ochilmaydi: Go server, PostgreSQL va Redis faqat `127.0.0.1` da tinglaydi.

---

## Kodni yangilash

```bash
cd /opt/agent-school-pc && ./deploy/update.sh
```

`deploy/nginx.conf` o'zgargan bo'lsa (masalan, xarita uchun `gzip` va `.mjs` turi qo'shilgan), uni qo'lda qayta
o'rnating — skript nginx sozlamasiga tegmaydi:

```bash
sudo cp /opt/agent-school-pc/deploy/nginx.conf /etc/nginx/sites-available/school
sudo sed -i 's/monitoring.example.uz/SIZNING-DOMENINGIZ/' /etc/nginx/sites-available/school
sudo nginx -t && sudo systemctl reload nginx
```

> Certbot avval shu faylga HTTPS qatorlarini yozgan bo'lsa, nusxalashdan keyin `sudo certbot --nginx -d SIZNING-DOMENINGIZ --redirect`
> ni qayta ishga tushiring (sertifikat qayta olinmaydi, faqat sozlama tiklanadi).

`systemctl restart` paytida server to'g'ri to'xtaydi:

* navbatdagi hodisalar DB'ga yozib bo'linadi;
* agentlar 1001 kodi bilan uziladi va 1–60 soniya ichida (tasodifiy kechikish bilan) qayta ulanadi;
* ack olinmagan hodisalarni agentlar qayta yuboradi, dublikatlar DB'da `ON CONFLICT DO NOTHING` bilan tashlanadi.

## Zaxira nusxa (backup)

```bash
sudo install -d -o postgres -g postgres -m 700 /var/backups/school
```

`/etc/cron.d/school-backup` faylini yarating (har kecha ishlaydi, 14 kundan eski nusxalar o'chiriladi):

```cron
0 2 * * * postgres pg_dump -Fc school > /var/backups/school/school-$(date +\%F).dump && find /var/backups/school -name '*.dump' -mtime +14 -delete
```

`/etc/school-server/` papkasini ham zaxiralang (ayniqsa `command.key`), lekin nusxani serverdan
tashqarida, shifrlangan holda saqlang.

## Kompyuterlar soni o'sganda

Bitta `school-server` jarayoni o'n minglab WebSocket ulanishini ko'tara oladi: har ulanishga ikki
goroutine va bitta fayl deskriptor ketadi. Heartbeat'lar PostgreSQL'ga emas, Redis'ga (pipeline bilan)
yoziladi. Hodisalar esa sekundiga bir marta `COPY` bilan paket qilib yoziladi.

**1. Tizim chegaralari.** `/etc/sysctl.d/90-school.conf` faylini yarating, keyin `sudo sysctl --system`:

```ini
fs.file-max = 2097152
net.core.somaxconn = 65535
net.ipv4.ip_local_port_range = 1024 65535
net.ipv4.tcp_tw_reuse = 1
```

`/etc/nginx/nginx.conf` faylida:

```nginx
worker_rlimit_nofile 1048576;
events { worker_connections 65535; }
```

**2. Bir nechta instance.** nginx har bir agent ulanishini `127.0.0.1:8080` ga alohida TCP ulanish
orqali uzatadi. Bitta manzilga ~64 000 dan ortiq lokal port ochib bo'lmaydi, shuning uchun taxminan
50 000 agentdan oshganda bir nechta instance ishga tushiriladi, har biri o'z portida.

Instance'lar bir-biri bilan Redis orqali ishlaydi: buyruqlar (`commands:<id>`), jonli holat va dashboard
xabarlari hamma instance'ga yetadi. Migratsiyani bir vaqtda faqat bitta instance bajaradi
(PostgreSQL advisory lock).

Ikkinchi instance (8081-port):

```bash
sudo cp /etc/systemd/system/school-server.service /etc/systemd/system/school-server-8081.service
sudo sed -i '/^\[Service\]/a Environment=SCHOOL_LISTEN=127.0.0.1:8081' \
    /etc/systemd/system/school-server-8081.service
sudo systemctl daemon-reload && sudo systemctl enable --now school-server-8081
```

Keyin nginx'da `proxy_pass http://127.0.0.1:8080;` qatorlarini upstream bilan almashtiring:

```nginx
upstream school_backend {
    least_conn;
    server 127.0.0.1:8080;
    server 127.0.0.1:8081;
}
# ... proxy_pass http://school_backend;
```

`deploy/update.sh` faqat `school-server` ni qayta ishga tushiradi: qo'shimcha instance'larni ham
qayta ishga tushirishni unutmang (`sudo systemctl restart school-server-8081`).

**3. PostgreSQL.** Asosiy sozlamalarni `timescaledb-tune` qiladi. Hajm katta bo'lsa, bazani alohida
serverga chiqaring va har bir instance uchun `db_max_conns` ni shunga qarab sozlang.
