# Agentni build qilish va Windows installer yasash

Hamma ish Windows kompyuteringizda bajariladi. Server allaqachon
[deploy-debian.md](deploy-debian.md) bo'yicha ishlab turgan bo'lishi kerak.

Asosiy vosita: `client/build.ps1`. U `make` o'rnini bosadi va qadamlarni to'g'ri tartibda bajaradi:

1. build;
2. Authenticode imzosi;
3. update manifesti;
4. installer.

---

## 0. Kerakli dasturlar (bir marta)

| Dastur | Nima uchun | O'rnatish |
|---|---|---|
| Go 1.27+ | build | `winget install GoLang.Go` (tekshirish: `go version`) |
| Inno Setup 6 | Windows installer (`.exe`) | `winget install JRSoftware.InnoSetup` |
| Windows SDK (`signtool.exe`) | faqat kod imzolash sertifikati bo'lsa | developer.microsoft.com/windows/downloads/windows-sdk |

PowerShell skriptni ishga tushirmasa ("running scripts is disabled on this system"), bir marta shuni bajaring:

```powershell
Set-ExecutionPolicy -Scope CurrentUser RemoteSigned
```

## 1. Update kalitlari (bir marta, umrbod)

```powershell
cd C:\Projects\agent-school-pc\client
go run ./cmd/signtool keygen --out release
```

Ikki fayl paydo bo'ladi:

| Fayl | Nima | Qayerda saqlanadi |
|---|---|---|
| `release.pub` | Ochiq kalit. Har bir agent ichiga yoziladi | `client/` papkasida qoladi |
| `release.key` | **Maxfiy kalit.** Faqat shu bilan imzolangan yangilanishni agent qabul qiladi | Faqat build kompyuterida. Shifrlangan zaxira nusxasini alohida saqlang. **Serverga qo'ymang** |

> `release.key` yo'qolsa, o'rnatilgan agentlarni avtomatik yangilab bo'lmaydi: har kompyuterga
> qayta o'rnatishga to'g'ri keladi. Kalit o'g'irlansa, buzg'unchi barcha kompyuterlarga o'z dasturini
> "yangilanish" qilib tarqata oladi.

Ikkala fayl ham `.gitignore`da, git'ga tushmaydi.

## 2. Serverdan olinadigan ikki qiymat

* **API manzili:** `https://panel.example.uz`. Bu admin panel domeni (`/api` qo'shilmaydi).
* **Enrollment token:** server `.env` faylidagi `ENROLL_TOKEN`:

  ```bash
  sudo grep ENROLL_TOKEN /opt/school-backend/.env
  ```

Ikkalasi to'g'ri ekanini o'z kompyuteringizdan tekshiring. Javobda viloyatlar ro'yxati chiqishi kerak:

```powershell
curl.exe -s https://panel.example.uz/api/agent/regions -H "X-Enroll-Token: TOKEN"
```

## 3. Build va installer

```powershell
cd C:\Projects\agent-school-pc\client
.\build.ps1 -Version 1.0.0 -Installer -ApiUrl https://panel.example.uz -EnrollToken TOKEN
```

Natija:

```
dist\windows-amd64\agent.exe, guardian.exe
dist\installer\SchoolAgentSetup-1.0.0.exe     <- maktablarga shu fayl tarqatiladi
```

Kod imzolash sertifikati (`.pfx`) bo'lsa, oxiriga `-CertPfx C:\certs\code.pfx -CertPassword 'PAROL'` qo'shing.
Shunda `agent.exe`, `guardian.exe` va installerning o'zi ham imzolanadi.

> **Token xavfsizligi.** Token installer ichiga yoziladi. Installer kimning qo'liga tushsa, u
> kompyuterni tizimga ulay oladi. Faylni faqat texnik xodimlarga bering. Token sizib chiqsa, uni
> server `.env` faylida almashtiring (`sudo systemctl restart school-api`) va installerni qayta yasang.
> Allaqachon o'rnatilgan agentlarga bu ta'sir qilmaydi: ular token emas, o'z sertifikati bilan ulanadi.

## 4. Pilot kompyuterga o'rnatish

1. `SchoolAgentSetup-1.0.0.exe` ustida o'ng tugmani bosing → **Run as administrator**.
2. Imzosiz installerda Windows SmartScreen "Windows protected your PC" deb ogohlantiradi. **More info → Run anyway**
   ni bosing. Sertifikat bilan imzolangan bo'lsa, bu oyna chiqmaydi.
3. "Server sozlamalari" sahifasida manzil va token oldindan to'ldirilgan bo'ladi → **Next**.
4. Konsol oynasi ochiladi: **Viloyat → Tuman → Maktab** raqamini tanlaysiz.
5. O'rnatish tugagach, administrator PowerShell'da tekshiring:

   ```powershell
   sc.exe query SchoolGuardian      # STATE: RUNNING
   sc.exe query SchoolAgent         # STATE: RUNNING
   Get-ChildItem C:\ProgramData\SchoolAgent\logs
   ```

6. Admin panelda kompyuter 1–2 daqiqada "online" bo'lib ko'rinadi.
7. Kompyuterni **o'chirib-yoqing** va panelda `shutdown` → `boot` yozilganini ko'ring.

Pilotda maktablardagi antivirus bilan ham sinang. Antivirus agentni bloklasa, `C:\Program Files\SchoolAgent\`
papkasini antivirusning markaziy konsolida istisnoga qo'shing.

### Ommaviy (jim) o'rnatish

Maktab tanlovi so'ralmasligi uchun maktab ID'si beriladi:

```powershell
SchoolAgentSetup-1.0.0.exe /VERYSILENT /SCHOOLID=1205
```

Maktab ID'sini serverdan topish:

```bash
sudo -u postgres psql school -c "SELECT id, code, name FROM schools WHERE name ILIKE '%5-son%';"
```

Bu buyruqni GPO, SCCM yoki boshqa tarqatish vositasi orqali administrator huquqi bilan ishga tushirasiz.

## 5. Yangi versiya chiqarish (avtomatik yangilanish)

O'rnatilgan agentlar har ~6 soatda serverdan yangi versiya bor-yo'qligini so'raydi. Server faqat
siz ruxsat bergan foizdagi kompyuterlarga yangi versiyani beradi.

**1) Build + manifest.** Versiya raqami oldingisidan katta bo'lishi shart:

```powershell
cd C:\Projects\agent-school-pc\client
.\build.ps1 -Version 1.0.1 -Manifest -DownloadBase https://panel.example.uz/downloads/agent
```

Sertifikat bilan imzolasangiz, `-CertPfx`ni shu buyruqqa ham qo'shing. Manifest imzolangan faylning
SHA-256 qiymatini o'z ichiga oladi, shuning uchun faylni keyin qayta imzolab bo'lmaydi.

**2) Faylni serverga yuklash:**

```powershell
scp dist\windows-amd64\agent.exe dist\manifest-windows-amd64.json user@SERVER_IP:/tmp/
```

Serverda:

```bash
V=1.0.1
sudo install -d -m 755 /var/www/school-downloads/agent/$V/windows-amd64
sudo install -m 644 /tmp/agent.exe /var/www/school-downloads/agent/$V/windows-amd64/agent.exe
curl -sI https://panel.example.uz/downloads/agent/$V/windows-amd64/agent.exe | head -1    # HTTP/1.1 200 OK
```

**3) Relizni backend'da ro'yxatga olish.** Login qilib token olinadi. Parol ekranda ko'rinmaydi va
tarixga yozilmaydi:

```bash
read -rsp "admin paroli: " PASS; echo
TOKEN=$(curl -s -X POST https://panel.example.uz/api/auth/login -H 'Content-Type: application/json' \
  -d "{\"username\":\"admin\",\"password\":\"$PASS\"}" \
  | /opt/school-backend/.venv/bin/python -c 'import sys,json; print(json.load(sys.stdin)["access_token"])')
curl -fsS -X POST https://panel.example.uz/api/updates/releases \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  --data-binary @/tmp/manifest-windows-amd64.json
unset PASS TOKEN
```

**4) Asta-sekin tarqatish.** Admin panel → **Yangilanishlar** bo'limida yangi reliz 0% bilan turadi.
Foizni bosqichma-bosqich oshiring: avval 1%, keyin 10%, oxirida 100%.

Har bosqichdan keyin shu sahifadagi **"Rollback'lar"** jadvalini kuzating. Yangi versiya 10 daqiqa
ichida sog'lom ishlamasa yoki 3 marta qulasa, Guardian uni avtomatik ravishda eski versiyaga qaytaradi
va kompyuter shu jadvalda paydo bo'ladi. Rollback'lar ko'paysa, relizni **pauza** qiling.

## 6. Linux va macOS

* **Linux (`.deb` / `.rpm`).** Paket Linux mashinada yig'iladi (masalan serverning o'zida yoki WSL'da).
  Go, `make` va [nfpm](https://nfpm.goreleaser.com) kerak:

  ```bash
  go install github.com/goreleaser/nfpm/v2/cmd/nfpm@latest
  cd client
  make packages-linux VERSION=1.0.0 RELEASE_PUBKEY=$(cat release.pub)     # dist/*.deb, dist/*.rpm
  ```

  O'rnatish: `sudo SCHOOL_AGENT_SERVER=https://panel.example.uz SCHOOL_AGENT_ENROLL_TOKEN=TOKEN apt install ./school-agent_1.0.0_amd64.deb`
* **macOS (`.pkg`).** Faqat Mac kompyuterda yig'iladi: `installer/macos/build-pkg.sh`. Notarizatsiya uchun
  Apple Developer akkaunti kerak.

## 7. Avtomatik variant: GitHub Actions

Kod GitHub'da tursa, `.github/workflows/agent-release.yml` yuqoridagi hamma ishni bajaradi: build, imzo,
Windows/Linux/macOS paketlari va relizni ro'yxatga olish. Buning uchun bitta tag qo'yish kifoya:
`git tag agent-v1.0.1 && git push origin agent-v1.0.1`. Kerakli secret'lar ro'yxati workflow faylining
boshida yozilgan.

Faqat bitta farq bor: workflow fayllarni `downloads.example.uz` manziliga qo'yadi deb hisoblaydi.
Bitta server ishlatsangiz, u yerdagi URL'larni `https://panel.example.uz/downloads/agent/...`ga almashtiring.
