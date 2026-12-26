package collector

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"time"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/icons"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/secret"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/usage"
	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

// Dastur ikonkalari serverga WebSocket buferidan emas, alohida HTTP orqali ketadi:
//  1. POST /api/agent/icons/check — "shu kalitning ikonkasi shu xesh" ro'yxati (bir necha KB).
//     Server kalitlarni yozib qo'yadi va o'zida YO'Q xeshlarni qaytaradi.
//  2. POST /api/agent/icons — faqat o'sha PNG'lar.
// Chrome ikonkasi minglab kompyuterda bir xil: server uni bir marta oladi, qolganlar faqat xesh yuboradi.

const (
	iconsInterval  = 10 * time.Minute
	firstIcons     = 3 * time.Minute
	iconsRecheck   = 24 * time.Hour // to'liq ro'yxatni qayta tasdiqlash (server bazasi tiklangan bo'lsa)
	iconsRetry     = 24 * time.Hour // ajratib bo'lmagan ikonkani qayta urinish
	iconsPerRound  = 150
	iconsBatch     = 40
	iconsBatchSize = 1 << 20 // server so'rov tanasini 2 MB bilan cheklaydi (base64 +33%)
	maxHelperIcons = 500
)

type iconState struct {
	Sent      map[string]string `json:"sent"`   // kalit -> server tasdiqlagan xesh
	Failed    map[string]int64  `json:"failed"` // kalit -> oxirgi urinish (unix)
	CheckedAt int64             `json:"checked_at"`
}

// setIconSources — dasturlar ro'yxatidagi ikonka manbalari (kalit -> DisplayIcon).
func (c *Collector) setIconSources(src map[string]string) {
	c.mu.Lock()
	c.iconSrc = src
	c.mu.Unlock()
	select {
	case c.iconsNow <- struct{}{}:
	default:
	}
}

// acceptIcon — Helper yuborgan ikonka (foydalanuvchi profilidagi dastur). Ishonchsiz manba: tekshiramiz.
func (c *Collector) acceptIcon(ic *usage.Icon) {
	if ic == nil || !protocol.ValidIconKey(ic.Key) || len(ic.PNG) == 0 || len(ic.PNG) > protocol.MaxIconBytes ||
		!bytes.HasPrefix(ic.PNG, []byte("\x89PNG\r\n\x1a\n")) {
		return
	}
	sum := sha256.Sum256(ic.PNG)
	if hex.EncodeToString(sum[:]) != ic.SHA256 {
		return
	}
	c.mu.Lock()
	if c.helperIcons == nil {
		c.helperIcons = map[string]usage.Icon{}
	}
	if len(c.helperIcons) < maxHelperIcons {
		c.helperIcons[ic.Key] = *ic
	}
	c.mu.Unlock()
}

func (c *Collector) iconsLoop(ctx context.Context) {
	timer := time.NewTimer(firstIcons)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		case <-c.iconsNow:
			// dasturlar ro'yxati yangilandi — biroz kutib (helper ikonkalari ham yig'ilsin) ishlaymiz
			select {
			case <-ctx.Done():
				return
			case <-time.After(30 * time.Second):
			}
		}
		if err := c.syncIcons(ctx); err != nil {
			c.Log.Debug("ikonkalar yuborilmadi", "err", err)
		}
		timer.Reset(iconsInterval)
	}
}

func (c *Collector) syncIcons(ctx context.Context) error {
	statePath := filepath.Join(c.Paths.StateDir, "icons.json")
	st, _ := readJSON[iconState](statePath)
	if st.Sent == nil {
		st.Sent = map[string]string{}
	}
	if st.Failed == nil {
		st.Failed = map[string]int64{}
	}

	c.mu.Lock()
	src := c.iconSrc
	helper := c.helperIcons
	c.helperIcons = nil
	c.mu.Unlock()

	// 1. Yangi ikonkalar: Helper'dan kelganlar va dasturlar ro'yxatidagi manbalar
	fresh := map[string]protocol.IconData{} // xesh -> PNG
	var refs []protocol.IconRef
	add := func(key, sum string, png []byte) {
		if st.Sent[key] == sum {
			return
		}
		fresh[sum] = protocol.IconData{SHA256: sum, PNG: png}
		refs = append(refs, protocol.IconRef{Key: key, SHA256: sum})
	}
	for _, ic := range helper {
		add(ic.Key, ic.SHA256, ic.PNG)
	}
	now := time.Now().Unix()
	tried := 0
	for key, s := range src {
		if _, ok := st.Sent[key]; ok || tried >= iconsPerRound {
			continue
		}
		if t, ok := st.Failed[key]; ok && now-t < int64(iconsRetry/time.Second) {
			continue
		}
		tried++
		data, sum, err := icons.Extract(s, protocol.IconSize)
		if err != nil {
			st.Failed[key] = now
			continue
		}
		delete(st.Failed, key)
		add(key, sum, data)
	}

	// 2. Kunda bir marta — hamma ma'lum kalitlarni qayta tasdiqlaymiz
	full := now-st.CheckedAt > int64(iconsRecheck/time.Second)
	if full {
		for k, sum := range st.Sent {
			if _, isNew := fresh[sum]; !isNew {
				refs = append(refs, protocol.IconRef{Key: k, SHA256: sum})
			}
		}
	}
	if len(refs) == 0 {
		writeJSON(statePath, st)
		return nil
	}

	var resp protocol.IconCheckResponse
	if err := c.agentPost(ctx, "/api/agent/icons/check", protocol.IconCheckRequest{Items: refs}, &resp); err != nil {
		return err
	}
	missing := map[string]bool{}
	for _, m := range resp.Missing {
		missing[m] = true
	}
	var batch []protocol.IconData
	batchBytes := 0
	upload := func() error {
		if len(batch) == 0 {
			return nil
		}
		err := c.agentPost(ctx, "/api/agent/icons", protocol.IconUpload{Icons: batch}, nil)
		batch, batchBytes = batch[:0], 0
		return err
	}
	for sum := range missing {
		if d, ok := fresh[sum]; ok {
			if batchBytes+len(d.PNG) > iconsBatchSize {
				if err := upload(); err != nil {
					return err
				}
			}
			batch = append(batch, d)
			batchBytes += len(d.PNG)
			if len(batch) >= iconsBatch {
				if err := upload(); err != nil {
					return err
				}
			}
		}
	}
	if err := upload(); err != nil {
		return err
	}
	for _, r := range refs {
		if _, have := fresh[r.SHA256]; have || !missing[r.SHA256] {
			st.Sent[r.Key] = r.SHA256
		} else {
			delete(st.Sent, r.Key) // serverda yo'q va bizda bayt yo'q — keyingi safar qayta ajratiladi
		}
	}
	if full {
		st.CheckedAt = now
	}
	writeJSON(statePath, st)
	return nil
}

// agentPost — device token bilan JSON so'rov.
func (c *Collector) agentPost(ctx context.Context, path string, body, out any) error {
	token, err := c.secrets.Get(secret.DeviceToken)
	if err != nil {
		return err
	}
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.config().ServerURL+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+string(token))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("%s: HTTP %d", path, resp.StatusCode)
	}
	if out == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))
		return nil
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out)
}
