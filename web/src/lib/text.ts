/** Solishtirish kaliti: katta-kichik harf, tutuq belgisi turi va ortiqcha bo'shliq farq qilmaydi */
export const foldName = (s: string) =>
  s
    .toLocaleLowerCase("uz")
    .replace(/[ʻʼ'‘’`´ʹ]/g, "")
    .replace(/\s+/g, " ")
    .trim();

/** Nomlarni odam kutgan tartibda saralash: 2-maktab 10-maktabdan oldin */
const collator = new Intl.Collator("uz", { numeric: true, sensitivity: "base" });
export const byName = (a: { name: string }, b: { name: string }) => collator.compare(a.name, b.name);
