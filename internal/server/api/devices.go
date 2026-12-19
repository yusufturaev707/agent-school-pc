package api

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/yusufturaev707/agent-school-pc/internal/server/auth"
	"github.com/yusufturaev707/agent-school-pc/internal/server/commands"
	"github.com/yusufturaev707/agent-school-pc/internal/server/store"
	"github.com/yusufturaev707/agent-school-pc/internal/server/store/db"
	"github.com/yusufturaev707/agent-school-pc/internal/server/timeline"
	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

// ---------------------------------------------------------------- ro'yxat

func (s *Server) listDevices(w http.ResponseWriter, r *http.Request, u auth.User) error {
	sc, err := s.scope(r, u)
	if err != nil {
		return err
	}
	page, err := intParam(r, "page", 1, 1, 1_000_000)
	if err != nil {
		return err
	}
	pageSize, err := intParam(r, "page_size", 50, 1, 200)
	if err != nil {
		return err
	}

	region, district, school := sc.Filter()
	q := r.URL.Query()
	var status *db.DeviceStatus
	if v := q.Get("status"); v != "" {
		st := db.DeviceStatus(v)
		if st != db.DeviceStatusOnline && st != db.DeviceStatusOffline && st != db.DeviceStatusNoConnection {
			return errInvalid("status: online | offline | no_connection")
		}
		status = &st
	}
	var condition *db.DeviceCondition
	if v := q.Get("condition"); v != "" {
		c := db.DeviceCondition(v)
		if c != db.DeviceConditionWorking && c != db.DeviceConditionBroken {
			return errInvalid("condition: working | broken")
		}
		condition = &c
	}
	var search *string
	if v := q.Get("q"); v != "" {
		search = &v
	}

	ctx := r.Context()
	total, err := s.q().CountDevices(ctx, db.CountDevicesParams{
		RegionID: region, DistrictID: district, SchoolID: school, Status: status, Condition: condition, Q: search,
	})
	if err != nil {
		return err
	}
	items, err := s.q().ListDevices(ctx, db.ListDevicesParams{
		RegionID: region, DistrictID: district, SchoolID: school, Status: status, Condition: condition, Q: search,
		PageLimit: int32(pageSize), PageOffset: int32((page - 1) * pageSize),
	})
	if err != nil {
		return err
	}

	// DB'dagi status ~10s kechikishi mumkin — sahifadagi kompyuterlar uchun Redis'dan jonli qiymat
	ids := make([]string, len(items))
	for i, it := range items {
		ids[i] = store.UUIDString(it.ID)
	}
	for i, live := range s.Presence.Live(ctx, ids) {
		if live != "" {
			items[i].Status = db.DeviceStatus(live)
		}
	}
	return writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "page": page, "page_size": pageSize})
}

// ---------------------------------------------------------------- kartochka

func (s *Server) getDevice(w http.ResponseWriter, r *http.Request, _ auth.User, d db.GetDeviceRow) error {
	if live := s.Presence.Live(r.Context(), []string{store.UUIDString(d.ID)}); live[0] != "" {
		d.Status = db.DeviceStatus(live[0])
	}
	return writeJSON(w, http.StatusOK, d)
}

func (s *Server) patchDevice(w http.ResponseWriter, r *http.Request, _ auth.User, d db.GetDeviceRow) error {
	var body struct {
		Condition db.DeviceCondition `json:"condition"`
	}
	if err := readJSON(w, r, &body); err != nil {
		return err
	}
	if body.Condition != db.DeviceConditionWorking && body.Condition != db.DeviceConditionBroken {
		return errInvalid("condition: working | broken")
	}
	if err := s.q().SetDeviceCondition(r.Context(), db.SetDeviceConditionParams{ID: d.ID, Condition: body.Condition}); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---------------------------------------------------------------- timeline (yoniq/o'chiq)

type powerEvent struct {
	Time time.Time `json:"time"`
	Kind string    `json:"kind"`
}

// timeline — daqiqa aniqligidagi segmentlar: on / on_no_connection / off. Oraliq <= 31 kun.
func (s *Server) timeline(w http.ResponseWriter, r *http.Request, _ auth.User, d db.GetDeviceRow) error {
	start, end, err := parseRange(r, 31)
	if err != nil {
		return err
	}
	if now := time.Now(); end.After(now) {
		end = now // kelajak uchun segment chizmaymiz
	}
	if !end.After(start) {
		return writeJSON(w, http.StatusOK, map[string]any{
			"segments": []timeline.Segment{}, "totals": timeline.Summarize(nil), "power_events": []powerEvent{},
		})
	}

	ctx, q := r.Context(), s.q()
	uptimeRows, err := q.UptimeSamplesInRange(ctx, db.UptimeSamplesInRangeParams{DeviceID: d.ID, RangeStart: start, RangeEnd: end})
	if err != nil {
		return err
	}
	statusRows, err := q.StatusEventsInRange(ctx, db.StatusEventsInRangeParams{DeviceID: d.ID, RangeStart: start, RangeEnd: end})
	if err != nil {
		return err
	}
	initial, err := q.LastStatusBefore(ctx, db.LastStatusBeforeParams{DeviceID: d.ID, Before: start})
	if err != nil && !store.IsNoRows(err) {
		return err
	}
	powerRows, err := q.PowerEventsInRange(ctx, db.PowerEventsInRangeParams{DeviceID: d.ID, RangeStart: start, RangeEnd: end})
	if err != nil {
		return err
	}

	uptime := make([]timeline.Interval, len(uptimeRows))
	for i, row := range uptimeRows {
		uptime[i] = timeline.Interval{Start: row.Time, End: row.EndTime}
	}
	events := make([]timeline.StatusEvent, len(statusRows))
	for i, row := range statusRows {
		events[i] = timeline.StatusEvent{Time: row.Time, Status: string(row.Status)}
	}
	segments := timeline.Build(uptime, timeline.OnlineIntervals(events, string(initial), start, end), start, end)
	if segments == nil {
		segments = []timeline.Segment{}
	}
	power := make([]powerEvent, len(powerRows))
	for i, row := range powerRows {
		power[i] = powerEvent{row.Time, row.Kind}
	}
	return writeJSON(w, http.StatusOK, map[string]any{
		"segments": segments, "totals": timeline.Summarize(segments), "power_events": power,
	})
}

type bucketRow struct {
	Bucket  time.Time `json:"bucket"`
	Seconds int64     `json:"seconds"`
}

// uptime — soat / kun / oy bo'yicha jami yoniq vaqt (soniya).
func (s *Server) uptime(w http.ResponseWriter, r *http.Request, _ auth.User, d db.GetDeviceRow) error {
	bucket := r.URL.Query().Get("bucket")
	if bucket == "" {
		bucket = "day"
	}
	maxDays := 3660
	switch bucket {
	case "hour":
		maxDays = 31
	case "day", "month":
	default:
		return errInvalid("bucket: hour | day | month")
	}
	start, end, err := parseRange(r, maxDays)
	if err != nil {
		return err
	}

	ctx, q := r.Context(), s.q()
	out := []bucketRow{}
	switch bucket {
	case "hour":
		rows, err := q.UptimeByHour(ctx, db.UptimeByHourParams{DeviceID: d.ID, RangeStart: start, RangeEnd: end})
		if err != nil {
			return err
		}
		for _, row := range rows {
			out = append(out, bucketRow{row.Bucket, row.Seconds})
		}
	case "day":
		rows, err := q.UptimeByDay(ctx, db.UptimeByDayParams{DeviceID: d.ID, RangeStart: start, RangeEnd: end})
		if err != nil {
			return err
		}
		for _, row := range rows {
			out = append(out, bucketRow{row.Bucket, row.Seconds})
		}
	case "month":
		rows, err := q.UptimeByMonth(ctx, db.UptimeByMonthParams{DeviceID: d.ID, RangeStart: start, RangeEnd: end})
		if err != nil {
			return err
		}
		for _, row := range rows {
			out = append(out, bucketRow{row.Bucket, row.Seconds})
		}
	}
	return writeJSON(w, http.StatusOK, out)
}

// ---------------------------------------------------------------- dasturlar ishlatilishi

type appSeconds struct {
	AppName string `json:"app_name"`
	Seconds int64  `json:"seconds"`
}

// appUsage — oraliqda qaysi dasturda qancha vaqt ishlangani (kamayish tartibida).
func (s *Server) appUsage(w http.ResponseWriter, r *http.Request, _ auth.User, d db.GetDeviceRow) error {
	start, end, err := parseRange(r, 400)
	if err != nil {
		return err
	}
	limit, err := intParam(r, "limit", 50, 1, 500)
	if err != nil {
		return err
	}
	ctx, q := r.Context(), s.q()
	out := []appSeconds{}
	// Qisqa oraliq — xom jadval (daqiqa aniqligi), uzun — soatlik yig'indi (tez)
	if end.Sub(start) <= 48*time.Hour {
		rows, err := q.AppUsageRaw(ctx, db.AppUsageRawParams{DeviceID: d.ID, RangeStart: start, RangeEnd: end, MaxRows: int32(limit)})
		if err != nil {
			return err
		}
		for _, row := range rows {
			out = append(out, appSeconds{row.AppName, row.Seconds})
		}
	} else {
		rows, err := q.AppUsageHourly(ctx, db.AppUsageHourlyParams{DeviceID: d.ID, RangeStart: start, RangeEnd: end, MaxRows: int32(limit)})
		if err != nil {
			return err
		}
		for _, row := range rows {
			out = append(out, appSeconds{row.AppName, row.Seconds})
		}
	}
	return writeJSON(w, http.StatusOK, out)
}

// appSessions — xom sessiyalar (kun ko'rinishidagi "qaysi soatda qaysi dastur" chizmasi uchun).
func (s *Server) appSessions(w http.ResponseWriter, r *http.Request, _ auth.User, d db.GetDeviceRow) error {
	start, end, err := parseRange(r, 2)
	if err != nil {
		return err
	}
	rows, err := s.q().AppSessions(r.Context(), db.AppSessionsParams{DeviceID: d.ID, RangeStart: start, RangeEnd: end})
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, rows)
}

// ---------------------------------------------------------------- o'rnatilgan dasturlar va hardware

func (s *Server) software(w http.ResponseWriter, r *http.Request, _ auth.User, d db.GetDeviceRow) error {
	rows, err := s.q().ListSoftware(r.Context(), d.ID)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, rows)
}

func (s *Server) softwareChanges(w http.ResponseWriter, r *http.Request, _ auth.User, d db.GetDeviceRow) error {
	limit, err := intParam(r, "limit", 200, 1, 1000)
	if err != nil {
		return err
	}
	rows, err := s.q().ListSoftwareChanges(r.Context(), db.ListSoftwareChangesParams{DeviceID: d.ID, Limit: int32(limit)})
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, rows)
}

func (s *Server) hardware(w http.ResponseWriter, r *http.Request, _ auth.User, d db.GetDeviceRow) error {
	ctx, q := r.Context(), s.q()
	components, err := q.ListComponents(ctx, d.ID)
	if err != nil {
		return err
	}
	alerts, err := q.ListDeviceAlerts(ctx, d.ID)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"components": components, "alerts": alerts})
}

func (s *Server) resolveAlert(w http.ResponseWriter, r *http.Request, u auth.User, d db.GetDeviceRow) error {
	aid, err := pathInt(r, "aid")
	if err != nil {
		return err
	}
	userID := u.ID
	n, err := s.q().ResolveAlert(r.Context(), db.ResolveAlertParams{AlertID: int64(aid), DeviceID: d.ID, UserID: &userID})
	if err != nil {
		return err
	}
	if n == 0 {
		return errNotFound("Ochiq ogohlantirish topilmadi")
	}
	return writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---------------------------------------------------------------- boshqaruv

// uninstallCode — bir martalik, imzolangan o'chirish ruxsat kodi. Faqat respublika/viloyat admini beradi.
func (s *Server) uninstallCode(w http.ResponseWriter, r *http.Request, u auth.User, d db.GetDeviceRow) error {
	if u.Role != auth.LevelRepublic && u.Role != auth.LevelRegion {
		return errForbidden("Uninstall kodi berish huquqi yo'q")
	}
	nonce := auth.RandomString(12)
	expires := time.Now().Add(s.UninstallCodeTTL).Truncate(time.Second)
	userID := u.ID
	if err := s.q().InsertUninstallCode(r.Context(), db.InsertUninstallCodeParams{
		Nonce: nonce, DeviceID: d.ID, IssuedBy: userID, ExpiresAt: expires,
	}); err != nil {
		return err
	}
	code, err := s.Signer.Uninstall(store.UUIDString(d.ID), nonce, expires)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"code": code, "expires_at": expires})
}

// sendCommand — buyruq imzolanadi va Redis orqali kompyuter ulangan server instance'iga yetkaziladi.
func (s *Server) sendCommand(w http.ResponseWriter, r *http.Request, _ auth.User, d db.GetDeviceRow) error {
	var body struct {
		Command string         `json:"command"`
		Args    map[string]any `json:"args"`
	}
	if err := readJSON(w, r, &body); err != nil {
		return err
	}
	switch body.Command {
	case protocol.CmdUpdate, protocol.CmdResendInventory:
		body.Args = nil
	case protocol.CmdConfig:
		if err := validateConfigArgs(body.Args); err != nil {
			return err
		}
	default:
		return errInvalid("command: update | config | resend_inventory")
	}

	deviceID := store.UUIDString(d.ID)
	signed, err := s.Signer.Command(deviceID, body.Command, body.Args, commands.TTL)
	if err != nil {
		return err
	}
	if err := s.Commands.Enqueue(r.Context(), deviceID, signed); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]bool{"queued": true})
}

// validateConfigArgs — masofadan faqat ruxsat etilgan kalitlar va mantiqli qiymatlar o'zgartiriladi.
func validateConfigArgs(args map[string]any) error {
	if len(args) == 0 {
		return errInvalid(fmt.Sprintf("args bo'sh. Ruxsat etilgan kalitlar: %v", protocol.RemoteConfigKeys))
	}
	for k, v := range args {
		if !slices.Contains(protocol.RemoteConfigKeys, k) {
			return errInvalid(fmt.Sprintf("Ruxsat etilgan kalitlar: %v", protocol.RemoteConfigKeys))
		}
		var bad error
		switch k {
		case "heartbeat_interval_sec":
			n, ok := v.(float64)
			lo, hi := protocol.MinHeartbeat.Seconds(), protocol.MaxHeartbeat.Seconds()
			if !ok || n != float64(int(n)) || n < lo || n > hi {
				bad = fmt.Errorf("heartbeat_interval_sec %v..%v oralig'idagi butun son bo'lishi kerak", lo, hi)
			}
		case "log_level":
			if s, ok := v.(string); !ok || !slices.Contains([]string{"debug", "info", "warn", "error"}, s) {
				bad = errors.New("log_level: debug | info | warn | error")
			}
		case "update_channel":
			if s, ok := v.(string); !ok || s == "" || len(s) > 32 {
				bad = errors.New("update_channel bo'sh bo'lmagan qisqa matn bo'lishi kerak")
			}
		}
		if bad != nil {
			return errInvalid(bad.Error())
		}
	}
	return nil
}
