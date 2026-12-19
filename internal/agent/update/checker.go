package update

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/version"
)

const (
	checkInterval  = 6 * time.Hour
	maxStartJitter = 30 * time.Minute
	maxDownloadJit = 15 * time.Minute // hamma kompyuter bir vaqtda yuklamasin
	bytesPerSecond = 512 * 1024       // maktab internetini bo'g'ib qo'ymaslik uchun
)

// Checker — Collector tomoni.
type Checker struct {
	ServerURL  func() string
	Channel    func() string
	Token      string
	StagingDir string
	HTTP       *http.Client
	Log        *slog.Logger
	// ApplyUpdate — Guardian'ga "apply_update" buyrug'ini yuboradi.
	ApplyUpdate func(ctx context.Context, version string) error

	trigger chan struct{}
}

// NewChecker — Checker'ni ichki kanali bilan birga yaratadi.
func NewChecker(c Checker) *Checker {
	c.trigger = make(chan struct{}, 1)
	return &c
}

// Trigger — serverdan "check_update" buyrug'i kelganda darhol tekshirish.
func (c *Checker) Trigger() {
	select {
	case c.trigger <- struct{}{}:
	default:
	}
}

func (c *Checker) Run(ctx context.Context) {
	pub, err := ReleaseKey()
	if err != nil {
		c.Log.Warn("auto-update o'chiq", "reason", err)
		return
	}
	timer := time.NewTimer(jitter(maxStartJitter))
	defer timer.Stop()

	for {
		forced := false
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		case <-c.trigger:
			forced = true
		}
		if err := c.checkOnce(ctx, pub, forced); err != nil && ctx.Err() == nil {
			c.Log.Error("update tekshiruvi muvaffaqiyatsiz", "err", err)
		}
		timer.Reset(checkInterval + jitter(time.Hour))
	}
}

func (c *Checker) checkOnce(ctx context.Context, pub ed25519.PublicKey, forced bool) error {
	m, err := c.fetchManifest(ctx)
	if err != nil || m == nil {
		return err
	}
	if err := m.Verify(pub); err != nil {
		return fmt.Errorf("manifest tekshiruvdan o'tmadi: %w", err)
	}
	if !Newer(m.Version, version.Version) {
		return nil
	}
	c.Log.Info("yangi versiya topildi", "version", m.Version)

	if !forced {
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(jitter(maxDownloadJit)):
		}
	}
	if err := c.download(ctx, *m); err != nil {
		return err
	}
	return c.ApplyUpdate(ctx, m.Version)
}

func (c *Checker) fetchManifest(ctx context.Context) (*Manifest, error) {
	q := url.Values{"platform": {version.Platform()}, "channel": {c.Channel()}}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, c.ServerURL()+"/api/agent/update-manifest?"+q.Encode(), nil)
	req.Header.Set("Authorization", "Bearer "+c.Token)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNoContent:
		return nil, nil // yangilanish yo'q
	case http.StatusOK:
		var m Manifest
		if err := json.NewDecoder(io.LimitReader(resp.Body, 64*1024)).Decode(&m); err != nil {
			return nil, err
		}
		return &m, nil
	default:
		return nil, fmt.Errorf("manifest: HTTP %d", resp.StatusCode)
	}
}

// download — faylni staging'ga yuklaydi va xeshini tekshiradi.
// Natija: staging/agent-{v}.bin va staging/agent-{v}.json (manifest).
func (c *Checker) download(ctx context.Context, m Manifest) error {
	if err := os.MkdirAll(c.StagingDir, 0o750); err != nil {
		return err
	}
	binPath := filepath.Join(c.StagingDir, "agent-"+m.Version+".bin")
	part := binPath + ".part"

	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, m.URL, nil)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("yuklab olish: HTTP %d", resp.StatusCode)
	}

	f, err := os.Create(part)
	if err != nil {
		return err
	}
	h := sha256.New()
	limit := m.SizeBytes + 1
	_, err = io.Copy(io.MultiWriter(f, h), &throttled{ctx: ctx, r: io.LimitReader(resp.Body, limit), bps: bytesPerSecond})
	closeErr := f.Close()
	if err = errors.Join(err, closeErr); err != nil {
		os.Remove(part)
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != m.SHA256 {
		os.Remove(part)
		return fmt.Errorf("SHA-256 mos emas: %s", got)
	}
	if err := os.Rename(part, binPath); err != nil {
		return err
	}
	meta, _ := json.Marshal(m)
	return os.WriteFile(filepath.Join(c.StagingDir, "agent-"+m.Version+".json"), meta, 0o640)
}

// throttled — o'qish tezligini cheklaydi (oddiy "token bucket" o'rniga sekundlik kvota).
type throttled struct {
	ctx      context.Context
	r        io.Reader
	bps      int
	windowAt time.Time
	used     int
}

func (t *throttled) Read(p []byte) (int, error) {
	if t.ctx.Err() != nil {
		return 0, t.ctx.Err()
	}
	now := time.Now()
	if now.Sub(t.windowAt) >= time.Second {
		t.windowAt, t.used = now, 0
	}
	if t.used >= t.bps {
		time.Sleep(time.Second - now.Sub(t.windowAt))
		t.windowAt, t.used = time.Now(), 0
	}
	if room := t.bps - t.used; len(p) > room {
		p = p[:room]
	}
	n, err := t.r.Read(p)
	t.used += n
	return n, err
}

func jitter(max time.Duration) time.Duration {
	return time.Duration(rand.Int64N(int64(max)))
}
