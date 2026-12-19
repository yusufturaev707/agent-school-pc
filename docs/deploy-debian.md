# Backend'ni Debian / Ubuntu serverga o'rnatish

Hamma narsa to'g'ridan-to'g'ri serverga o'rnatiladi: apt paketlari, systemd va nginx.

**Talablar:**
* **Ubuntu 22.04 / 24.04** yoki **Debian 12**. Tizimdagi Python versiyasi muhim emas: kerakli Python 3.12 ni uv
  o'zi yuklab oladi.
* Root (sudo) huquqi.
* Ikki DNS yozuvi shu serverga qaratilgan bo'lishi kerak:
  * `panel.example.uz` — admin panel va API (agentlar ham shu manzildan enroll va update qiladi);
  * `mqtt.example.uz` — agentlarning MQTT ulanishi.

Natijada serverda quyidagilar ishlaydi:

| Xizmat | Port | Kim kira oladi |
|---|---|---|
| nginx (panel + API) | 80, 443 | hamma |
| EMQX (mTLS) | 8883 | faqat sertifikati bor agentlar |
| EMQX (shifrsiz) | 127.0.0.1:1883 | faqat shu serverdagi worker |
| EMQX dashboard | 127.0.0.1:18083 | faqat SSH tunnel orqali |
| uvicorn (API) | 127.0.0.1:8000 | faqat nginx |
| PostgreSQL, Redis | 127.0.0.1 | faqat API va worker |

---

## 1. Asosiy paketlar va tizim foydalanuvchisi

```bash
sudo apt update
sudo apt install -y nginx redis-server curl gnupg lsb-release rsync git
sudo useradd --system --home-dir /opt/school-backend --shell /usr/sbin/nologin school
sudo systemctl enable --now redis-server      # Debian'da sukut bo'yicha faqat 127.0.0.1 da tinglaydi
```

### uv (Python va paketlar menejeri)

```bash
curl -LsSf https://astral.sh/uv/install.sh | sudo env UV_UNMANAGED_INSTALL=/usr/local/bin sh
uv --version

# uv yuklab oladigan Python hamma foydalanuvchiga ochiq papkada tursin.
# Aks holda u /root ichiga tushadi va `school` foydalanuvchisi .venv'ni ishga tushira olmaydi.
echo 'UV_PYTHON_INSTALL_DIR=/opt/uv/python' | sudo tee /etc/uv.env
```

Keyingi qadamlarda uv buyruqlari `sudo env $(cat /etc/uv.env) uv ...` ko'rinishida ishlatiladi.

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

## 3. Backend kodi

Kod GitHub'dan olinadi. Repozitoriy yopiq (private), shuning uchun server unga **deploy key** bilan
kiradi. Deploy key faqat shu bitta repozitoriyga, faqat o'qish uchun ruxsat beradi. Server buzilsa ham,
undagi kalit bilan boshqa repozitoriylaringizga kirib bo'lmaydi va kodni o'zgartirib bo'lmaydi.

### 3.1. Deploy key yaratish (bir marta)

Serverda:

```bash
sudo install -d -m 700 /root/.ssh
sudo ssh-keygen -t ed25519 -N "" -C "school-server deploy key" -f /root/.ssh/school_deploy
sudo cat /root/.ssh/school_deploy.pub          # shu qatorni nusxalang
```

GitHub'da: repozitoriy → **Settings** → **Deploy keys** → **Add deploy key**.
* Title: `school-server`
* Key: nusxalangan qator (`ssh-ed25519 AAAA... school-server deploy key`)
* **Allow write access** belgilanmasin: server faqat o'qiydi.

Serverda SSH'ga shu kalitni ishlatishni aytamiz:

```bash
sudo tee -a /root/.ssh/config >/dev/null <<'EOF'
Host github-school
    HostName github.com
    User git
    IdentityFile /root/.ssh/school_deploy
    IdentitiesOnly yes
EOF
sudo chmod 600 /root/.ssh/config

sudo ssh -T github-school
```

Oxirgi buyruq birinchi marta GitHub'ning kalit barmoq izini (fingerprint) ko'rsatib, tasdiq so'raydi.
Uni docs.github.com'dagi "GitHub's SSH key fingerprints" sahifasi bilan solishtiring, mos kelsa `yes`
deb yozing. Javob `Hi yusufturaev707/agent-school-pc! You've successfully authenticated...` bo'lsa,
hammasi to'g'ri.

### 3.2. Kodni olish

Ikki papka ishlatiladi:

| Papka | Nima turadi |
|---|---|
| `/opt/school-src` | git nusxasi: faqat `git pull` qilinadi, qo'lda o'zgartirilmaydi |
| `/opt/school-backend` | ishlayotgan backend: kod + `.venv` + `certs/` + `.env` |

Ular alohida bo'lgani uchun `git pull` maxfiy fayllarga (`.env`, `certs/`) hech qachon tegmaydi.

```bash
sudo git clone github-school:yusufturaev707/agent-school-pc.git /opt/school-src
sudo mkdir -p /opt/school-backend
sudo rsync -a /opt/school-src/backend/ /opt/school-backend/
cd /opt/school-backend
# .venv yaratadi va aynan uv.lock dagi versiyalarni o'rnatadi (testlarsiz)
sudo env $(cat /etc/uv.env) uv sync --frozen --no-dev
```

`--frozen` bayrog'i `uv.lock`ni o'zgartirmaydi. Serverga kompyuteringizdagi va testdan o'tgan
versiyalarning aynan o'zi tushadi.

> Repozitoriy yopiq bo'lsa ham, `.env`, `certs/`, `*.key` va boshqa maxfiy fayllar unga
> tushmasligi kerak. Repozitoriyga kirish huquqi bor har kim (yoki keyinchalik u ochiq qilinsa, hamma)
> ularni ko'rib qoladi. Bu fayllar `.gitignore` orqali chiqarib tashlangan. Commit'dan oldin
> `git status` bilan tekshirib turing.

## 4. Kalitlar va `.env`

```bash
cd /opt/school-backend
sudo .venv/bin/python scripts/gen_keys.py --out certs --broker-host mqtt.example.uz
sudo cp .env.example .env
sudo nano .env
```

`.env` da albatta o'zgartiriladigan qatorlar:

```ini
JWT_SECRET=<openssl rand -hex 32 natijasi>
ENROLL_TOKEN=<openssl rand -hex 24 natijasi>     # installer'ga yoziladi
DATABASE_URL=postgresql://school:KUCHLI_PAROL@localhost:5432/school
PUBLIC_MQTT_URL=ssl://mqtt.example.uz:8883
```

Huquqlar: fayllar root'ga tegishli bo'ladi, `school` guruhi faqat o'qiy oladi:

```bash
sudo chown -R root:school /opt/school-backend
sudo chmod 750 /opt/school-backend/certs
sudo chmod 640 /opt/school-backend/.env /opt/school-backend/certs/*
```

> `certs/ca.key` va `certs/command.key` — tizimdagi eng maxfiy fayllar. Ularning nusxasini
> serverdan tashqarida, xavfsiz joyda (shifrlangan) saqlang.

## 5. EMQX (MQTT broker)

Konfiguratsiya EMQX **5.8** uchun yozilgan:

```bash
curl -s https://assets.emqx.com/scripts/install-emqx-deb.sh | sudo bash   # EMQX apt repozitoriyasi
apt-cache policy emqx                    # mavjud versiyalarni ko'ring
sudo apt install -y emqx=<5.8.x versiya>
```

Agar repozitoriya ishlamasa, `.deb` faylni emqx.com/downloads saytidan yuklab oling va
`sudo apt install ./emqx-5.8.*.deb` bilan o'rnating.

```bash
cd /opt/school-backend
sudo cp emqx/emqx.conf /etc/emqx/emqx.conf
sudo cp emqx/acl.conf  /etc/emqx/acl.conf
sudo nano /etc/emqx/emqx.conf             # node.cookie ni tasodifiy qatorga almashtiring

sudo mkdir -p /etc/emqx/certs
sudo cp certs/ca.crt certs/broker.crt certs/broker.key /etc/emqx/certs/
sudo chown -R emqx:emqx /etc/emqx/certs
sudo chmod 600 /etc/emqx/certs/broker.key

sudo systemctl enable --now emqx
sudo systemctl status emqx
```

Dashboard'ga kirish uchun o'z kompyuteringizda `ssh -L 18083:127.0.0.1:18083 user@server` ni ishga
tushirib, brauzerda http://localhost:18083 ni oching. Birinchi kirishda `admin` / `public` bilan kirib,
**parolni darhol almashtiring**.

## 6. Bazani tayyorlash va xizmatlarni ishga tushirish

```bash
cd /opt/school-backend
sudo -u school .venv/bin/python -m app.migrate
sudo -u school .venv/bin/python -m app.seed --admin-password 'AdminParoli!'   # 14 viloyat + admin
# Maktablar ro'yxati CSV'da bo'lsa (ustunlar: region_code, district_code, district_name, school_code, school_name):
#   ... -m app.seed --admin-password '...' --schools-csv maktablar.csv

sudo cp deploy/school-api.service deploy/school-worker.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now school-api school-worker
```

Tekshirish:

```bash
systemctl status school-api school-worker
curl -s http://127.0.0.1:8000/api/agent/regions -H "X-Enroll-Token: <ENROLL_TOKEN>" | head
journalctl -u school-worker -f            # "MQTT ulandi: 127.0.0.1:1883" xabarini kuting
```

## 7. Admin panel va nginx

Panel o'z kompyuteringizda yig'iladi (Node.js u yerda bor). Serverga faqat tayyor statik fayllar
ko'chiriladi, serverga Node.js o'rnatish shart emas.

O'z kompyuteringizda (PowerShell):

```powershell
cd C:\Projects\agent-school-pc\frontend
npm ci
npm run build                      # natija: frontend\dist
tar.exe -czf ..\admin-dist.tgz -C dist .
scp ..\admin-dist.tgz user@SERVER_IP:/tmp/
```

Serverda:

```bash
sudo rm -rf /var/www/school-admin && sudo mkdir -p /var/www/school-admin
sudo tar -xzf /tmp/admin-dist.tgz -C /var/www/school-admin
sudo chmod -R a+rX /var/www/school-admin

# Agent yangilanishlari shu papkadan beriladi (https://panel.example.uz/downloads/...)
sudo install -d -m 755 /var/www/school-downloads/agent
```

nginx va HTTPS:

```bash
sudo cp /opt/school-backend/deploy/nginx-school.conf /etc/nginx/sites-available/school
sudo nano /etc/nginx/sites-available/school           # server_name ni o'zgartiring
sudo ln -s /etc/nginx/sites-available/school /etc/nginx/sites-enabled/school
sudo rm -f /etc/nginx/sites-enabled/default
sudo nginx -t && sudo systemctl reload nginx

sudo apt install -y certbot python3-certbot-nginx
sudo certbot --nginx -d panel.example.uz
```

Shundan so'ng https://panel.example.uz ochiladi. Login `admin`, parol esa seed'da berilgan.

## 8. Firewall

```bash
sudo apt install -y ufw
sudo ufw allow OpenSSH
sudo ufw allow 80,443/tcp
sudo ufw allow 8883/tcp          # agentlar MQTT (mTLS)
sudo ufw enable
```

PostgreSQL, Redis, 1883, 8000 va 18083 portlari faqat 127.0.0.1 da tinglaydi, ularni ochish shart emas.

---

## Kodni yangilash

O'z kompyuteringizda o'zgarishlarni GitHub'ga yuboring:

```powershell
cd C:\Projects\agent-school-pc
git status                      # maxfiy fayl yo'qligini tekshiring
git add -A
git commit -m "O'zgarish tavsifi"
git push
```

Serverda:

```bash
cd /opt/school-src && sudo git pull --ff-only
sudo rsync -a --exclude .venv --exclude certs --exclude .env /opt/school-src/backend/ /opt/school-backend/
cd /opt/school-backend
sudo env $(cat /etc/uv.env) uv sync --frozen --no-dev   # paketlar o'zgarmagan bo'lsa, bir zumda tugaydi
sudo systemctl restart school-api school-worker      # yangi migratsiyalar avtomatik qo'llanadi
```

Admin panel o'zgargan bo'lsa, 7-qadamdagi `npm run build` va ko'chirishni takrorlang.

## Zaxira nusxa (backup)

Har kecha bazaning nusxasini olish uchun avval papka yaratiladi:

```bash
sudo install -d -o postgres -g postgres -m 700 /var/backups/school
```

Keyin `/etc/cron.d/school-backup` faylini yarating (14 kundan eski nusxalar o'chiriladi):

```
0 2 * * * postgres pg_dump -Fc school > /var/backups/school/school-$(date +\%F).dump && find /var/backups/school -name '*.dump' -mtime +14 -delete
```

Nusxalarni boshqa serverga ham ko'chiring. `certs/` papkasini alohida, bir marta, xavfsiz joyga saqlang.

## Kompyuterlar soni o'sganda

Bitta server pilot va bir necha o'n ming kompyuter uchun yetadi. 100 000+ kompyuter uchun quyidagilarni ajratish tavsiya etiladi:
1. PostgreSQL alohida kuchli serverga (tez SSD, replika bilan) ko'chiriladi.
2. EMQX bir nechta node'dan iborat klasterga aylantiriladi.
3. `school-worker` bir nechta serverda ishga tushiriladi. Ular `$share/ingest/...` obunasi orqali yukni o'zaro bo'lishadi. Bunday holatda worker EMQX'ga 8883 va `worker.crt` orqali ulanadi (`.env`: `MQTT_TLS=true`).
