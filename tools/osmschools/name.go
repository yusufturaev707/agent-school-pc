package main

import (
	"regexp"
	"strconv"
	"strings"
)

// Maktab nomini tozalash va tasniflash.
//
// OpenStreetMap'da nomlar turli ko'rinishda: "Uychi tumani 1-maktab", "Shkola No. 18",
// "School #2", "23-mektep" (qoraqalpoqcha), "Paxtaobod tumani 69-IDUM". Bitta maktab bir necha
// marta (har binosi alohida) chizilgan bo'lishi ham mumkin. Shuning uchun raqamli umumta'lim
// maktablari bir xil ko'rinishga keltiriladi ("12-son maktab"), bu takrorlarni topishga ham yordam
// beradi. Musiqa, sport, o'quv markazlari va h.k. umumta'lim maktabi emas — tashlab yuboriladi.

// skipWords — bular umumta'lim maktabi emas (kompyuter monitoringi kerak emas).
var skipWords = []string{
	"musiq", "muzyk", "music", "sport", "olimp", "olymp", "san'at", "sanat", " art", "art ",
	"madaniyat", "culture", "learning", "o'quv markaz", "oquv markaz", "markaz", "center", "centre",
	"course", "kurs", "academy", "akadem", "english", "ielts", "language", "barkamol", "texnikum",
	"tekhnikum", "kollej", "college", "litsey", "litsei", "lyceum", "institut", "universitet",
	"university", "madrasa", "bog'cha", "kindergarten", "detskii sad", "avtomaktab", "driving",
	"haydovchi", "studio", "studiya", "malaka oshirish", "vatanparvar", "neft va gaz", "shakhmat",
	"shaxmat", "chess", "rassom", "xoreograf", "raqs", "dance", "tennis", "futbol", "football",
}

// specialWords — raqamsiz, lekin haqiqiy umumta'lim maktabi bo'lgan turlar (nomi o'zgarmaydi).
var specialWords = []string{
	"prezident maktab", "presidential school", "ixtisoslashtirilgan", "ixtisoslashgan",
	"ijod maktab", "creative school", "maktab-internat", "maktab internat", "boarding school",
}

var (
	// "12-maktab", "12 - son maktab", "12-sonli umumiy...", "69-IDUM", "23-mektep"
	numBefore = regexp.MustCompile(`(?i)(\d{1,3})\s*-?\s*(?:son(?:liy?)?\s*-?\s*)?(?:maktab|mektep|umum|idum|dium|davlat\s+ixtisos|ixtisos|o'rta)`)
	// "maktab-internat", "maktab internati" — lekin "International School" emas
	internat = regexp.MustCompile(`(?i)internat(?:i)?\b|boarding`)
	// "Shkola No. 18", "School #2", "school number #12", "Secondary school of Chimbay district №5"
	numAfter = regexp.MustCompile(`(?i)(?:shkola|school|maktab|mektep|№|no\.|#)\D{0,24}?(\d{1,3})\b`)
	numOnly  = regexp.MustCompile(`^\s*№?\s*(\d{1,3})\s*$`)
	spaces   = regexp.MustCompile(`\s+`)
	// "... 13-maktab Tam-Tum filiali" — filial joyi (filialning o'z kompyuterlari bor, alohida maktab)
	branchPlace = regexp.MustCompile(`(?i)([A-Za-z'][A-Za-z'-]*)\s+filial`)
)

// branch — filial bo'lsa nomga qo'shimcha: " (Tam-Tum filiali)" yoki " filiali".
func branch(s, low string) string {
	if !strings.Contains(low, "filial") {
		return ""
	}
	if m := branchPlace.FindStringSubmatch(s); m != nil {
		w := strings.ToLower(m[1])
		if !strings.HasPrefix(w, "maktab") && !strings.HasPrefix(w, "mektep") && !strings.HasPrefix(w, "son") {
			return " (" + m[1] + " filiali)"
		}
	}
	return " filiali"
}

// apostrophes — OSM'dagi turli tutuq belgilarini oddiy ' ga keltiradi (Oʻ, O‘, O`, O’).
var apostrophes = strings.NewReplacer("ʻ", "'", "ʼ", "'", "‘", "'", "’", "'", "`", "'", "´", "'", "\uFFFD", "'")

// schoolName — OSM nomidan umumta'lim maktabi nomini chiqaradi. ok=false — maktab emas yoki
// nomi aniq emas ("Maktab", bo'sh), bunday obyekt ro'yxatga kirmaydi.
func schoolName(raw string) (name string, ok bool) {
	s := strings.TrimSpace(spaces.ReplaceAllString(apostrophes.Replace(raw), " "))
	if s == "" {
		return "", false
	}
	low := " " + strings.ToLower(s) + " "
	for _, w := range skipWords {
		if strings.Contains(low, w) {
			return "", false
		}
	}

	n := 0
	for _, re := range []*regexp.Regexp{numOnly, numBefore, numAfter} {
		if m := re.FindStringSubmatch(s); m != nil {
			n, _ = strconv.Atoi(m[1])
			break
		}
	}
	if n > 0 && n < 1000 {
		kind := "maktab"
		switch {
		case strings.Contains(low, "idum") || strings.Contains(low, "davlat ixtisos"):
			kind = "IDUM"
		case strings.Contains(low, "dium"):
			kind = "DIUM"
		case strings.Contains(low, "ixtisos") && internat.MatchString(s):
			kind = "ixtisoslashtirilgan maktab-internat"
		case strings.Contains(low, "ixtisos"):
			kind = "ixtisoslashtirilgan maktab"
		case internat.MatchString(s):
			kind = "maktab-internat"
		}
		return strconv.Itoa(n) + "-son " + kind + branch(s, low), true
	}

	for _, w := range specialWords {
		if strings.Contains(low, w) {
			return s, len([]rune(s)) <= 200
		}
	}
	return "", false
}
