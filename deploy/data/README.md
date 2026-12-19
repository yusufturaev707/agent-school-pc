# uz-schools.csv — O'zbekiston tumanlari va maktablari

Tuzilma uchun boshlang'ich ma'lumot: 14 ta hudud → 199 ta tuman → ~5500 umumta'lim maktabi (koordinatasi bilan).

```bash
school-server import-schools -config /etc/school-server/config.yaml -csv deploy/data/uz-schools.csv
```

## Manba va litsenziya

* **Maktablar:** [OpenStreetMap](https://www.openstreetmap.org) — HOT eksporti
  ["Uzbekistan Education Facilities (OpenStreetMap Export)"](https://data.humdata.org/dataset/hotosm_uzb_education_facilities), HDX.
  © OpenStreetMap hissachilari, [ODbL 1.0](https://opendatacommons.org/licenses/odbl/1-0/).
  Bu CSV — OSM'dan olingan ma'lumotlar bazasi, shuning uchun u ham **ODbL** ostida: tarqatganda
  "© OpenStreetMap hissachilari" deb ko'rsating, o'zgartirilgan nusxasi ham ODbL bo'lishi kerak.
* **Tumanlar:** admin panel xaritasidagi chegaralar (`web/public/geo/uz-districts.json`, OCHA / HDX COD-AB),
  tuman kodi — SOATO.

## Qanday tuzilgan (`go run ./tools/osmschools`)

1. `amenity=school` obyektlari olinadi (eksportda ~7800 ta).
2. Nomi tozalanadi: raqamli maktablar bir xil ko'rinishga keltiriladi — "Uychi tumani 1-maktab", "Shkola No. 1",
   "School #1", "1-mektep" → **"1-son maktab"**; IDUM, DIUM, ixtisoslashtirilgan maktab, maktab-internat va
   filiallar ("13-son maktab (Tam-Tum filiali)") alohida ko'rsatiladi; Prezident, ijod maktablari nomi o'zgarmaydi.
3. Tashlab yuboriladi: nomsiz va faqat "Maktab" deb yozilgan binolar, musiqa/sport/san'at maktablari,
   o'quv markazlari, xususiy xalqaro maktablar, litsey, kollejlar.
4. Tuman: binoning markazi qaysi tuman chegarasida bo'lsa, o'sha. Nomida tuman yozilgan bo'lsa
   ("Baxmal tumani 31-maktab") va nuqta o'sha tumanga yaqin bo'lsa — nomdagisi (soddalashtirilgan chegara
   yaqinidagi xatolarni tuzatadi).
5. Bir tumanda bir xil nomli takrorlar (bitta maktabning bir necha binosi) birlashtiriladi.
6. Maktab kodi — `osm-w123456` (OSM ID): qayta import qilinganda maktab takrorlanmaydi, nomi yangilanadi;
   admin xaritada qo'lda belgilagan joylashuv **saqlanadi**.

## Cheklovlar — albatta o'qing

* **To'liq emas.** O'zbekistonda 10 mingdan ortiq umumta'lim maktabi bor, OSM'da nomi va raqami bilan
  belgilangani ~5500. Hududlar bo'yicha notekis: Toshkent viloyati, Farg'ona, Andijon, Namangan, Jizzax
  yaxshi; Buxoro, Navoiy, Qashqadaryo, Samarqand, Surxondaryo kam (~75–125 tadan). 17 ta tumanda OSM'da
  bitta ham nomli maktab yo'q — bu tumanlar ro'yxatda bor, maktablari bo'sh.
* Nomlar ko'ngillilar kiritgani — ba'zilari eskirgan yoki noto'g'ri bo'lishi mumkin.
* **Bandixon tumani** (2022-yilda tashkil etilgan) SOATO kodi manbada yo'q — vaqtincha `bandixon-tumani` kodi
  bilan; rasmiy kodini admin paneldan o'zgartirish mumkin (xarita nomi bo'yicha ham topadi).

Rasmiy to'liq ro'yxat (Maktabgacha va maktab ta'limi vazirligi) olinganda — shu CSV formatida
(`region_code,district_code,district_name,school_code,school_name,latitude,longitude`) tayyorlab,
`import-schools` bilan qo'shing; tuman kodlari (SOATO) shu fayldagidek bo'lsa, tumanlar takrorlanmaydi.
