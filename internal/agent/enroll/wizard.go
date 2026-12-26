package enroll

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
)

// Bu fayl Windows installerining "Maktabni tanlang" oynasi uchun.
//
// Installer (Inno Setup, Pascal) tarmoqqa o'zi chiqmaydi: agent.exe'ni ko'rinmas holda chaqirib,
// natijani vaqtinchalik fayldan o'qiydi. Fayl — UTF-8 (BOM bilan), qatorlar:
//
//	OK                       XATO
//	12<TAB>Andijon viloyati  Serverga ulanib bo'lmadi. ...   <- oynada ko'rsatiladi
//	14<TAB>Buxoro viloyati   Get "https://...": dial tcp ... <- faqat o'rnatish jurnaliga

// Place — viloyat, tuman yoki maktab.
type Place = node

// List — installer ro'yxatlari: viloyatlar, `region` viloyatining tumanlari yoki `district`
// tumanining maktablari.
func List(ctx context.Context, serverURL, token string, region, district int) ([]Place, error) {
	api := newClient(strings.TrimRight(serverURL, "/"), token)
	switch {
	case district != 0:
		return api.schools(ctx, district)
	case region != 0:
		return api.districts(ctx, region)
	default:
		return api.regions(ctx)
	}
}

// WriteResult — natijani installer o'qiydigan faylga yozadi.
func WriteResult(path string, places []Place, err error) error {
	var b bytes.Buffer
	b.WriteString("\uFEFF")
	if err != nil {
		fmt.Fprintf(&b, "XATO\r\n%s\r\n%s\r\n", UserMessage(err), oneLine(err.Error()))
	} else {
		b.WriteString("OK\r\n")
		for _, p := range places {
			fmt.Fprintf(&b, "%d\t%s\r\n", p.ID, oneLine(p.Name))
		}
	}
	return os.WriteFile(path, b.Bytes(), 0o600)
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// UserMessage — texnik xodimga ko'rsatiladigan sabab va nima qilish kerakligi.
// Server manzili va token bu matnga tushmaydi: ular oynada ko'rinmasligi kerak.
func UserMessage(err error) string {
	var status *statusError
	switch {
	case errors.Is(err, errNotAdmin):
		return "Administrator huquqi yetarli emas. Faylni o'ng tugma bilan bosib, \"Run as administrator\" ni tanlang."
	case errors.As(err, &status):
		switch {
		case status.Code == http.StatusUnauthorized:
			return "Server bu o'rnatish faylini tanimadi: fayl eskirgan. Administratordan yangi o'rnatish faylini oling."
		case status.Code == http.StatusNotFound && status.Method == http.MethodPost:
			return "Tanlangan maktab serverda topilmadi. Ro'yxatni yangilab, qayta tanlang."
		case status.Code >= 500:
			return "Serverda vaqtinchalik nosozlik. Birozdan keyin qayta urinib ko'ring."
		}
		return fmt.Sprintf("Server so'rovni qabul qilmadi (kod %d). Administratorga xabar bering.", status.Code)
	case errors.As(err, new(*url.Error)): // javob umuman kelmadi: DNS, tarmoq, TLS, vaqt tugadi
		return "Serverga ulanib bo'lmadi. Kompyuterning internet aloqasini tekshirib, qayta urinib ko'ring."
	}
	return "Kutilmagan xato yuz berdi. Sababi o'rnatish jurnalida yozilgan."
}

// sortNatural — "2-maktab" "10-maktab"dan oldin turadi (server alifbo bo'yicha beradi: 1, 10, 100, 2).
func sortNatural(items []node) {
	slices.SortStableFunc(items, func(a, b node) int { return compareNatural(a.Name, b.Name) })
}

func compareNatural(a, b string) int {
	for a != "" && b != "" {
		na, nb := digits(a), digits(b)
		if na == "" || nb == "" {
			if a[0] != b[0] {
				return strings.Compare(a, b)
			}
			a, b = a[1:], b[1:]
			continue
		}
		a, b = a[len(na):], b[len(nb):]
		na, nb = strings.TrimLeft(na, "0"), strings.TrimLeft(nb, "0")
		if len(na) != len(nb) {
			return len(na) - len(nb)
		}
		if c := strings.Compare(na, nb); c != 0 {
			return c
		}
	}
	return len(a) - len(b)
}

func digits(s string) string {
	n := 0
	for n < len(s) && s[n] >= '0' && s[n] <= '9' {
		n++
	}
	return s[:n]
}
