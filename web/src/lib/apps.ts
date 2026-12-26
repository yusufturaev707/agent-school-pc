// Dasturlarning belgisi (rangli qisqartma), turi (toifa) va ikonka.
// O'rnatilgan dasturlar ro'yxatidagi nom ("Google Chrome", "Microsoft Office Professional Plus 2016")
// ham, faol oyna jarayoni nomi ("chrome.exe", "WINWORD.EXE", "soffice.bin") ham shu yerda taniladi.
// Logotiplar ishlatilmaydi — faqat qisqartma va dasturga xos rang.

import type { IconName } from "../components/Icon";

export type AppCategory = "office" | "browser" | "edu" | "dev" | "media" | "chat" | "security" | "remote" | "game" | "system" | "util" | "other";

export const CATEGORY_META: Record<AppCategory, { label: string; icon: IconName }> = {
  office: { label: "Ofis", icon: "doc" },
  browser: { label: "Brauzer", icon: "browser" },
  edu: { label: "Ta'lim", icon: "book" },
  dev: { label: "Dasturlash", icon: "code" },
  media: { label: "Multimedia va grafika", icon: "media" },
  chat: { label: "Aloqa", icon: "chat" },
  security: { label: "Xavfsizlik", icon: "shield" },
  remote: { label: "Masofaviy boshqaruv", icon: "remote" },
  game: { label: "O'yin", icon: "game" },
  system: { label: "Tizim va drayverlar", icon: "wrench" },
  util: { label: "Yordamchi dastur", icon: "archive" },
  other: { label: "Boshqa", icon: "apps" },
};

/** Maktab kompyuterida e'tibor talab qiladigan toifalar (o'yin, masofaviy boshqaruv). */
export const WATCH_CATEGORIES = new Set<AppCategory>(["game", "remote"]);

export interface AppMeta {
  /** Belgidagi qisqartma: "W", "Ch", "Py" */
  abbr: string;
  color: string;
  category: AppCategory;
  /** Faol oyna jarayoni nomi o'rniga ko'rsatiladigan odamga tushunarli nom ("chrome.exe" → "Google Chrome") */
  label?: string;
}

// [qidiruv, qisqartma, rang, toifa, chiroyli nom]. Tartib muhim: aniqrog'i oldin
// ("Microsoft Edge WebView2" → tizim, "Microsoft Edge" → brauzer).
type Rule = [RegExp, string, string, AppCategory, string?];

const RULES: Rule[] = [
  // Tizim komponentlari — brauzer/ofis qoidalaridan oldin
  [
    /webview2|visual c\+\+|vc_?redist|\.net (framework|runtime|desktop)|windows sdk|directx|microsoft update health|windows pc health/i,
    "",
    "#5f6b7a",
    "system",
  ],
  [/monitoring agent|school.?agent|uz-agent/i, "A", "#3949ab", "system", "Monitoring agenti"],

  // Ofis
  [/winword|microsoft (office )?word|^word$/i, "W", "#2b579a", "office", "Microsoft Word"],
  [/excel/i, "X", "#217346", "office", "Microsoft Excel"],
  [/powerpnt|powerpoint/i, "P", "#c43e1c", "office", "Microsoft PowerPoint"],
  [/outlook/i, "O", "#0f6cbd", "office", "Microsoft Outlook"],
  [/onenote/i, "N", "#7719aa", "office", "Microsoft OneNote"],
  [/msaccess|microsoft access/i, "A", "#a4373a", "office", "Microsoft Access"],
  [/microsoft (office|365)|office16|office15/i, "O", "#d83b01", "office"],
  [/soffice|libreoffice|swriter/i, "LO", "#18a303", "office", "LibreOffice"],
  [/openoffice/i, "OO", "#0e85cd", "office"],
  [/wps office|wps\.exe|\bwpp\b|\bet\.exe/i, "WPS", "#c8102e", "office", "WPS Office"],
  [/acrobat|acrord|adobe reader|foxit/i, "PDF", "#b30b00", "office"],
  [/notepad\+\+|notepad\+\+\.exe/i, "N++", "#90e59a", "dev", "Notepad++"],
  [/^notepad(\.exe)?$|bloknot/i, "Nt", "#4f6bed", "util", "Bloknot"],

  // Brauzerlar
  [/chrome/i, "Ch", "#1e88e5", "browser", "Google Chrome"],
  [/msedge|microsoft edge/i, "E", "#0c59a4", "browser", "Microsoft Edge"],
  [/firefox/i, "Fx", "#e66000", "browser", "Mozilla Firefox"],
  [/opera/i, "Op", "#ff1b2d", "browser", "Opera"],
  [/yandex/i, "Ya", "#fc3f1d", "browser", "Yandex Browser"],
  [/brave/i, "Br", "#fb542b", "browser", "Brave"],
  [/iexplore|internet explorer/i, "IE", "#1ebbee", "browser", "Internet Explorer"],

  // Ta'lim
  [/scratch/i, "S", "#e89b00", "edu", "Scratch"],
  [/geogebra/i, "GG", "#666699", "edu", "GeoGebra"],
  [/kodu|code\.org|tinkercad|lego|mblock|kturtle|klavaro|typing|stamina|sololearn|duolingo/i, "", "#ef6c00", "edu"],
  [/arduino/i, "Ar", "#00979d", "edu", "Arduino IDE"],

  // Dasturlash
  [/python|\bidle\b/i, "Py", "#3776ab", "dev", "Python"],
  [/visual studio code|^code(\.exe)?$|vscode/i, "VS", "#007acc", "dev", "Visual Studio Code"],
  [/visual studio/i, "VS", "#68217a", "dev"],
  [/pycharm|intellij|jetbrains|webstorm|clion/i, "JB", "#000000", "dev"],
  [/pascal|lazarus|delphi|codeblocks|code::blocks|dev-c\+\+|devcpp/i, "</>", "#4b6cb7", "dev"],
  [/\bgit\b|github desktop/i, "Git", "#f05032", "dev"],
  [/node\.?js/i, "JS", "#5fa04e", "dev", "Node.js"],
  [/java|jre|jdk/i, "J", "#e76f00", "dev"],

  // Aloqa
  [/telegram/i, "Tg", "#229ed9", "chat", "Telegram"],
  [/zoom/i, "Z", "#0b5cff", "chat", "Zoom"],
  [/teams/i, "T", "#5059c9", "chat", "Microsoft Teams"],
  [/skype/i, "S", "#00aff0", "chat", "Skype"],
  [/whatsapp/i, "Wa", "#25d366", "chat", "WhatsApp"],
  [/discord/i, "Dc", "#5865f2", "chat", "Discord"],

  // Masofaviy boshqaruv
  [/anydesk/i, "AD", "#ef443b", "remote", "AnyDesk"],
  [/teamviewer/i, "TV", "#0e8ee9", "remote", "TeamViewer"],
  [/rustdesk|radmin|ammyy|vnc|remote desktop|mstsc|rdp/i, "RD", "#7b1fa2", "remote"],

  // Xavfsizlik
  [/kaspersky/i, "K", "#00a88e", "security", "Kaspersky"],
  [/eset|nod32/i, "ES", "#0096a1", "security", "ESET"],
  [/avast|avg /i, "Av", "#ff7800", "security"],
  [/defender|msmpeng|windows security/i, "D", "#3f4948", "security", "Windows Defender"],
  [/dr\.?web|360 total|avira|bitdefender|malwarebytes|mcafee|norton/i, "AV", "#c62828", "security"],

  // O'yinlar
  [/steam/i, "St", "#1b2838", "game", "Steam"],
  [/steam|epic games|minecraft|roblox|valorant|counter-strike|cs2|dota|gta|fortnite|pubg|battle\.net|origin|ubisoft|riot|game/i, "G", "#1b2838", "game"],

  // Multimedia va grafika
  [/vlc/i, "VLC", "#ff8800", "media", "VLC"],
  [/photoshop/i, "Ps", "#31a8ff", "media", "Adobe Photoshop"],
  [/illustrator/i, "Ai", "#ff9a00", "media", "Adobe Illustrator"],
  [/premiere/i, "Pr", "#9999ff", "media"],
  [/coreldraw|corel/i, "Cd", "#4caf50", "media"],
  [/gimp/i, "G", "#5c5543", "media", "GIMP"],
  [/inkscape/i, "In", "#000000", "media", "Inkscape"],
  [/paint\.net|mspaint|^paint/i, "Pt", "#2d7dd2", "media", "Paint"],
  [/audacity/i, "Au", "#0000cc", "media", "Audacity"],
  [/obs studio|obs64/i, "OBS", "#302e31", "media", "OBS Studio"],
  [/blender/i, "Bl", "#e87d0d", "media", "Blender"],
  [/k-lite|codec|media player|mpc-hc|potplayer|aimp|winamp|spotify|itunes/i, "", "#8e24aa", "media"],

  // Yordamchi dasturlar
  [/7-?zip/i, "7z", "#4a4a4a", "util", "7-Zip"],
  [/winrar|rar\.exe/i, "RAR", "#8b1a8b", "util", "WinRAR"],
  [/explorer\.exe|file explorer/i, "Ex", "#f0b400", "util", "Fayl boshqaruvchisi"],
  [/ccleaner|total commander|everything|snipping|screenshot|lightshot|unlocker|aimp/i, "", "#546e7a", "util"],

  // Drayverlar va tizim
  [/nvidia|geforce/i, "NV", "#76b900", "system"],
  [/\bamd\b|radeon|ryzen/i, "AMD", "#ed1c24", "system"],
  [/intel/i, "In", "#0071c5", "system"],
  [/realtek|driver|drayver|chipset|bluetooth|synaptics|elan|conexant|bonjour/i, "", "#5f6b7a", "system"],
  [/update|updater|runtime|redistributable|sdk|framework|service pack|hotfix|kb\d{6,}/i, "", "#5f6b7a", "system"],
];

const PALETTE = ["#257de0", "#f47230", "#00a88e", "#d28e05", "#e24d8b", "#008a17", "#6a4ce2", "#ec4647", "#00838f", "#5d4037"];

function hashColor(s: string): string {
  let h = 0;
  for (let i = 0; i < s.length; i++) h = (h * 31 + s.charCodeAt(i)) | 0;
  return PALETTE[Math.abs(h) % PALETTE.length];
}

/** "Microsoft Visual Studio" → "MV", "chrome.exe" → "C" */
function initials(name: string): string {
  const clean = name
    .replace(/\.(exe|bin|app)$/i, "")
    .replace(/[^\p{L}\p{N} ]+/gu, " ")
    .trim();
  const words = clean.split(/\s+/).filter((w) => w && !/^\d/.test(w));
  if (!words.length) return "?";
  if (words.length === 1) return words[0].slice(0, 2).replace(/^./, (c) => c.toUpperCase());
  return (words[0][0] + words[1][0]).toUpperCase();
}

const cache = new Map<string, AppMeta>();

/** Dastur nomi (va ishlab chiqaruvchisi) bo'yicha belgi, rang va toifa. */
export function appMeta(name: string, publisher?: string | null): AppMeta {
  const key = `${name}|${publisher ?? ""}`;
  const hit = cache.get(key);
  if (hit) return hit;
  const text = publisher ? `${name} ${publisher}` : name;
  let meta: AppMeta | undefined;
  for (const [re, abbr, color, category, label] of RULES) {
    // Nom bo'yicha avval; ishlab chiqaruvchi faqat nom tanilmasa (masalan "NVIDIA Corporation" drayverlari)
    if (re.test(name) || (publisher && re.test(text))) {
      meta = { abbr: abbr || initials(name), color, category, label };
      break;
    }
  }
  meta ??= { abbr: initials(name), color: hashColor(name), category: "other" };
  cache.set(key, meta);
  return meta;
}

/** Faol oyna jarayoni nomini odamga tushunarli qiladi: "WINWORD.EXE" → "Microsoft Word". */
export function appLabel(name: string): string {
  return appMeta(name).label ?? name.replace(/\.(exe|bin)$/i, "");
}
