# Agentni build qilish va Windows installer yasash

Hamma ish Windows kompyuteringizda bajariladi. Server allaqachon
[deploy-debian.md](deploy-debian.md) bo'yicha ishlab turgan bo'lishi kerak.

Asosiy vosita: repozitoriy ildizidagi `build.ps1`. U `make` o'rnini bosadi va qadamlarni to'g'ri tartibda bajaradi:

1. build;
2. Authenticode imzosi;
3. update manifesti;
4. installer.

---

## 0. Kerakli dasturlar (bir marta)

| Dastur | Nima uchun | O'rnatish |
|---|---|---|
| Go (`go.mod` dagi versiya) | build | `winget install GoLang.Go` (tekshirish: `go version`) |
| Inno Setup 6 | Windows installer (`.exe`) | `winget install JRSoftware.InnoSetup` |
| Windows SDK (`signtool.exe`) | faqat kod imzolash sertifikati bo'lsa | developer.microsoft.com/windows/downloads/windows-sdk |

PowerShell skriptni ishga tushirmasa ("running scripts is disabled on this system"), bir marta shuni bajaring:

```powershell
Set-ExecutionPolicy -Scope CurrentUser RemoteSigned
```

## 1. Update kalitlari (bir marta, umrbod)

```powershell
cd C:\Projects\agent-school-pc
go run ./cmd/signtool keygen --out release
```

Ikki fayl paydo bo'ladi:

| Fayl | Nima | Qayerda saqlanadi |
|---|---|---|
| `release.pub` | Ochiq kalit. Har bir agent ichiga yoziladi | repozitoriy ildizida qoladi (git'ga tushmaydi) |
| `release.key` | **Maxfiy kalit.** Faqat shu bilan imzolangan yangilanishni agent qabul qiladi | Faqat build kompyuterida. Shifrlangan zaxira nusxasini alohida saqlang. **Serverga qo'ymang** |

> `release.key` yo'qolsa, o'rnatilgan agentlarni avtomatik yangilab bo'lmaydi: har kompyuterga
> qayta o'rnatishga to'g'ri keladi. Kalit o'g'irlansa, buzg'unchi barcha kompyuterlarga o'z dasturini
> "yangilanish" qilib tarqata oladi.

Ikkala fayl ham `.gitignore`da, git'ga tushmaydi.

## 2. Serverdan olinadigan ikki qiymat

* **Server manzili:** `https://monitoring.example.uz`. Bu tizimning yagona domeni (`/api` qo'shilmaydi).
  Agent shu manzildan enroll qiladi va `wss://monitoring.example.uz/ws/agent` ga ulanadi.
* **Enrollment token:** server sozlamalaridagi `enroll_token`:

  ```bash
  sudo grep enroll_token /etc/school-server/config.yaml
  ```

Ikkalasi to'g'ri ekanini o'z kompyuteringizdan tekshiring. Javobda viloyatlar ro'yxati chiqishi kerak:

```powershell
curl.exe -s https://monitoring.example.uz/api/agent/regions -H "X-Enroll-Token: TOKEN"
```

## 3. Build va installer

```powershell
cd C:\Projects\agent-school-pc
.\build.ps1 -Version 1.0.0 -Installer -ApiUrl https://monitoring.example.uz -EnrollToken TOKEN
```

Natija:

```
dist\windows-amd64\agent.exe, guardian.exe
dist\installer\SchoolAgentSetup-1.0.0.exe     <- maktablarga shu fayl tarqatiladi
```

Kod imzolash sertifikati (`.pfx`) bo'lsa, oxiriga `-CertPfx C:\certs\code.pfx -CertPassword 'PAROL'` qo'shing.
Shunda `agent.exe`, `guardian.exe` va installerning o'zi ham imzolanadi.

`-ApiUrl` va `-EnrollToken` ikkalasi ham majburiy: installer ularni oynada so'ramaydi va ko'rsatmaydi.

Installer belgisi (maktab kompyuteri va nazorat qalqoni) `installer/windows/assets/` da: `setup.ico` faylning
o'ziga, `wizard-small.png` va `wizard-side.png` o'rnatish oynasiga qo'yiladi. Chizma manbasi `icon.svg`
(16–40 px uchun soddaroq `icon-small.svg`). Belgini almashtirsangiz, shu fayllarni yangilab installerni qayta yig'ing.

> **Token xavfsizligi.** Token installer ichiga yoziladi (oynada ko'rinmaydi, lekin faylning ichida bor).
> Installer kimning qo'liga tushsa, u
> kompyuterni tizimga ulay oladi. Faylni faqat texnik xodimlarga bering. Token sizib chiqsa, uni
> `/etc/school-server/config.yaml` da almashtiring (`sudo systemctl restart school-server`) va installerni
> qayta yasang. Allaqachon o'rnatilgan agentlarga bu ta'sir qilmaydi: ular enrollment token emas, har
> kompyuterga alohida berilgan `device_token` bilan ulanadi.

## 4. Pilot kompyuterga o'rnatish

1. `SchoolAgentSetup-1.0.0.exe` ustida o'ng tugmani bosing → **Run as administrator**.
2. Imzosiz installerda Windows SmartScreen "Windows protected your PC" deb ogohlantiradi. **More info → Run anyway**
   ni bosing. Sertifikat bilan imzolangan bo'lsa, bu oyna chiqmaydi.
3. "Maktabni tanlang" oynasida ro'yxatlardan **Viloyat → Tuman → Maktab** ni tanlang → **Keyingi**. Tumanlar
   tanlangan viloyatga, maktablar tanlangan tumanga qarab serverdan yuklanadi. Internet bo'lmasa sababi
   shu oynada yoziladi va **Qayta urinish** tugmasi chiqadi.
4. "O'rnatishga tayyor" oynasida tanlovni tekshirib, **O'rnatish** ni bosing. Kompyuter shu paytda ro'yxatga
   olinadi. Xato bo'lsa installer yopilmaydi: qayta bosish yoki **Orqaga** qaytish mumkin.
5. O'rnatish tugagach, administrator PowerShell'da tekshiring:

   ```powershell
   sc.exe query SchoolGuardian      # STATE: RUNNING
   sc.exe query SchoolAgent         # STATE: RUNNING
   Get-ChildItem C:\ProgramData\SchoolAgent\logs
   ```

6. Admin panelda kompyuter bir necha soniyada "online" bo'lib ko'rinadi.
7. Kompyuterni **o'chirib-yoqing** va panelda `shutdown` → `boot` yozilganini ko'ring.

Pilotda maktablardagi antivirus bilan ham sinang. Antivirus agentni bloklasa, `C:\Program Files\SchoolAgent\`
papkasini antivirusning markaziy konsolida istisnoga qo'shing.

### Ommaviy (jim) o'rnatish

Bu rejimda oyna ochilmaydi, shuning uchun maktab ID'si majburiy:

```powershell
SchoolAgentSetup-1.0.0.exe /VERYSILENT /SUPPRESSMSGBOXES /SCHOOLID=1205
```

> `/SUPPRESSMSGBOXES` ni tashlab ketmang. Usiz xato bo'lganda installer xabar oynasini ochib, "OK" bosilishini
> kutadi. GPO/SCCM sessiyasida bu oynani hech kim ko'rmaydi va o'rnatish osilib qoladi.

| Chiqish kodi | Ma'nosi |
|---|---|
| `0` | O'rnatildi, xizmatlar ishlayapti |
| `7` | Ro'yxatdan o'tmadi: maktab ID'si berilmagan yoki noto'g'ri, token noto'g'ri yoki server bilan aloqa yo'q. Kompyuterda hech narsa qolmaydi |
| `20` | Fayllar ko'chirildi, lekin xizmatlar ishga tushmadi. Kompyuterni qayta yoqib, installerni yana ishga tushiring |

Aniq sababi uchun `/LOG=C:\Windows\Temp\school-agent.log` qo'shing.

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
cd C:\Projects\agent-school-pc
.\build.ps1 -Version 1.0.1 -Manifest -DownloadBase https://monitoring.example.uz/downloads/agent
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
curl -sI https://monitoring.example.uz/downloads/agent/$V/windows-amd64/agent.exe | head -1    # HTTP/1.1 200 OK
```

**3) Relizni serverda ro'yxatga olish.** Login qilib token olinadi. Parol ekranda ko'rinmaydi va
tarixga yozilmaydi:

```bash
read -rsp "admin paroli: " PASS; echo
TOKEN=$(curl -s -X POST https://monitoring.example.uz/api/auth/login -H 'Content-Type: application/json' \
  -d "{\"username\":\"admin\",\"password\":\"$PASS\"}" \
  | jq -r .access_token)                       # jq yo'q bo'lsa: sudo apt install -y jq
curl -fsS -X POST https://monitoring.example.uz/api/updates/releases \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  --data-binary @/tmp/manifest-windows-amd64.json
unset PASS TOKEN
```

**4) Asta-sekin tarqatish.** Admin panel → **Yangilanishlar** bo'limida yangi reliz 0% bilan turadi.
Foizni bosqichma-bosqich oshiring: avval 1%, keyin 10%, oxirida 100%.

Har bosqichdan keyin shu sahifadagi **"Rollback'lar"** jadvalini kuzating. Yangi versiya 10 daqiqa
ichida sog'lom ishlamasa yoki 3 marta qulasa, Guardian uni avtomatik ravishda eski versiyaga qaytaradi
va kompyuter shu jadvalda paydo bo'ladi. Rollback'lar ko'paysa, relizni **pauza** qiling.

### Guardian'ni yangilash (installer ustidan o'rnatiladi)

Avtomatik yangilanish faqat `agent.exe` ni almashtiradi. `guardian.exe` o'zgargan bo'lsa, yangi
installer allaqachon o'rnatilgan kompyuterlarda **ustidan** ishga tushiriladi (GPO/SCCM orqali jim):

```powershell
SchoolAgentSetup-1.2.4.exe /VERYSILENT /SUPPRESSMSGBOXES
```

Installer agent o'rnatilganini o'zi aniqlaydi (`C:\ProgramData\SchoolAgent\config.yaml` bor):

* kompyuter qayta ro'yxatdan o'tkazilmaydi: device ID, maktab va tarix saqlanadi;
  server manzili va token so'ralmaydi;
* `agent prepare-upgrade` xizmatlarni va foydalanuvchi sessiyalaridagi Helper'larni to'xtatadi,
  so'ng fayllar almashtiriladi va xizmatlar qayta ishga tushadi;
* agent avtomatik ravishda installerdagidan yangiroq versiyaga o'tgan bo'lsa, o'sha versiya qoladi
  (installer agentni eski versiyaga qaytarmaydi).

## 6. Linux va macOS

* **Linux (`.deb` / `.rpm`).** Paket Linux mashinada yig'iladi (masalan serverning o'zida yoki WSL'da).
  Go, `make` va [nfpm](https://nfpm.goreleaser.com) kerak:

  ```bash
  go install github.com/goreleaser/nfpm/v2/cmd/nfpm@latest
  make packages-linux VERSION=1.0.0 RELEASE_PUBKEY=$(cat release.pub)     # dist/*.deb, dist/*.rpm
  ```

  O'rnatish: `sudo SCHOOL_AGENT_SERVER=https://monitoring.example.uz SCHOOL_AGENT_ENROLL_TOKEN=TOKEN apt install ./school-agent_1.0.0_amd64.deb`
* **macOS (`.pkg`).** Faqat Mac kompyuterda yig'iladi: `installer/macos/build-pkg.sh`. Notarizatsiya uchun
  Apple Developer akkaunti kerak.

## 7. Avtomatik variant: GitHub Actions

Kod GitHub'da tursa, `.github/workflows/agent-release.yml` yuqoridagi hamma ishni bajaradi: build, imzo,
Windows/Linux/macOS paketlari va relizni ro'yxatga olish. Buning uchun bitta tag qo'yish kifoya:
`git tag agent-v1.0.1 && git push origin agent-v1.0.1`. Kerakli secret'lar ro'yxati workflow faylining
boshida yozilgan.

Manifestlardagi fayl manzili `API_URL` secret'idan olinadi: `<API_URL>/downloads/agent/<versiya>/<platforma>/agent`.
Binary'larni serverning `/var/www/school-downloads/agent/...` papkasiga yuklash qadami infratuzilmaga
bog'liq (rsync/scp), u workflow'da yo'q: relizni foizini oshirishdan oldin fayl joyida ekanini tekshiring.

## 8. Windows 7 bo'yicha cheklov

Agent Go'da yozilgan. Go 1.21 dan boshlab Windows 7 / 8 / 8.1 va Windows Server 2008 R2 / 2012
**qo'llab-quvvatlanmaydi**: bunday kompyuterda binary umuman ishga tushmaydi. Loyiha esa
`go.mod` dagi yangi Go versiyasini talab qiladi.

Amalda bu shuni anglatadi:

* agent Windows 10 / 11 (64-bit), zamonaviy Linux va macOS'da ishlaydi;
* Windows 7 kompyuterlar tizimda ko'rinmaydi. Ularni alohida ro'yxatga olib, OS'ni yangilash rejasiga
  kiriting;
* Windows 7 uchun alohida, eski Go (1.20) bilan yig'iladigan agent varianti bu loyihada **yo'q**. Bunday
  variant eski Go'ning xavfsizlik tuzatishlarisiz qoladi va kodni ikki xil Go versiyasiga moslab yuritishni
  talab qiladi.
