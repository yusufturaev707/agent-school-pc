// Kompyuterning tarmoq manzillari: qidiruvda nima mos kelganini ko'rsatish uchun.
// Server qidiruvi (analytics.searchSQL) bilan bir xil qoida: IP — boshidan, MAC — ajratgichsiz ham.

interface NetFields {
  local_ip?: string | null;
  public_ip?: string | null;
  mac?: string | null;
}

/** "e8-9c:25" → "e89c25"; MAC qismiga o'xshamasa — "". */
export function macHex(q: string): string {
  const s = q.trim().replace(/[:.-]/g, "");
  return /^[0-9a-f]+$/i.test(s) ? s.toLowerCase() : "";
}

export type NetMatch = "local_ip" | "public_ip" | "mac";

/** Qidiruv matni qaysi tarmoq maydoniga mos keldi (nomga mos kelsa — null). */
export function netMatch(d: NetFields, q: string): NetMatch | null {
  const t = q.trim();
  if (!t) return null;
  if (d.local_ip?.startsWith(t)) return "local_ip";
  if (d.public_ip?.startsWith(t)) return "public_ip";
  const hex = macHex(t);
  if (d.mac && hex.length >= 4 && d.mac.replace(/:/g, "").toLowerCase().includes(hex)) return "mac";
  return null;
}

export const NET_LABEL: Record<NetMatch, string> = { local_ip: "Ichki IP", public_ip: "Tashqi IP", mac: "MAC" };
