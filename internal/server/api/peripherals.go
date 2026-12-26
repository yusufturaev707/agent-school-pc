package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/yusufturaev707/agent-school-pc/internal/server/auth"
	"github.com/yusufturaev707/agent-school-pc/internal/server/store"
	"github.com/yusufturaev707/agent-school-pc/internal/server/store/db"
	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

//	GET  /api/devices/{id}/peripherals  tashqi qurilmalar (hozir ulangan + avval ko'rilgan) va ulanish tarixi
//	POST /api/devices/{id}/app-icons     {"keys": [...]} -> {"icons": {kalit: xesh}} (shu kompyuter, bo'lmasa umumiy)
//	POST /api/app-icons/map              {"keys": [...]} -> umumiy (eng ko'p kompyuterdagi) ikonkalar
//	GET  /api/app-icons/{sha256}         PNG (ochiq: <img> token yubora olmaydi; xesh — taxmin qilib bo'lmaydi)
//	POST /api/agent/icons/check          agent: kalit -> xesh; javob — serverda yo'q xeshlar
//	POST /api/agent/icons                agent: PNG'lar

type peripheralsResponse struct {
	// Supported — agent tashqi qurilmalarni yuboradimi (eski versiyada false — "agent yangilangach ko'rinadi").
	Supported bool                         `json:"supported"`
	UpdatedAt *time.Time                   `json:"updated_at"`
	Items     []db.ListPeripheralsRow      `json:"items"`
	Events    []db.ListPeripheralEventsRow `json:"events"`
}

func (s *Server) peripherals(w http.ResponseWriter, r *http.Request, _ auth.User, d db.GetDeviceRow) error {
	limit, err := intParam(r, "events", 100, 0, 500)
	if err != nil {
		return err
	}
	q := s.q()
	state, err := q.GetPeripheralsState(r.Context(), d.ID)
	if err != nil {
		return err
	}
	items, err := q.ListPeripherals(r.Context(), d.ID)
	if err != nil {
		return err
	}
	events, err := q.ListPeripheralEvents(r.Context(), db.ListPeripheralEventsParams{DeviceID: d.ID, Limit: int32(limit)})
	if err != nil {
		return err
	}
	if items == nil {
		items = []db.ListPeripheralsRow{}
	}
	if events == nil {
		events = []db.ListPeripheralEventsRow{}
	}
	return writeJSON(w, http.StatusOK, peripheralsResponse{
		Supported: state.PeripheralsAt != nil, UpdatedAt: state.PeripheralsAt, Items: items, Events: events,
	})
}

// ---------------------------------------------------------------- ikonkalar (panel)

const maxIconKeys = 600

type iconKeysRequest struct {
	Keys []string `json:"keys"`
}

func readIconKeys(w http.ResponseWriter, r *http.Request) ([]string, error) {
	var body iconKeysRequest
	if err := readJSON(w, r, &body); err != nil {
		return nil, err
	}
	if len(body.Keys) > maxIconKeys {
		return nil, errInvalid("Juda ko'p kalit")
	}
	keys := make([]string, 0, len(body.Keys))
	for _, k := range body.Keys {
		if protocol.ValidIconKey(k) {
			keys = append(keys, k)
		}
	}
	return keys, nil
}

func (s *Server) deviceAppIcons(w http.ResponseWriter, r *http.Request, _ auth.User, d db.GetDeviceRow) error {
	keys, err := readIconKeys(w, r)
	if err != nil {
		return err
	}
	out := map[string]string{}
	if len(keys) > 0 {
		rows, err := s.q().DeviceIconMap(r.Context(), db.DeviceIconMapParams{DeviceID: d.ID, Keys: keys})
		if err != nil {
			return err
		}
		for _, row := range rows {
			out[row.Key] = row.Sha256
		}
		// Shu kompyuterdan ikonka kelmagan (eski agent, Linux) — boshqa kompyuterlardagisi
		var rest []string
		for _, k := range keys {
			if _, ok := out[k]; !ok {
				rest = append(rest, k)
			}
		}
		if err := s.globalIcons(r, rest, out); err != nil {
			return err
		}
	}
	w.Header().Set("Cache-Control", "private, max-age=300")
	return writeJSON(w, http.StatusOK, map[string]any{"icons": out})
}

func (s *Server) appIconsMap(w http.ResponseWriter, r *http.Request, _ auth.User) error {
	keys, err := readIconKeys(w, r)
	if err != nil {
		return err
	}
	out := map[string]string{}
	if err := s.globalIcons(r, keys, out); err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "private, max-age=300")
	return writeJSON(w, http.StatusOK, map[string]any{"icons": out})
}

func (s *Server) globalIcons(r *http.Request, keys []string, out map[string]string) error {
	if len(keys) == 0 {
		return nil
	}
	rows, err := s.q().GlobalIconMap(r.Context(), keys)
	if err != nil {
		return err
	}
	for _, row := range rows {
		out[row.Key] = row.Sha256
	}
	return nil
}

var shaRe = regexp.MustCompile(`^[0-9a-f]{64}$`)

func (s *Server) appIcon(w http.ResponseWriter, r *http.Request) error {
	sum := r.PathValue("sha")
	if !shaRe.MatchString(sum) {
		return errNotFound("Ikonka topilmadi")
	}
	png, err := s.q().GetIcon(r.Context(), sum)
	if store.IsNoRows(err) {
		return errNotFound("Ikonka topilmadi")
	}
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", "image/png")
	h.Set("Cache-Control", "public, max-age=31536000, immutable") // mazmun xeshga bog'liq — o'zgarmaydi
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'")
	_, err = w.Write(png)
	return err
}

// ---------------------------------------------------------------- ikonkalar (agent)

const maxIconRefs = 2000

func (s *Server) agentIconsCheck(w http.ResponseWriter, r *http.Request) error {
	d, err := s.agentDevice(r)
	if err != nil {
		return err
	}
	var body protocol.IconCheckRequest
	if err := readJSON(w, r, &body); err != nil {
		return err
	}
	if len(body.Items) > maxIconRefs {
		return errInvalid("Juda ko'p ikonka")
	}
	ctx := r.Context()
	shas := make([]string, 0, len(body.Items))
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		for _, it := range body.Items {
			if !protocol.ValidIconKey(it.Key) || !shaRe.MatchString(it.SHA256) {
				continue
			}
			if err := q.UpsertDeviceIcon(ctx, db.UpsertDeviceIconParams{DeviceID: d.ID, Key: it.Key, Sha256: it.SHA256}); err != nil {
				return err
			}
			shas = append(shas, it.SHA256)
		}
		return q.MarkGenericIcons(ctx, d.ID)
	})
	if err != nil {
		return err
	}
	have, err := s.q().ExistingIcons(ctx, shas)
	if err != nil {
		return err
	}
	known := make(map[string]bool, len(have))
	for _, h := range have {
		known[h] = true
	}
	missing := []string{}
	for _, sum := range shas {
		if !known[sum] {
			known[sum] = true // takrorlarni bir marta so'raymiz
			missing = append(missing, sum)
		}
	}
	return writeJSON(w, http.StatusOK, protocol.IconCheckResponse{Missing: missing})
}

var pngMagic = []byte("\x89PNG\r\n\x1a\n")

func (s *Server) agentIconsUpload(w http.ResponseWriter, r *http.Request) error {
	dev, err := s.agentDevice(r)
	if err != nil {
		return err
	}
	var body protocol.IconUpload
	if err := readJSON(w, r, &body); err != nil {
		return err
	}
	if len(body.Icons) > 100 {
		return errInvalid("Juda ko'p ikonka")
	}
	for _, ic := range body.Icons {
		sum := sha256.Sum256(ic.PNG)
		// Xesh mazmunga mos bo'lmasa — boshqa kompyuterning ikonkasini almashtirishga urinish
		if hex.EncodeToString(sum[:]) != ic.SHA256 || len(ic.PNG) > protocol.MaxIconBytes || !bytes.HasPrefix(ic.PNG, pngMagic) {
			return errInvalid("Ikonka yaroqsiz")
		}
		if err := s.q().InsertIcon(r.Context(), db.InsertIconParams{Sha256: ic.SHA256, Png: ic.PNG}); err != nil {
			return err
		}
	}
	// "check" paytida rasm hali yo'q edi — umumiy (o'rnatuvchi) ikonka belgisini endi qo'yamiz
	if err := s.q().MarkGenericIcons(r.Context(), dev.ID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
