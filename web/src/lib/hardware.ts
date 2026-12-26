// Uskuna profili: Kompyuterlar sahifasi filtrlari va jadval ustunlari uchun nomlar va formatlash.
// Qiymatlar serverda hisoblanadi (internal/server/hwprofile) — bu yerda faqat ko'rsatish.

import type { IconName } from "../components/Icon";

/** Filtr bo'limlari (server: analytics.DeviceFacets) — ekrandagi ko'rinishi. */
export interface FacetMeta {
  icon: IconName;
  /** Kompyuterda birinchi ochilganda ochiq turadi */
  open?: boolean;
  /** Qiymatlar ko'p bo'lishi mumkin — qidiruv maydoni */
  search?: boolean;
  /** Dastlab nechta qiymat ko'rinadi ("Yana N ta") */
  limit?: number;
  /** Qiymatlar tartibi: count — ko'pidan ozga (server), label — alifbo, num — kalit soni o'sish tartibida, gen — avlod */
  order?: "count" | "label" | "num" | "gen" | "fixed";
}

export const FACETS: Record<string, FacetMeta> = {
  region: { icon: "map", open: true, order: "label", limit: 14 },
  district: { icon: "layers", search: true, limit: 8 },
  status: { icon: "power", open: true, order: "fixed" },
  condition: { icon: "check", order: "fixed" },
  os_name: { icon: "monitor", limit: 8 },
  cpu_vendor: { icon: "cpu" },
  cpu_gen: { icon: "cpu", open: true, order: "gen", limit: 10 },
  cpu_model: { icon: "cpu", search: true, limit: 8 },
  gpu_model: { icon: "gpu", search: true, limit: 8 },
  gpu_type: { icon: "gpu" },
  ram_size: { icon: "ram", open: true, order: "num", limit: 10 },
  ram_type: { icon: "ram" },
  disk_type: { icon: "disk", open: true },
  disk_size: { icon: "disk", order: "num", limit: 10 },
  camera: { icon: "camera", order: "fixed" },
};

export const FACET_IDS = Object.keys(FACETS);

/** "Noma'lum" kalitlari: bo'sh profil (eski agent yoki hali inventar kelmagan) */
export const UNKNOWN_KEYS = new Set(["Noma'lum", "0", "unknown"]);

export const FIXED_ORDER: Record<string, string[]> = {
  status: ["online", "no_connection", "offline"],
  condition: ["working", "broken"],
  camera: ["yes", "no", "unknown"],
};

export const GPU_TYPE_LABEL: Record<string, string> = { integrated: "Integratsiyalashgan", discrete: "Diskret" };
export const DISK_TYPE_LABEL: Record<string, string> = { NVMe: "NVMe SSD", SSD: "SSD", HDD: "HDD" };

/** 240 → "240 GB", 1000 → "1 TB", 2000 → "2 TB" (ishlab chiqaruvchi o'nlik GB'si) */
export function fmtDiskGb(gb: number | null | undefined): string {
  if (gb == null) return "—";
  if (gb >= 1000) return `${Number((gb / 1000).toFixed(1)).toLocaleString("uz-UZ")} TB`;
  return `${gb} GB`;
}

/**
 * Windows 11 talabiga mos kelmaydigan (eskirgan) protsessor avlodlari — Microsoft ro'yxati bo'yicha:
 * Intel Core 7-avlod va undan eski, Core 2; AMD Ryzen 1000 va Ryzen'dan oldingi (FX, Phenom, A/E-seriya).
 * Pentium/Celeron/Atom va AMD Athlon'ning ba'zi modellari mos keladi — ular hisobga olinmaydi (noaniq).
 * Kalit — server cpu_gen nomi (internal/server/hwprofile).
 */
export function isOutdatedGen(gen: string): boolean {
  const core = /^Intel Core (\d+)-avlod$/.exec(gen);
  if (core) return Number(core[1]) <= 7;
  return gen === "Intel Core 2" || gen === "AMD Ryzen 1000" || /^AMD (FX|Phenom|Sempron|A\/E-seriya)/.test(gen);
}

// ---------------------------------------------------------------- ishlab chiqaruvchi

/**
 * Disk ishlab chiqaruvchisi. Windows WMI va Linux lsblk disk ishlab chiqaruvchisini bermaydi
 * ("(Standard disk drives)" yoki bo'sh) — shuning uchun model nomi/kodidan aniqlanadi:
 * "WDC WD10EZEX-08WN4A0" → Western Digital, "ST1000DM010" → Seagate, "CT500MX500SSD1" → Crucial.
 */
const DISK_VENDORS: [RegExp, string][] = [
  [/samsung|^mz[a-z0-9]{2}|^pm9\d\d|^hd\d{3}[a-z]j/i, "Samsung"],
  [/^wdc|^wd[_ ]?[a-z0-9]|western digital|^wds\d/i, "Western Digital"],
  [/^st\d|seagate|barracuda/i, "Seagate"],
  [/toshiba|^thnsn|^dt01|^mq0|^hdwd/i, "Toshiba"],
  [/kioxia|^kbg|^kxg/i, "Kioxia"],
  [/kingston|^sa400|^sv300|^suv|^skc|^snv|^sedc|^a2000|^nv[12]/i, "Kingston"],
  [/crucial|^ct\d{3,4}(mx|bx|p\d)/i, "Crucial"],
  [/micron|^mtfd/i, "Micron"],
  [/sk ?hynix|^hfs\d|^hfm\d|^bc\d{3}|^pc\d{3}/i, "SK hynix"],
  [/hgst|hitachi|^hts\d|^hds\d|^hua\d/i, "HGST (Hitachi)"],
  [/intel|^ssdsc|^ssdpe/i, "Intel"],
  [/sandisk|^sdssd|^sd[0-9a-z]{2}\d/i, "SanDisk"],
  [/adata|^su\d{3}|^sx\d{4}|^legend/i, "ADATA"],
  [/apacer|^as\d{3}/i, "Apacer"],
  [/netac/i, "Netac"],
  [/silicon power|^spcc/i, "Silicon Power"],
  [/transcend|^ts\d+g/i, "Transcend"],
  [/patriot|^p210|^burst/i, "Patriot"],
  [/goodram|^ssdpr/i, "Goodram"],
  [/lexar/i, "Lexar"],
  [/liteon|lite-on|^cv\d-|^lcs-/i, "Lite-On"],
  [/team|^t253/i, "TeamGroup"],
  [/pny/i, "PNY"],
  [/gigabyte|^gp-g/i, "Gigabyte"],
  [/corsair/i, "Corsair"],
  [/hikvision|^hs-ssd/i, "Hikvision"],
  [/smartbuy/i, "SmartBuy"],
  [/colorful/i, "Colorful"],
  [/maxtor/i, "Maxtor"],
  [/fujitsu|^mhv\d|^mja/i, "Fujitsu"],
  [/vbox|virtualbox/i, "VirtualBox (virtual)"],
  [/vmware/i, "VMware (virtual)"],
  [/qemu/i, "QEMU (virtual)"],
  [/hyper-v|msft virtual/i, "Hyper-V (virtual)"],
];

/** WMI/lsblk "vendor" maydonidagi ma'nosiz qiymatlar */
const VENDOR_NOISE = /^\(?standard|^ata$|^nvme$|^scsi$|^generic|^unknown|^none$|^$/i;

export function diskVendor(model: string, vendor?: string | null): string | null {
  const v = (vendor ?? "").trim();
  if (v && !VENDOR_NOISE.test(v)) return v;
  // Windows model oldiga shina nomini qo'shadi: "NVMe WD_BLACK SN850X", "ATA KINGSTON SA400"
  const m = model.trim().replace(/^(nvme|ata|scsi|sata)\s+/i, "");
  for (const [re, name] of DISK_VENDORS) if (re.test(m)) return name;
  return null;
}

/** "Intel(R) Core(TM) i5-8400 CPU @ 2.80GHz" → "Intel Core i5-8400 CPU @ 2.80GHz" */
export const cleanModel = (s: string) => s.replace(/\((R|TM|tm|r)\)/g, "").replace(/\s{2,}/g, " ").trim();
