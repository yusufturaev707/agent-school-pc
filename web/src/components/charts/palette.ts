// Grafik ranglari — styles.css dagi tasdiqlangan palitra (yorug'/qorong'i rejimda o'zi almashadi).
//
// Qoidalar:
// - Seriya ranglari DOIM shu tartibda beriladi (1-seriya ko'k, 2-seriya to'q sariq ...).
// - 8 tadan ko'p seriya bo'lsa — qolganlari "Boshqalar"ga yig'iladi (yangi rang o'ylab topilmaydi).
// - Rang seriyaga (masalan, "Andijon") bog'lanadi, uning o'rniga emas: filtr o'zgarsa ham rang saqlanadi.

export const SERIES = Array.from({ length: 8 }, (_, i) => `var(--series-${i + 1})`);
export const OTHER = "var(--series-other)";
export const MAX_SERIES = 8;

/** Ketma-ket (miqdor) shkala: kam — och, ko'p — to'q (qorong'i rejimda teskari: kam — fonga yaqin). */
export const SEQ = ["var(--seq-1)", "var(--seq-2)", "var(--seq-3)", "var(--seq-4)", "var(--seq-5)", "var(--seq-6)", "var(--seq-7)"];

/** 5 bosqichli shkala (xarita va issiqlik xaritasi uchun). */
export const SEQ5 = [SEQ[0], SEQ[2], SEQ[3], SEQ[4], SEQ[6]];

/** Qiymatni bosqichga ajratadi: [min, max] oralig'i teng 5 qismga. */
export function seqBins(min: number, max: number, steps = SEQ5.length) {
  const span = max - min || 1;
  const edges = Array.from({ length: steps + 1 }, (_, i) => min + (span * i) / steps);
  const index = (v: number) => Math.min(steps - 1, Math.max(0, Math.floor(((v - min) / span) * steps)));
  return { edges, color: (v: number) => SEQ5[index(v)], index };
}

/** Seriya ranglari: kalit -> rang (birinchi kelgan tartibda, barqaror). */
export function seriesColors(keys: string[]): Map<string, string> {
  const m = new Map<string, string>();
  keys.forEach((k, i) => m.set(k, k === "__other" ? OTHER : SERIES[i % SERIES.length]));
  return m;
}
