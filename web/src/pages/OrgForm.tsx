import { lazy, Suspense, useEffect, useMemo, useRef, useState, type FormEvent } from "react";
import { type GeoBoundaries, loadBoundaries, saveSchoolLocation } from "../api/geo";
import { ORG_TEXT, createOrg, orgChildrenPath, updateOrg, type OrgChildren, type OrgInput, type OrgItem, type OrgKind } from "../api/org";
import type { PathItem, User } from "../api/types";
import { useCan } from "../auth/AuthContext";
import { SelectField, SuggestField, TextField, type Option } from "../components/fields";
import { Ic, type IconName } from "../components/Icon";
import { Segmented, Sheet } from "../components/ui";
import { useApi } from "../hooks/useApi";
import { fmtNumber } from "../lib/format";
import {
  catalogDistrict,
  catalogRegion,
  formatCoords,
  type LatLon,
  missingDistricts,
  missingRegions,
  nextSchoolNames,
  parseCoords,
  regionDistricts,
  roundPoint,
  schoolNameOptions,
  suggestCode,
} from "../lib/orgSuggest";
import { byName, foldName } from "../lib/text";

// MapLibre katta — faqat xarita ochilganda yuklanadi
const LocationPicker = lazy(() => import("../components/map/LocationPicker"));

/*
 * Viloyat, tuman yoki maktab qo'shish va tahrirlash.
 *
 *   1. Nima qo'shiladi — viloyat / tuman / maktab (foydalanuvchi darajasi ruxsat berganlari).
 *   2. Qayerga — viloyat → tuman. Ro'yxatlar bir-biriga bog'liq; o'z doirasidan tashqarisi qulflangan.
 *   3. Nomi — rasmiy ro'yxatdan taklif bilan; kodi nomga qarab o'zi to'ladi (qo'lda o'zgartirsa ham bo'ladi).
 *   4. Maktab uchun — xaritadagi o'rni (ixtiyoriy).
 *
 * Ruxsat va takrorlanishni server ham tekshiradi; bu yerdagi tekshiruvlar — xatoni oldinroq ko'rsatish uchun.
 */

const KIND_ICON: Record<OrgKind, IconName> = { region: "map", district: "pin", school: "school" };
const capital = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

/** Foydalanuvchi qo'sha oladigan turlar (server qoidasi: internal/server/api/org.go) */
function kindsFor(user: User): OrgKind[] {
  if (user.level === "republic") return ["region", "district", "school"];
  return user.level === "region" ? ["district", "school"] : ["school"];
}

export interface OrgSaved {
  kind: OrgKind;
  id: number;
  name: string;
  /** Qaysi viloyat yoki tuman ichida (viloyat uchun — null) */
  parentId: number | null;
  parentName: string | null;
  message: string;
  /** false — oyna ochiq qoldi, foydalanuvchi keyingisini kiritadi */
  close: boolean;
}

interface Props {
  kind: OrgKind;
  item: OrgItem | null;
  user: User;
  /** Sahifada ochilgan tugun yo'li: viloyat va tuman shundan oldindan to'ldiriladi */
  path: PathItem[];
  onClose: () => void;
  onSaved: (r: OrgSaved) => void;
}

export function OrgForm({ kind: startKind, item, user, path, onClose, onSaved }: Props) {
  const allowed = useCan();
  const at = (l: PathItem["level"]) => path.find((p) => p.level === l);
  const [kind, setKind] = useState(startKind);
  const text = ORG_TEXT[kind];
  const kinds = kindsFor(user);

  const startRegion = item?.region_id ?? at("region")?.id ?? user.region_id;
  const startDistrict = item?.district_id ?? at("district")?.id ?? user.district_id;
  const [regionId, setRegionId] = useState<number | null>(startRegion);
  const [districtId, setDistrictId] = useState<number | null>(startDistrict);
  const [name, setName] = useState(item?.name ?? "");
  const [ownCode, setOwnCode] = useState<string | null>(item?.code ?? null); // null — kod nomga qarab avtomatik
  const startLoc = item?.latitude != null && item.longitude != null ? { lat: item.latitude, lon: item.longitude } : null;
  const [loc, setLoc] = useState<LatLon | null>(startLoc);
  const [locText, setLocText] = useState(startLoc ? formatCoords(startLoc) : "");
  const [mapOpen, setMapOpen] = useState(!!startLoc);

  const [tried, setTried] = useState(false); // birinchi urinishgacha bo'sh maydonlar qizarmaydi
  const [codeLeft, setCodeLeft] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [added, setAdded] = useState<{ name: string; count: number } | null>(null);
  const [leaving, setLeaving] = useState(false);
  const nameRef = useRef<HTMLInputElement>(null);
  const districtRef = useRef<HTMLInputElement>(null);
  const errorRef = useRef<HTMLParagraphElement>(null);
  // Xarita ochiq bo'lsa xabar pastda qoladi — ko'rinadigan joyga olib kelamiz.
  // Qavslar shart: yangi brauzerlarda scrollIntoView Promise qaytaradi, effekt esa uni qaytarmasligi kerak
  useEffect(() => {
    errorRef.current?.scrollIntoView({ block: "nearest" });
  }, [error]);

  // ---- ro'yxatlar. Yangi so'rov tugaguncha eski javob turadi — shuning uchun ota tuguni bo'yicha saralanadi
  const regions = useApi<OrgChildren>(user.level === "republic" ? orgChildrenPath("republic") : null);
  const districts = useApi<OrgChildren>(kind !== "region" && regionId && user.level !== "district" ? orgChildrenPath("region", regionId) : null);
  const schools = useApi<OrgChildren>(kind === "school" && districtId ? orgChildrenPath("district", districtId) : null);
  const regionItems = useMemo(() => [...(regions.data?.items ?? [])].sort(byName), [regions.data]);
  const districtItems = useMemo(() => (districts.data?.items ?? []).filter((d) => d.region_id === regionId).sort(byName), [districts.data, regionId]);
  const schoolItems = useMemo(() => (schools.data?.items ?? []).filter((s) => s.district_id === districtId), [schools.data, districtId]);
  const lists = kind === "region" ? regions : kind === "district" ? districts : schools;
  const siblings = useMemo(
    () => (kind === "region" ? regionItems : kind === "district" ? districtItems : schoolItems).filter((x) => x.id !== item?.id),
    [kind, regionItems, districtItems, schoolItems, item],
  );

  // ---- rasmiy ro'yxat (xarita chegaralari bilan birga keladi). Yuklanmasa — takliflarsiz ishlayveradi
  const [geo, setGeo] = useState<GeoBoundaries | null>(null);
  useEffect(() => {
    let alive = true;
    loadBoundaries().then(
      (g) => alive && setGeo(g),
      () => {},
    );
    return () => {
      alive = false;
    };
  }, []);

  const region = regionItems.find((r) => r.id === regionId);
  const regionName = region?.name ?? path.find((p) => p.level === "region" && p.id === regionId)?.name ?? "";
  const district = districtItems.find((d) => d.id === districtId);
  const districtName = district?.name ?? path.find((p) => p.level === "district" && p.id === districtId)?.name ?? "";
  const officialDistricts = useMemo(() => regionDistricts(geo, catalogRegion(geo, region?.code, regionName)), [geo, region, regionName]);
  const officialDistrict = catalogDistrict(officialDistricts, district?.code, districtName);
  const area = useMemo(() => geo?.districts.features.find((f) => f.properties.id === officialDistrict?.id), [geo, officialDistrict]);

  // ---- takliflar
  const options = useMemo<Option[]>(() => {
    if (kind === "school") return schoolNameOptions(name).map((n) => ({ id: n, label: n }));
    if (item) return []; // tahrirlashda boshqa viloyat/tuman nomini taklif qilish chalg'itadi
    if (kind === "region") return regions.data ? missingRegions(geo, siblings).map((r) => ({ id: r.id, label: r.name, sub: r.code })) : [];
    return districtItems.length || districts.data ? missingDistricts(officialDistricts, siblings).map((d) => ({ id: d.id, label: d.name, sub: d.soato ?? "" })) : [];
  }, [kind, item, name, geo, siblings, officialDistricts, regions.data, districts.data, districtItems]);
  const chips = kind === "school" && !item && name === "" && districtId && schools.data && !schools.loading ? nextSchoolNames(schoolItems) : [];

  const autoCode = useMemo(
    () => suggestCode(kind, name, { geo, districts: officialDistricts, districtCode: district?.code ?? officialDistrict?.soato ?? undefined, siblings }),
    [kind, name, geo, officialDistricts, district, officialDistrict, siblings],
  );
  const code = ownCode ?? autoCode;

  // ---- tekshiruvlar
  const cleanName = name.trim().replace(/\s+/g, " ");
  const nameError = cleanName.length >= 2 ? null : cleanName ? "Kamida 2 ta belgi yozing" : tried ? `${capital(text.one)} nomini kiriting` : null;
  const sameName = siblings.find((x) => foldName(x.name) === foldName(cleanName));
  const sameCode = siblings.find((x) => x.code === code.trim());
  const codeOk = new RegExp(`^(?:${text.codePattern})$`).test(code.trim());
  const codeError = !code.trim()
    ? tried
      ? "Kodni kiriting"
      : null
    : sameCode
      ? `Bu kod band: «${sameCode.name}»`
      : !codeOk && (codeLeft || tried)
        ? kind === "region"
          ? "Faqat kichik lotin harflari, raqam, _ va - (16 belgigacha)"
          : `Faqat lotin harflari, raqam, _ . va - (${kind === "district" ? 16 : 32} belgigacha)`
        : null;
  const locError = locText.trim() && !loc ? "Koordinata tushunarsiz yoki O'zbekistondan tashqarida. Masalan: 41.3111, 69.2797" : null;
  const regionError = tried && kind !== "region" && !regionId ? "Viloyatni tanlang" : null;
  const districtError = tried && kind === "school" && !districtId ? "Tumanni tanlang" : null;
  const valid = cleanName.length >= 2 && codeOk && !sameCode && !locError && (kind === "region" || regionId) && (kind !== "school" || districtId);

  const parentId = kind === "region" ? null : kind === "district" ? regionId : districtId;
  const moving = !!item && kind !== "region" && parentId !== null && parentId !== (kind === "district" ? startRegion : startDistrict);
  const canLocate = kind === "school" && (!item || allowed("schools.location"));
  const locChanged = (loc && formatCoords(loc)) !== (startLoc && formatCoords(startLoc));
  const dirty = item ? cleanName !== item.name || code !== item.code || moving || locChanged || !!locError : !!cleanName || !!ownCode || !!locText;

  const others = useMemo(
    () => schoolItems.filter((s) => s.id !== item?.id && s.latitude != null && s.longitude != null).map((s) => ({ name: s.name, lat: s.latitude!, lon: s.longitude! })),
    [schoolItems, item],
  );

  // ---- harakatlar
  const clearFields = () => {
    setName("");
    setOwnCode(null);
    setLoc(null);
    setLocText("");
    setTried(false);
    setCodeLeft(false);
    setError(null);
    setLeaving(false);
  };
  const setPoint = (p: LatLon | null) => {
    setLoc(p && roundPoint(p));
    setLocText(p ? formatCoords(p) : "");
  };
  const requestClose = () => (dirty && !leaving ? setLeaving(true) : onClose());

  // Viloyat tanlangach — tuman maydoniga o'tamiz (ro'yxat kelgach yozib qidirish mumkin)
  const pickRegion = (id: string) => {
    if (Number(id) === regionId) return;
    setRegionId(Number(id));
    setDistrictId(null);
    window.setTimeout(() => (kind === "school" ? districtRef : nameRef).current?.focus(), 0);
  };

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const more = ((e.nativeEvent as SubmitEvent).submitter as HTMLButtonElement | null)?.value === "more";
    setTried(true);
    setLeaving(false);
    setError(null);
    if (saving) return;
    if (!valid) {
      // Birinchi xato maydonga o'tamiz (u ekrandan tashqarida bo'lishi mumkin)
      const f = e.currentTarget as HTMLFormElement;
      window.setTimeout(() => f.querySelector<HTMLInputElement>(".tf--error input")?.focus(), 0);
      return;
    }
    const body: OrgInput = { code: code.trim(), name: cleanName };
    if (kind === "district") body.region_id = regionId!;
    if (kind === "school") body.district_id = districtId!;
    if (kind === "school" && !item && loc) {
      body.latitude = loc.lat;
      body.longitude = loc.lon;
    }
    const base = { kind, name: cleanName, parentId, parentName: kind === "region" ? null : kind === "district" ? regionName : districtName };
    setSaving(true);
    try {
      if (item) {
        const r = await updateOrg(kind, item.id, body);
        if (canLocate && locChanged) {
          await saveSchoolLocation(item.id, loc?.lat ?? null, loc?.lon ?? null).catch((err: Error) => {
            throw new Error(`Nomi va kodi saqlandi, lekin joylashuv saqlanmadi: ${err.message}`);
          });
        }
        onSaved({ ...base, id: item.id, close: true, message: r.moved_devices ? `Saqlandi. ${fmtNumber(r.moved_devices)} ta kompyuter ham ko'chirildi` : "Saqlandi" });
        return;
      }
      const { id } = await createOrg(kind, body);
      onSaved({ ...base, id, close: !more, message: `«${cleanName}» qo'shildi` });
      if (more) {
        setAdded((a) => ({ name: cleanName, count: (a?.count ?? 0) + 1 }));
        clearFields();
        lists.reload(); // keyingi raqam va kod yangi yozuvni ham hisobga olsin
        nameRef.current?.focus();
      }
    } catch (err) {
      setError((err as Error).message);
      lists.reload(); // kodni shu orada boshqa odam band qilgan bo'lsa — bo'sh kod taklif qilinsin
    } finally {
      setSaving(false);
    }
  };

  const placeholder = kind === "region" ? "Andijon viloyati" : kind === "district" ? "Asaka tumani" : "12-son maktab";
  const nameHint = sameName ? (
    <span className="of-dup">
      <Ic name="alert" size="xs" /> Bunday nom ro'yxatda bor (kodi {sameName.code})
    </span>
  ) : item ? undefined : kind === "school" ? (
    "Raqamini yozsangiz, to'liq nomi taklif qilinadi"
  ) : options.length ? (
    `Rasmiy ro'yxatdan tanlang — kodi o'zi to'ladi. Yana ${options.length} ta qo'shilmagan`
  ) : kind === "region" && geo && regions.data ? (
    "Barcha 14 hudud allaqachon qo'shilgan"
  ) : kind === "district" && officialDistricts.length > 0 && districts.data ? (
    "Bu viloyatning barcha rasmiy tumanlari qo'shilgan"
  ) : undefined;

  return (
    <Sheet
      title={item ? `${capital(text.one)}ni tahrirlash` : "Yangi qo'shish"}
      onClose={requestClose}
      footer={
        leaving ? (
          <div className="of-leave" role="alert">
            <span>Kiritilgan ma'lumot saqlanmagan. Yopilsinmi?</span>
            <button type="button" className="text-btn" onClick={() => setLeaving(false)}>
              Davom etish
            </button>
            <button type="button" className="btn btn-danger-fill" onClick={onClose}>
              Yopish
            </button>
          </div>
        ) : (
          <>
            <button type="submit" form="org-form" value="one" className="btn" disabled={saving}>
              {saving ? "Saqlanmoqda…" : "Saqlash"}
            </button>
            {!item && (
              <button type="submit" form="org-form" value="more" className="btn-tonal" disabled={saving} title="Oyna ochiq qoladi — shu joyga keyingisini kiritasiz">
                Saqlab, yana qo'shish
              </button>
            )}
            <button type="button" className="text-btn of-cancel" onClick={requestClose}>
              Bekor qilish
            </button>
          </>
        )
      }
    >
      <form id="org-form" className="of" onSubmit={submit} noValidate>
        {!item && kinds.length > 1 && (
          <Segmented
            label="Nima qo'shiladi"
            value={kind}
            onChange={(k) => {
              setKind(k);
              clearFields();
              setAdded(null);
            }}
            options={kinds.map((k) => ({
              key: k,
              label: (
                <>
                  <Ic name={k === kind ? "check" : KIND_ICON[k]} size="s" /> {capital(ORG_TEXT[k].one)}
                </>
              ),
            }))}
          />
        )}

        {kind !== "region" && (
          <section className="of-group">
            <h3>Qayerga tegishli</h3>
            {user.level === "republic" ? (
              <SelectField
                label="Viloyat"
                icon="map"
                required
                value={regionId === null ? null : String(regionId)}
                options={regionItems.map((r) => ({ id: String(r.id), label: r.name }))}
                loading={regions.loading}
                error={regionError ?? regions.error}
                onChange={pickRegion}
                autoFocus={!item && !regionId}
              />
            ) : (
              <TextField label="Viloyat" icon="map" locked value={regionName} onChange={() => {}} />
            )}
            {kind === "school" &&
              (user.level === "district" ? (
                <TextField label="Tuman" icon="pin" locked value={districtName} onChange={() => {}} />
              ) : (
                <SelectField
                  label="Tuman yoki shahar"
                  icon="pin"
                  required
                  inputRef={districtRef}
                  value={districtId === null ? null : String(districtId)}
                  options={districtItems.map((d) => ({ id: String(d.id), label: d.name, sub: `${fmtNumber(d.schools)} ta maktab` }))}
                  loading={districts.loading}
                  hint={!regionId ? "Avval viloyatni tanlang" : !districts.loading && districts.data && !districtItems.length ? "Bu viloyatda hali tuman yo'q" : undefined}
                  error={districtError ?? districts.error}
                  onChange={(id) => {
                    setDistrictId(Number(id));
                    window.setTimeout(() => nameRef.current?.focus(), 0);
                  }}
                  autoFocus={!item && !!regionId && !districtId}
                />
              ))}
            {moving && (
              <small className="org-warn">
                <Ic name="alert" size="xs" /> {capital(text.one)} boshqa joyga ko'chiriladi
                {item.devices ? ` — ${fmtNumber(item.devices)} ta kompyuter ham birga o'tadi` : ""}.
              </small>
            )}
          </section>
        )}

        <section className="of-group">
          {added && (
            <p className="of-added" role="status">
              <Ic name="check" size="s" />
              <span>
                «{added.name}» qo'shildi{added.count > 1 ? ` — jami ${added.count} ta` : ""}. Keyingisini kiriting.
              </span>
            </p>
          )}
          <h3>Nomi va kodi</h3>
          <SuggestField
            key={kind}
            label={`${capital(text.one)} nomi`}
            icon={KIND_ICON[kind]}
            required
            max={200}
            inputRef={nameRef}
            value={name}
            raw={kind === "school"}
            options={options}
            onChange={setName}
            onPick={(o) => setName(o.label)}
            placeholder={placeholder}
            hint={nameHint}
            error={nameError}
            autoFocus={!!item || kind === "region" || (kind === "district" ? !!regionId : !!districtId)}
          />
          {chips.length > 0 && (
            <div className="of-chips" aria-label="Keyingi raqamlar">
              {chips.map((c) => (
                <button
                  key={c}
                  type="button"
                  className="filter-chip"
                  onClick={() => {
                    setName(c);
                    nameRef.current?.focus();
                  }}
                >
                  <Ic name="plus" size="xs" /> {c}
                </button>
              ))}
            </div>
          )}
          <TextField
            label="Kod"
            icon="hash"
            required
            mono
            max={kind === "school" ? 32 : 16}
            value={code}
            onChange={setOwnCode}
            onBlur={() => setCodeLeft(true)}
            hint={ownCode === null && code ? "Avtomatik to'ldirildi — kerak bo'lsa o'zgartiring" : text.codeHint}
            error={codeError}
            trailing={
              !item && ownCode !== null && autoCode && autoCode !== ownCode ? (
                <button type="button" className="tf__btn" title={`Avtomatik kodga qaytarish: ${autoCode}`} aria-label="Avtomatik kodga qaytarish" onClick={() => setOwnCode(null)}>
                  <Ic name="sparkles" size="s" />
                </button>
              ) : undefined
            }
          />
        </section>

        {canLocate && (
          <section className="of-group">
            <h3>
              Xaritadagi o'rni <small>ixtiyoriy</small>
            </h3>
            {mapOpen ? (
              <>
                <TextField
                  label="Koordinata"
                  icon="pin"
                  value={locText}
                  onChange={(v) => {
                    setLocText(v);
                    setLoc(parseCoords(v));
                  }}
                  onBlur={() => loc && setLocText(formatCoords(loc))}
                  placeholder="41.3111, 69.2797"
                  hint="Xaritada bosing yoki Google Maps, Yandex xaritadan nusxalab qo'ying"
                  error={locError}
                  trailing={
                    locText ? (
                      <button type="button" className="tf__btn" title="Tozalash" aria-label="Koordinatani tozalash" onClick={() => setPoint(null)}>
                        <Ic name="close" size="s" />
                      </button>
                    ) : undefined
                  }
                />
                <Suspense fallback={<div className="locpick locpick--loading">Xarita yuklanmoqda…</div>}>
                  <LocationPicker value={loc} onChange={setPoint} area={area} others={others} />
                </Suspense>
              </>
            ) : (
              <button type="button" className="of-map-open" onClick={() => setMapOpen(true)}>
                <Ic name="map" />
                <span>
                  <b>Xaritada belgilash</b>
                  <small>Maktab xaritada aniq nuqtada ko'rinadi. Keyin ham qo'shish mumkin.</small>
                </span>
                <Ic name="chevron" size="s" />
              </button>
            )}
          </section>
        )}

        {error && (
          <p className="of-error" role="alert" ref={errorRef}>
            <Ic name="alert" size="s" /> {error}
          </p>
        )}
      </form>
    </Sheet>
  );
}
