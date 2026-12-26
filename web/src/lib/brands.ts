// Ishlab chiqaruvchi va dasturlarning brend belgilari (Simple Icons, CC0).
// Faqat kerakli belgilar import qilinadi — qolgani yig'ishda tashlab yuboriladi.
// Belgi topilmasa null: chaqiruvchi o'zining zaxira belgisini (qisqartma, tur ikonkasi) ko'rsatadi.

import {
  si7zip,
  siAcer,
  siAmd,
  siAndroidstudio,
  siAnydesk,
  siApple,
  siArduino,
  siAsus,
  siAudacity,
  siAvast,
  siBattledotnet,
  siBitdefender,
  siBlender,
  siBrave,
  siBroadcom,
  siCcleaner,
  siCorsair,
  siDell,
  siDiscord,
  siDocker,
  siDropbox,
  siEpicgames,
  siEpson,
  siFigma,
  siFirefoxbrowser,
  siGimp,
  siGit,
  siGithub,
  siGoogle,
  siGoogledrive,
  siGooglechrome,
  siGoogleearth,
  siHp,
  siHuawei,
  siHyperx,
  siInkscape,
  siIntel,
  siJetbrains,
  siKaspersky,
  siKingstontechnology,
  siKrita,
  siKyocera,
  siLenovo,
  siLg,
  siLibreoffice,
  siMalwarebytes,
  siMcafee,
  siMediatek,
  siMozilla,
  siMsi,
  siNodedotjs,
  siNotepadplusplus,
  siNvidia,
  siObsstudio,
  siOnlyoffice,
  siOpera,
  siOperagx,
  siPostman,
  siPycharm,
  siPython,
  siQbittorrent,
  siQualcomm,
  siRazer,
  siRoblox,
  siRustdesk,
  siSamsung,
  siScratch,
  siSeagate,
  siSennheiser,
  siSony,
  siSpotify,
  siSteam,
  siSteelseries,
  siSublimetext,
  siTeamviewer,
  siTelegram,
  siThunderbird,
  siToshiba,
  siTplink,
  siUnity,
  siViber,
  siVirtualbox,
  siVivaldi,
  siVlcmediaplayer,
  siVmware,
  siWhatsapp,
  siXiaomi,
  siZoom,
  type SimpleIcon,
} from "simple-icons";

export interface Brand {
  title: string;
  /** SVG path, 24×24 */
  path: string;
  /** "#RRGGBB" — juda och/to'q ranglar mavzuga qarab almashtiriladi (BrandIcon) */
  hex: string;
  /** Ko'p rangli belgi: har bo'lak o'z rangida chiziladi (path o'rniga) */
  parts?: { path: string; fill: string }[];
}

const b = (i: SimpleIcon): Brand => ({ title: i.title, path: i.path, hex: `#${i.hex}` });

type Rule = [RegExp, SimpleIcon];

// Uskuna va tashqi qurilma ishlab chiqaruvchilari (vendor matni yoki model nomi bo'yicha)
const VENDORS: Rule[] = [
  [/\bintel\b|genuineintel/i, siIntel],
  [/\bamd\b|authenticamd|advanced micro|radeon|ryzen|athlon|\bati\b/i, siAmd],
  [/nvidia|geforce|quadro|\brtx\b|\bgtx\b/i, siNvidia],
  [/\bapple\b/i, siApple],
  [/qualcomm|snapdragon|atheros/i, siQualcomm],
  [/mediatek/i, siMediatek],
  [/broadcom/i, siBroadcom],
  [/samsung/i, siSamsung],
  [/seagate/i, siSeagate],
  [/kingston/i, siKingstontechnology],
  [/hyperx/i, siHyperx],
  [/toshiba|kioxia/i, siToshiba],
  [/\basus|asustek|\brog\b/i, siAsus],
  [/\bmsi\b|micro-star/i, siMsi],
  [/lenovo/i, siLenovo],
  [/hewlett|\bhp\b|\bhpe\b/i, siHp],
  [/\bdell\b|alienware/i, siDell],
  [/\bacer\b|predator/i, siAcer],
  [/razer/i, siRazer],
  [/steelseries/i, siSteelseries],
  [/corsair/i, siCorsair],
  [/sennheiser|epos/i, siSennheiser],
  [/\bsony\b/i, siSony],
  [/epson/i, siEpson],
  [/kyocera/i, siKyocera],
  [/\blg\b|lg electronics|goldstar/i, siLg],
  [/xiaomi|redmi/i, siXiaomi],
  [/huawei|honor/i, siHuawei],
  [/tp-?link/i, siTplink],
];

const vendorCache = new Map<string, Brand | null>();

/** "Intel(R) Corporation", "NVIDIA GeForce RTX 3060", "Apple M1 Max" → brend belgisi. */
export function vendorBrand(...texts: (string | null | undefined)[]): Brand | null {
  const text = texts.filter(Boolean).join(" ").trim();
  if (!text) return null;
  const hit = vendorCache.get(text);
  if (hit !== undefined) return hit;
  const rule = VENDORS.find(([re]) => re.test(text));
  const out = rule ? b(rule[1]) : null;
  vendorCache.set(text, out);
  return out;
}

// Dasturlar (o'rnatilgan dastur nomi yoki faol oyna jarayoni "chrome.exe").
// Tartib muhim: aniqrog'i oldin ("Opera GX" → Opera GX, "Opera" → Opera).
const APPS: Rule[] = [
  [/chrome/i, siGooglechrome],
  [/firefox/i, siFirefoxbrowser],
  [/opera ?gx/i, siOperagx],
  [/\bopera\b|opera\.exe|launcher\.exe.*opera/i, siOpera],
  [/brave/i, siBrave],
  [/vivaldi/i, siVivaldi],
  [/thunderbird/i, siThunderbird],
  [/telegram/i, siTelegram],
  [/whatsapp/i, siWhatsapp],
  [/\bzoom\b|zoom\.exe/i, siZoom],
  [/discord/i, siDiscord],
  [/viber/i, siViber],
  [/anydesk/i, siAnydesk],
  [/teamviewer/i, siTeamviewer],
  [/rustdesk/i, siRustdesk],
  [/libreoffice|soffice/i, siLibreoffice],
  [/onlyoffice/i, siOnlyoffice],
  [/notepad\+\+/i, siNotepadplusplus],
  [/sublime/i, siSublimetext],
  [/pycharm/i, siPycharm],
  [/jetbrains|intellij|webstorm|clion|rider|goland|phpstorm/i, siJetbrains],
  [/android studio/i, siAndroidstudio],
  [/python|pythonw?\.exe/i, siPython],
  [/node\.?js|^node\.exe$/i, siNodedotjs],
  [/github desktop|githubdesktop/i, siGithub],
  [/^git(\.exe)?$|\bgit\b(?! ?hub)/i, siGit],
  [/docker/i, siDocker],
  [/postman/i, siPostman],
  [/virtualbox/i, siVirtualbox],
  [/vmware/i, siVmware],
  [/arduino/i, siArduino],
  [/scratch/i, siScratch],
  [/unity/i, siUnity],
  [/figma/i, siFigma],
  [/blender/i, siBlender],
  [/gimp/i, siGimp],
  [/inkscape/i, siInkscape],
  [/krita/i, siKrita],
  [/audacity/i, siAudacity],
  [/obs studio|obs64|obs32/i, siObsstudio],
  [/\bvlc\b|vlc\.exe/i, siVlcmediaplayer],
  [/spotify/i, siSpotify],
  [/7-?zip|7zfm/i, si7zip],
  [/qbittorrent/i, siQbittorrent],
  [/google drive|googledrivefs/i, siGoogledrive],
  [/google earth/i, siGoogleearth],
  [/dropbox/i, siDropbox],
  [/kaspersky|avp\.exe/i, siKaspersky],
  [/avast/i, siAvast],
  [/bitdefender/i, siBitdefender],
  [/malwarebytes/i, siMalwarebytes],
  [/mcafee/i, siMcafee],
  [/ccleaner/i, siCcleaner],
  [/steam/i, siSteam],
  [/epic games/i, siEpicgames],
  [/battle\.net/i, siBattledotnet],
  [/roblox/i, siRoblox],
  // Drayver paketlari — ishlab chiqaruvchi belgisi
  [/nvidia|geforce/i, siNvidia],
  [/\bamd\b|radeon|ryzen/i, siAmd],
  [/\bintel\b/i, siIntel],
];

const appCache = new Map<string, Brand | null>();

/** Dastur nomi → brend belgisi (Chrome, Telegram, Steam ...). */
export function appBrand(name: string, publisher?: string | null): Brand | null {
  const key = `${name}|${publisher ?? ""}`;
  const hit = appCache.get(key);
  if (hit !== undefined) return hit;
  // Microsoft mahsulotlari Simple Icons'da yo'q — ularga yolg'on belgi qo'ymaymiz
  const rule = /microsoft|windows/i.test(name) ? undefined : APPS.find(([re]) => re.test(name));
  const out = rule ? b(rule[1]) : null;
  appCache.set(key, out);
  return out;
}

// ------------------------------------------------------------------ dastur -> ishlab chiqaruvchi

/** Simple Icons'da Microsoft belgisi yo'q — uning to'rt kvadratli belgisi shu yerda chizilgan. */
const microsoft: Brand = {
  title: "Microsoft",
  path: "M1 1h10.5v10.5H1zM12.5 1H23v10.5H12.5zM1 12.5h10.5V23H1zM12.5 12.5H23V23H12.5z",
  hex: "#0078D4",
  parts: [
    { path: "M1 1h10.5v10.5H1z", fill: "#F25022" },
    { path: "M12.5 1H23v10.5H12.5z", fill: "#7FBA00" },
    { path: "M1 12.5h10.5V23H1z", fill: "#00A4EF" },
    { path: "M12.5 12.5H23V23H12.5z", fill: "#FFB900" },
  ],
};

// Faol oyna jarayoni nomi ("WINWORD.EXE", "chrome.exe") yoki dastur nomi bo'yicha. Bu yerda faqat
// mahsulot belgisi ishlab chiqaruvchinikidan farq qiladiganlari; qolganlarida (Telegram, Zoom, Opera,
// VLC ...) ikkalasi bir xil — ular APPS'dan olinadi.
const APP_VENDORS: [RegExp, Brand][] = [
  [/chrome|google ?drive|google ?earth|android ?studio|^studio64\.exe$/i, b(siGoogle)],
  [/firefox|thunderbird/i, b(siMozilla)],
  [/pycharm|intellij|^idea(64)?\.exe$|webstorm|clion|goland|phpstorm|datagrip|rustrover|^rider(64)?\.exe$/i, b(siJetbrains)],
  [
    new RegExp(
      [
        "microsoft|windows|visual studio",
        "winword|excel|powerpnt|powerpoint|outlook|^olk\\.exe$|onenote|msaccess|mspub|^visio|winproj",
        "msedge|iexplore|internet explorer|\\bteams|msteams|skype|onedrive",
        "^(explorer|notepad|mspaint|wordpad|calc|calculatorapp|code|devenv|mstsc|cmd|conhost|powershell|pwsh|taskmgr|mmc|regedit|control|rundll32|dllhost|msiexec|wmplayer|photos|lockapp)(\\.exe)?$",
        "snippingtool|screenclippinghost|systemsettings|applicationframehost|(shell|startmenu)experiencehost|search(host|app|ui)\\.exe|gamebar|textinputhost",
      ].join("|"),
      "i",
    ),
    microsoft,
  ],
];

const appVendorCache = new Map<string, Brand | null>();

/** Dasturni kim ishlab chiqargan: "WINWORD.EXE" → Microsoft, "chrome.exe" → Google. Noma'lum bo'lsa null. */
export function appVendor(name: string): Brand | null {
  const key = name.trim();
  const hit = appVendorCache.get(key);
  if (hit !== undefined) return hit;
  const out = APP_VENDORS.find(([re]) => re.test(key))?.[1] ?? appBrand(key);
  appVendorCache.set(key, out);
  return out;
}
