package protocol

import (
	"encoding/json"
	"fmt"
	"time"
)

// Event.Kind qiymatlari va ularning payload'lari.
const (
	KindPower        = "power"         // PowerPayload        — yoqildi / o'chdi / uxladi / uyg'ondi
	KindUptime       = "uptime"        // UptimePayload       — "yoniq edi" bo'lagi (<= 5 daqiqa)
	KindAppUsage     = "app_usage"     // AppUsagePayload     — qaysi dasturda qancha ishlandi
	KindTamper       = "tamper"        // TamperPayload       — Helper o'ldirildi, config buzildi ...
	KindAgentStatus  = "agent_status"  // AgentStatusPayload  — agent versiyasi, OS, hostname
	KindAgentLog     = "agent_log"     // AgentLogPayload     — agentdagi ERROR loglar
	KindUpdateStatus = "update_status" // UpdateStatusPayload — update o'rnatildi / rollback
)

// PowerPayload.Kind qiymatlari.
const (
	PowerBoot            = "boot"
	PowerShutdown        = "shutdown"
	PowerSleep           = "sleep"
	PowerWake            = "wake"
	PowerAgentStart      = "agent_start"
	PowerAgentStop       = "agent_stop"
	PowerUncleanShutdown = "unclean_shutdown" // tok o'chdi yoki "qotib" qoldi
)

type PowerPayload struct {
	Kind string `json:"kind"`
}

// MaxUptimeSlice — agent "yoniq edi" vaqtini 5 daqiqalik soat chegaralari bo'yicha kesadi.
const MaxUptimeSlice = 5 * time.Minute

type UptimePayload struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

type AppUsagePayload struct {
	App     string    `json:"app"`  // masalan: chrome.exe
	Path    string    `json:"path"` // to'liq yo'l (bo'lmasligi mumkin)
	Start   time.Time `json:"start"`
	End     time.Time `json:"end"`
	Seconds int       `json:"seconds"`
}

type TamperPayload struct {
	What   string `json:"what"` // helper_killed | guardian_down | config_restored | bad_command_signature ...
	Detail string `json:"detail"`
}

type AgentStatusPayload struct {
	AgentVersion string `json:"agent_version"`
	OSVersion    string `json:"os_version"`
	Hostname     string `json:"hostname"`
}

type AgentLogPayload struct {
	Level string         `json:"level"`
	Msg   string         `json:"msg"`
	Attrs map[string]any `json:"attrs,omitempty"`
}

// UpdateStatusPayload.Result qiymatlari.
const (
	UpdateInstalled  = "installed"
	UpdateRolledBack = "rolled_back"
	UpdateFailed     = "failed"
)

type UpdateStatusPayload struct {
	FromVersion string `json:"from_version"`
	ToVersion   string `json:"to_version"`
	Result      string `json:"result"`
	Reason      string `json:"reason"`
}

// NewEvent — payload'ni JSON qilib Event yaratadi (ID — yangi ULID).
func NewEvent(kind string, ts time.Time, payload any) (Event, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return Event{}, fmt.Errorf("%s payload: %w", kind, err)
	}
	return Event{Type: TypeEvent, EventID: NewULID(), Kind: kind, TS: ts.UTC(), Payload: raw}, nil
}

// ---------------------------------------------------------------- inventar

// Hardware komponent turlari.
const (
	HWCPU         = "cpu"
	HWMotherboard = "motherboard"
	HWRAM         = "ram"
	HWDisk        = "disk"
	HWGPU         = "gpu"
	HWNIC         = "nic"
)

// HWKinds — tekshirish tartibi (muhimroqlari oldin).
var HWKinds = []string{HWMotherboard, HWCPU, HWRAM, HWDisk, HWGPU, HWNIC}

// HWAlert.Change qiymatlari.
const (
	HWReplaced = "replaced"
	HWRemoved  = "removed"
	HWAdded    = "added"
)

// HardwareComponent — bitta hardware qismi (serial raqami bilan).
type HardwareComponent struct {
	Kind          string `json:"kind"`
	Serial        string `json:"serial"`
	Model         string `json:"model"`
	Vendor        string `json:"vendor"`
	Slot          string `json:"slot"`
	CapacityBytes uint64 `json:"capacity_bytes,omitempty"`
}

// Key — komponentni tanish kaliti. Serial bo'lmasa (ba'zi GPU/CPU) — model + slot.
// Agent (o'zgarishni aniqlash) va server (DB'dagi holat bilan solishtirish)
// AYNAN shu funksiyani ishlatadi.
func (c HardwareComponent) Key() string {
	if c.Serial != "" {
		return c.Kind + ":" + c.Serial
	}
	return c.Kind + ":" + c.Model + "|" + c.Slot
}

// ValidHWKind — ruxsat etilgan komponent turimi.
func ValidHWKind(kind string) bool {
	for _, k := range HWKinds {
		if k == kind {
			return true
		}
	}
	return false
}

// SoftwareItem — o'rnatilgan bitta dastur.
type SoftwareItem struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	Publisher   string `json:"publisher"`
	InstalledOn string `json:"installed_on"`
}

// SoftwareList — dasturlar ro'yxati va uning xeshi (o'zgarmagan bo'lsa server qayta yozmaydi).
type SoftwareList struct {
	Hash  string         `json:"hash"`
	Items []SoftwareItem `json:"items"`
}

// ---------------------------------------------------------------- buyruqlar

// CommandPayload.Cmd qiymatlari.
const (
	CmdUpdate          = "update"           // update'ni hozir tekshirish va o'rnatish
	CmdConfig          = "config"           // config'ning ruxsat etilgan qismini o'zgartirish
	CmdResendInventory = "resend_inventory" // inventarni qayta yuborish
)

// RemoteConfigKeys — `config` buyrug'i bilan masofadan o'zgartirish mumkin bo'lgan kalitlar.
// Server manzili, device_id kabi narsalarni masofadan o'zgartirib bo'lmaydi.
var RemoteConfigKeys = []string{"heartbeat_interval_sec", "log_level", "update_channel"}
