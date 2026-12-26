// Panelning hisob-kitob qismi (src/lib) uchun unit testlar: npm test
//
// Alohida test kutubxonasi yo'q: node:test ishga tushiradi, TypeScript'ni Vite o'zi o'giradi.
// Brauzer boshqa mintaqada bo'lsa ham sanalar Toshkent vaqtida chiqishi kerak — ataylab boshqa zona:
process.env.TZ = "America/New_York";

import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { after, describe, test } from "node:test";
import { fileURLToPath } from "node:url";
import { createServer } from "vite";

const root = fileURLToPath(new URL("..", import.meta.url));
const vite = await createServer({
  root, configFile: false, logLevel: "error", appType: "custom", server: { middlewareMode: true, ws: false, watch: null },
  optimizeDeps: { noDiscovery: true },
});
after(() => vite.close());
const load = (name) => vite.ssrLoadModule(`/src/lib/${name}.ts`);
const geoFile = (name) => JSON.parse(readFileSync(new URL(`../public/geo/${name}.json`, import.meta.url), "utf8"));

const [format, range, network, schools, brands, text, suggest] = await Promise.all(
  ["format", "range", "network", "schools", "brands", "text", "orgSuggest"].map(load),
);
/** Turli brauzer va Node versiyalarida bo'shliq belgisi har xil (NBSP, tor bo'shliq) */
const plain = (s) => s.replace(/\s/g, " ");

describe("format", () => {
  test("davomiylik: daqiqa 60 ga yetmaydi", () => {
    for (const [sec, want] of [
      [0, "0 son"], [45, "45 son"], [59.7, "1 daq"], [60, "1 daq"], [3540, "59 daq"], [3599, "1 soat"], [3600, "1 soat"],
      [7199, "2 soat"], [9000, "2 soat 30 daq"], [359_999, "100 soat"], [360_000, "100 soat"], [4_500_000, "1 250 soat"],
    ]) assert.equal(plain(format.fmtDuration(sec)), want, `${sec} soniya`);
  });
  test("sana va vaqt Toshkent bo'yicha", () => {
    // 20:30 UTC — Toshkentda ertasi kun 01:30
    assert.match(plain(format.fmtDate("2026-03-04T20:30:00Z")), /05.*03.*2026/);
    assert.equal(format.fmtTime("2026-03-04T20:30:00Z"), "01:30");
    assert.equal(format.fmtDate(null), "—");
  });
  test("hajm", () => {
    assert.equal(format.fmtBytes(null), "—");
    assert.equal(plain(format.fmtBytes(512)), "512 B");
    assert.equal(plain(format.fmtBytes(8 * 1024 ** 3)), "8 GB");
  });
});

describe("range", () => {
  const iso = (d) => d.toISOString();
  test("kun, oy va yil chegarasi Toshkent yarim tunida", () => {
    const now = new Date("2026-12-31T19:30:00Z"); // Toshkentda 2027-yil 1-yanvar, 00:30
    const at = (key) => range.resolveRange(key, now);
    assert.equal(iso(at("today").from), "2026-12-31T19:00:00.000Z");
    assert.equal(iso(at("today").to), "2027-01-01T19:00:00.000Z");
    assert.equal(iso(at("yesterday").to), iso(at("today").from));
    assert.equal(iso(at("month").from), "2026-12-31T19:00:00.000Z");
    assert.equal(iso(at("year").from), "2026-12-31T19:00:00.000Z");
    for (const [key, days] of [["today", 1], ["7d", 7], ["30d", 30], ["90d", 90]]) {
      assert.equal(range.rangeDays(at(key)), days, key);
      assert.equal(range.eachDay(at(key).from, at(key).to).length, days, key);
    }
  });
  test("manzil satridagi noto'g'ri oraliq qabul qilinmaydi", () => {
    assert.equal(range.isRangeKey("7d"), true);
    for (const bad of [null, "", "8d", "toString"]) assert.equal(range.isRangeKey(bad), false);
  });
});

test("tarmoq qidiruvi: IP boshidan, MAC istalgan yozuvda", () => {
  const d = { local_ip: "192.168.1.25", public_ip: "84.54.70.1", mac: "e8:9c:25:0a:0b:0c" };
  for (const [q, want] of [
    ["192.168", "local_ip"], ["84.54", "public_ip"], ["E8-9C-25", "mac"], ["9c250a", "mac"], ["", null], ["e8", null], ["168.1", null], ["maktab", null],
  ]) assert.equal(network.netMatch(d, q), want, q);
});

test("maktab holati: 80% va 40% chegaralari", () => {
  for (const [online, devices, want] of [[0, 0, "none"], [8, 10, "good"], [79, 100, "warning"], [4, 10, "warning"], [39, 100, "critical"], [0, 5, "critical"]])
    assert.equal(schools.schoolState({ online, devices }), want, `${online}/${devices}`);
});

test("dastur ishlab chiqaruvchisi", () => {
  const vendor = (name) => brands.appVendor(name)?.title ?? null;
  for (const [name, want] of [
    ["chrome.exe", "Google"], ["WINWORD.EXE", "Microsoft"], ["msedge.exe", "Microsoft"], ["explorer.exe", "Microsoft"],
    ["firefox.exe", "Mozilla"], ["pycharm64.exe", "JetBrains"], ["Telegram.exe", "Telegram"], ["AnyDesk.exe", "AnyDesk"], ["buxgalteriya.exe", null],
  ]) assert.equal(vendor(name), want, name);
});

describe("tuzilma: takliflar", () => {
  const geo = { regions: geoFile("uz-regions"), districts: geoFile("uz-districts") };
  const list = (...rows) => rows.map(([name, code], id) => ({ id, name, code }));
  const andijon = suggest.catalogRegion(geo, "andijon");
  const districts = suggest.regionDistricts(geo, andijon);
  const code = (kind, name, siblings = []) => suggest.suggestCode(kind, name, { geo, districts, districtCode: "1703202", siblings });

  test("nom solishtirish va tartib", () => {
    assert.equal(text.foldName("  Farg‘ona   VILOYATI "), text.foldName("Farg'ona viloyati"));
    assert.deepEqual(list(["10-maktab"], ["2-maktab"]).sort(text.byName).map((x) => x.name), ["2-maktab", "10-maktab"]);
  });
  test("qo'shilgan hududlar qayta taklif qilinmaydi", () => {
    assert.equal(suggest.missingRegions(geo, []).length, 14);
    assert.equal(suggest.missingRegions(geo, list(["Andijon viloyati", "andijon"], ["Toshkent shahri", "x1"])).length, 12);
    const left = suggest.missingDistricts(districts, list(["Asaka", "1703224"], ["Andijon tumani", "aaa"])).map((d) => d.name);
    assert.ok(left.length > 5 && !left.includes("Asaka tumani") && !left.includes("Andijon tumani"));
  });
  test("kodlar", () => {
    for (const [kind, name, siblings, want] of [
      ["region", "Farg`ona viloyati", [], "fargona"], ["region", "Toshkent shahri", [], "toshkent"], ["region", "Toshkent viloyati", [], "toshvil"],
      ["district", "Oltinko‘l tumani", [], "1703202"], ["district", "Yo'q joy tumani", [], ""],
      ["school", "12-son maktab", [], "1703202-12"],
      ["school", "12-son maktab", list(["1-son maktab", "AND-001"], ["2-son maktab", "AND-002"]), "AND-012"],
      ["school", "12-son maktab", list(["12-son IDUM", "1703202-12"]), "1703202-12-2"],
    ]) assert.equal(code(kind, name, siblings), want, name);
    assert.ok(code("school", "Juda uzun nomli ixtisoslashtirilgan maktab internati").length <= 32);
  });
  test("keyingi maktab nomlari bo'sh raqamlardan", () => {
    assert.deepEqual(suggest.nextSchoolNames(list(["1-son maktab"], ["2-son maktab"], ["4-son maktab"]), 2), ["3-son maktab", "5-son maktab"]);
  });
  test("koordinata: matn va xarita havolalari", () => {
    const p = { lat: 41.3111, lon: 69.2797 };
    for (const t of ["41.3111, 69.2797", "41,3111 69,2797", "69.2797 41.3111", "https://www.google.com/maps/@41.3111,69.2797,17z", "https://yandex.uz/maps/?ll=69.2797%2C41.3111&z=16"])
      assert.deepEqual(suggest.parseCoords(t), p, t);
    for (const t of ["", "41.3", "51.5074, 0.1278", "abc", "41.3 69.2 12"]) assert.equal(suggest.parseCoords(t), null, t);
  });
});
