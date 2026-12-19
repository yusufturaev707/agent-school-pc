// Package mqttc — EMQX broker bilan aloqa (MQTT over TLS / mTLS).
//
// Oqim:
//
//	bufer ──(QoS 1, batch)──> schools/.../{device_id}/events ──> server DB ga yozadi
//	      <──(ack {batch_id})── devices/{device_id}/ack          <── shundan keyin buferdan o'chiramiz
//
//	heartbeat (QoS 0, har 30–60s) ──> schools/.../{device_id}/heartbeat
//	Last Will: aloqa kutilmaganda uzilsa broker o'zi "no_connection" xabarini chiqaradi.
//
// Nega broker PUBACK'i yetarli emas? PUBACK — "broker oldi" degani, "DB'ga
// yozildi" emas. Worker tushib qolsa, hodisa yo'qolardi. Shuning uchun
// buferdan faqat server (worker) ack'idan keyin o'chiriladi.
package mqttc

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"log/slog"
	"os"
	"sync"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"

	"schoolagent/internal/buffer"
	"schoolagent/internal/events"
)

const (
	batchMaxEvents = 200
	batchMaxBytes  = 256 * 1024
	maxInflight    = 4
	ackTimeout     = 60 * time.Second
)

type Options struct {
	BrokerURL   string // ssl://mqtt.example.uz:8883 (dev: tcp://localhost:1883)
	DeviceID    string
	TopicPrefix string // schools/{region}/{district}/{school}/{device_id}
	TLS         *tls.Config
	Version     string

	Buffer            *buffer.Store
	HeartbeatInterval func() time.Duration // config masofadan o'zgarishi mumkin
	HealthFile        string               // Guardian update health-check uchun
	OnCommand         func(payload []byte) // devices/{id}/cmd xabarlari (imzoni chaqiruvchi tekshiradi)
	IsShutdown        func() bool          // to'xtashda: kompyuter o'chyaptimi yoki faqat agent?
	Log               *slog.Logger
}

type Client struct {
	opts Options
	mq   mqtt.Client

	mu  sync.Mutex
	sid string // joriy ulanish (sessiya) ID'si — eskirgan Last Will'ni farqlash uchun

	acks      chan string
	connected chan struct{}
}

func New(opts Options) *Client {
	return &Client{opts: opts, acks: make(chan string, 64), connected: make(chan struct{}, 1)}
}

func (c *Client) statusTopic() string    { return c.opts.TopicPrefix + "/status" }
func (c *Client) eventsTopic() string    { return c.opts.TopicPrefix + "/events" }
func (c *Client) heartbeatTopic() string { return c.opts.TopicPrefix + "/heartbeat" }
func (c *Client) ackTopic() string       { return "devices/" + c.opts.DeviceID + "/ack" }
func (c *Client) cmdTopic() string       { return "devices/" + c.opts.DeviceID + "/cmd" }

func (c *Client) sessionID() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sid
}

func (c *Client) statusPayload(status, reason string) []byte {
	b, _ := json.Marshal(map[string]string{"status": status, "reason": reason, "sid": c.sessionID()})
	return b
}

func (c *Client) newSession(o *mqtt.ClientOptions) {
	c.mu.Lock()
	c.sid = events.NewID()[:8]
	c.mu.Unlock()
	o.SetBinaryWill(c.statusTopic(), c.statusPayload("no_connection", "lwt"), 1, false)
}

func (c *Client) options() *mqtt.ClientOptions {
	o := mqtt.NewClientOptions().
		AddBroker(c.opts.BrokerURL).
		SetClientID(c.opts.DeviceID). // mTLS'da broker CN'dan oladi; dev (tcp) uchun ham shu
		SetUsername(c.opts.DeviceID).
		SetTLSConfig(c.opts.TLS).
		SetKeepAlive(30 * time.Second).
		SetCleanSession(false). // offline paytda kelgan ack/cmd broker'da kutib turadi
		SetOrderMatters(false).
		SetAutoReconnect(true).
		SetConnectRetry(true).
		SetConnectRetryInterval(10 * time.Second).
		SetMaxReconnectInterval(2 * time.Minute)
	c.newSession(o)

	// Har qayta ulanishda yangi sessiya ID va unga mos Last Will
	o.SetReconnectingHandler(func(_ mqtt.Client, o *mqtt.ClientOptions) { c.newSession(o) })

	o.SetOnConnectHandler(func(cl mqtt.Client) {
		c.opts.Log.Info("MQTT ulandi", "broker", c.opts.BrokerURL)
		cl.Subscribe(c.ackTopic(), 1, c.onAck)
		cl.Subscribe(c.cmdTopic(), 1, func(_ mqtt.Client, m mqtt.Message) {
			if c.opts.OnCommand != nil {
				c.opts.OnCommand(m.Payload())
			}
		})
		cl.Publish(c.statusTopic(), 1, false, c.statusPayload("online", "connect"))
		select {
		case c.connected <- struct{}{}:
		default:
		}
	})
	o.SetConnectionLostHandler(func(_ mqtt.Client, err error) {
		c.opts.Log.Warn("MQTT aloqa uzildi", "err", err)
	})
	return o
}

func (c *Client) onAck(_ mqtt.Client, m mqtt.Message) {
	var ack struct {
		BatchID string `json:"batch_id"`
	}
	if json.Unmarshal(m.Payload(), &ack) == nil && ack.BatchID != "" {
		select {
		case c.acks <- ack.BatchID:
		default:
		}
	}
}

type inflightBatch struct {
	keys   []uint64
	sentAt time.Time
}

// Run — ctx bekor qilinguncha ishlaydi: ulanish, bufer -> server, heartbeat.
func (c *Client) Run(ctx context.Context) error {
	c.mq = mqtt.NewClient(c.options())
	c.mq.Connect() // ConnectRetry=true: fon rejimida ulanishga urinib turadi

	var cursor uint64 // buferdagi oxirgi yuborilgan kalit
	inflight := map[string]inflightBatch{}
	resetInflight := func() {
		inflight = map[string]inflightBatch{}
		cursor = 0 // tasdiqlanmagan hamma narsa qayta yuboriladi (server dublikatni tashlaydi)
	}

	interval := c.opts.HeartbeatInterval()
	heartbeat := time.NewTicker(interval)
	defer heartbeat.Stop()
	housekeeping := time.NewTicker(5 * time.Second)
	defer housekeeping.Stop()

	for {
		// Imkon boricha batch yuboramiz (inflight limitigacha)
		for c.mq.IsConnectionOpen() && len(inflight) < maxInflight {
			id, keys, last := c.sendBatch(cursor)
			if id == "" {
				break
			}
			inflight[id] = inflightBatch{keys: keys, sentAt: time.Now()}
			cursor = last
		}

		select {
		case <-ctx.Done():
			c.shutdown()
			return nil

		case <-c.opts.Buffer.Notify():

		case <-c.connected:
			resetInflight()
			c.sendHeartbeat()

		case id := <-c.acks:
			if b, ok := inflight[id]; ok {
				if err := c.opts.Buffer.Delete(b.keys); err != nil {
					c.opts.Log.Warn("buferdan o'chirib bo'lmadi", "err", err)
				}
				delete(inflight, id)
			}

		case <-housekeeping.C:
			for _, b := range inflight {
				if time.Since(b.sentAt) > ackTimeout {
					c.opts.Log.Warn("ack kelmadi — tasdiqlanmagan hodisalar qayta yuboriladi")
					resetInflight()
					break
				}
			}
			if next := c.opts.HeartbeatInterval(); next != interval { // masofadan o'zgartirilgan
				interval = next
				heartbeat.Reset(interval)
			}

		case <-heartbeat.C:
			c.sendHeartbeat()
		}
	}
}

// sendBatch — buferdan keyingi hodisalarni bitta xabar qilib yuboradi.
func (c *Client) sendBatch(after uint64) (batchID string, keys []uint64, lastKey uint64) {
	recs, err := c.opts.Buffer.ReadAfter(after, batchMaxEvents, batchMaxBytes)
	if err != nil || len(recs) == 0 {
		return "", nil, after
	}
	raw := make([]json.RawMessage, len(recs))
	for i, r := range recs {
		raw[i] = r.Payload
		keys = append(keys, r.Key)
	}
	batchID = events.NewID()
	payload, _ := json.Marshal(map[string]any{"batch_id": batchID, "events": raw})

	tok := c.mq.Publish(c.eventsTopic(), 1, false, payload)
	if !tok.WaitTimeout(15*time.Second) || tok.Error() != nil {
		c.opts.Log.Warn("batch yuborilmadi", "err", tok.Error())
		return "", nil, after
	}
	return batchID, keys, recs[len(recs)-1].Key
}

func (c *Client) sendHeartbeat() {
	if !c.mq.IsConnectionOpen() {
		return
	}
	payload, _ := json.Marshal(map[string]any{"ts": time.Now().Unix(), "v": c.opts.Version, "sid": c.sessionID()})
	tok := c.mq.Publish(c.heartbeatTopic(), 0, false, payload)
	if tok.WaitTimeout(10*time.Second) && tok.Error() == nil {
		c.writeHealth()
	}
}

// writeHealth — Guardian yangi versiya "sog'lom" ekanini shu fayldan biladi.
func (c *Client) writeHealth() {
	if c.opts.HealthFile == "" {
		return
	}
	data, _ := json.Marshal(map[string]any{"version": c.opts.Version, "last_ok": time.Now().UTC()})
	_ = os.WriteFile(c.opts.HealthFile, data, 0o640)
}

// shutdown — toza yopish: holatni e'lon qilamiz (Last Will ishlamasligi uchun) va uzilamiz.
func (c *Client) shutdown() {
	if c.mq.IsConnectionOpen() {
		status, reason := "no_connection", "agent_stop"
		if c.opts.IsShutdown != nil && c.opts.IsShutdown() {
			status, reason = "offline", "shutdown" // kompyuter o'chyapti — "o'chiq" holati
		}
		c.mq.Publish(c.statusTopic(), 1, false, c.statusPayload(status, reason)).WaitTimeout(2 * time.Second)
	}
	c.mq.Disconnect(500)
}
