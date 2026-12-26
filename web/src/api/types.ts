// Server javoblarining turlari (Go server: internal/server/api/* bilan mos).

export type Level = "republic" | "region" | "district" | "school";
export type DeviceStatus = "online" | "offline" | "no_connection";
export type Condition = "working" | "broken";

/** Ruxsat kodlari (server: internal/server/auth/permissions.go). */
export type Permission =
  | "dashboard.view"
  | "analytics.view"
  | "map.view"
  | "devices.view"
  | "devices.software"
  | "alerts.view"
  | "events.view"
  | "updates.view"
  | "users.view"
  | "devices.edit"
  | "devices.command"
  | "devices.uninstall"
  | "alerts.resolve"
  | "org.manage"
  | "schools.location"
  | "users.manage"
  | "roles.manage"
  | "updates.manage";

export interface RoleRef {
  id: number;
  code: string | null; // tizim rollari: admin, republic, region, district, school
  name: string;
}

/** Tizimga kirgan foydalanuvchi: level — QAYERNI ko'radi, role va permissions — NIMA qila oladi. */
export interface User {
  id: number;
  username: string;
  full_name: string;
  level: Level;
  role: RoleRef;
  permissions: Permission[];
  region_id: number | null;
  district_id: number | null;
  school_id: number | null;
}

export interface PermissionInfo {
  code: Permission;
  group: string;
  label: string;
  description: string;
  republic_only: boolean;
  requires: Permission[] | null;
}

export interface Role {
  id: number;
  code: string | null;
  name: string;
  description: string;
  level: Level;
  permissions: Permission[];
  is_system: boolean;
  /** Butun tizim bo'yicha — faqat respublika darajasidagi foydalanuvchiga keladi */
  users_count: number | null;
  active_users_count: number | null;
  updated_at: string;
  can_assign: boolean;
  can_edit: boolean;
  perms_locked: boolean;
}

/** Admin paneldagi foydalanuvchilar ro'yxati qatori. */
export interface AdminUser {
  id: number;
  username: string;
  full_name: string;
  level: Level;
  role: RoleRef;
  region_id: number | null;
  district_id: number | null;
  school_id: number | null;
  region_name: string;
  district_name: string;
  school_name: string;
  is_active: boolean;
  created_at: string;
  last_login_at: string | null;
  is_self: boolean;
  can_manage: boolean;
}

export interface PathItem {
  level: Level;
  id: number | null;
  name: string;
}

export interface NodeInfo {
  level: Level;
  id: number | null;
  name: string;
  path: PathItem[];
}

export interface Metrics {
  total: number;
  online: number;
  offline: number;
  no_connection: number;
  broken: number;
  active: number;
  inactive: number;
  uptime_seconds: number;
  device_days: number;
  avg_uptime_seconds_per_day: number;
  alerts: number;
  percent: Record<"online" | "offline" | "no_connection" | "broken" | "active", number>;
}

export interface Summary {
  level: Level;
  id: number | null;
  totals: Metrics;
  child_level?: Level;
  children: (Metrics & { id: number; name: string })[];
}

export interface TopApp {
  app_name: string;
  seconds: number;
  devices: number;
}

export interface Alert {
  id: number;
  device_id?: string;
  hostname?: string;
  school_name?: string;
  category: "hardware" | "tamper" | "update";
  kind: string;
  details: Record<string, unknown>;
  occurred_at: string;
  resolved_at: string | null;
}

export interface AlertsReport {
  by_kind: { category: string; kind: string; n: number }[];
  latest: Alert[];
}

export interface AgentVersions {
  versions: { version: string; devices: number }[];
  update_results: { to_version: string; result: string; n: number }[];
  rollbacks: { device_id: string; hostname: string; from_version: string; to_version: string; reason: string; occurred_at: string }[];
}

export interface DeviceRow {
  id: string;
  hostname: string;
  os: "windows" | "linux" | "macos";
  os_version: string;
  agent_version: string | null;
  condition: Condition;
  status: DeviceStatus;
  /** Faqat kartochkada (GET /api/devices/{id}): holat sababi, masalan offline + sleep — uyqu rejimida */
  status_reason?: string;
  last_seen_at: string | null;
  school_name: string;
  // Kompyuterlar ro'yxatidagi qo'shimcha maydonlar (GET /api/devices). Bo'sh / null — ma'lumot yo'q.
  school_id?: number;
  district_name?: string;
  region_name?: string;
  latitude?: number | null;
  longitude?: number | null;
  cpu_vendor?: string;
  cpu_gen?: string;
  cpu_model?: string;
  gpu_model?: string;
  gpu_type?: string;
  ram_gb?: number | null;
  ram_type?: string;
  disk_type?: string;
  disk_gb?: number | null;
  has_camera?: boolean | null;
  /** Faol tarmoq kartasining ichki IP'si va MAC'i (agent yuboradi), server ko'rgan tashqi IP. null — aniqlanmagan. */
  local_ip?: string | null;
  public_ip?: string | null;
  mac?: string | null;
}

/** GET /api/devices/facets — filtr bo'limi va undagi qiymatlar (kompyuterlar soni bilan). */
export interface FacetValue {
  key: string;
  label: string;
  meta?: string;
  count: number;
}
export interface Facet {
  id: string;
  label: string;
  values: FacetValue[];
  more: number;
}

/** GET /api/devices/points — xarita: filtrga mos kompyuterlar maktab bo'yicha. */
export interface DevicePoint {
  school_id: number;
  name: string;
  lat: number;
  lon: number;
  total: number;
  online: number;
  no_connection: number;
  offline: number;
}
export interface DevicePoints {
  items: DevicePoint[];
  located: number;
  unlocated: number;
  truncated: boolean;
}

export interface Page<T> {
  items: T[];
  total: number;
  page: number;
  page_size: number;
}

export interface Device extends DeviceRow {
  school_id: number;
  district_id: number;
  region_id: number;
  district_name: string;
  region_name: string;
  status_changed_at: string | null;
  enrolled_at: string;
  uninstalled_at: string | null;
  /** SMBIOS tizim UUID'i (agent yuboradi). null — hali aniqlanmagan (eski agent). */
  machine_uuid: string | null;
  /** Serverga chiqadigan faol tarmoq kartasi: ichki IP, MAC va karta nomi */
  local_ip: string | null;
  mac: string | null;
  net_iface: string | null;
  /** Server ko'rgan tashqi (public) manzil — maktab internetining NAT manzili */
  public_ip: string | null;
  net_seen_at: string | null;
}

/** GET /api/devices/{id}/usage/sessions — bitta dastur sessiyasi (oynasi oldingi planda) */
export interface AppSession {
  start: string;
  end: string;
  app_name: string;
  duration_sec: number;
}

/** unknown — aloqa uzilgan va kompyuter hali qaytmagan: yoniqmi yoki o'chiqmi, noma'lum */
export type SegmentState = "on" | "on_no_connection" | "off" | "unknown";

export interface Segment {
  start: string;
  end: string;
  state: SegmentState;
  seconds: number;
}

export interface Timeline {
  segments: Segment[];
  totals: Record<SegmentState, number>;
  power_events: { time: string; kind: string }[];
  /** Server ko'rgan aloqa o'zgarishlari; reason: shutdown | sleep | agent_stop | disconnect | timeout ... */
  status_events: { time: string; status: DeviceStatus; reason: string }[];
}

export interface UptimeBucket {
  bucket: string;
  seconds: number;
}

export interface AppUsage {
  app_name: string;
  seconds: number;
}

export interface Software {
  name: string;
  version: string;
  publisher: string | null;
  installed_on: string | null;
  /** Agent 1.2+: hajmi (bayt), o'rnatilgan papka, kim uchun o'rnatilgan va ikonka kaliti */
  size_bytes?: number | null;
  location?: string;
  scope?: "" | "machine" | "user";
  icon_key?: string;
}

export type PeripheralKind =
  | "keyboard"
  | "mouse"
  | "storage"
  | "phone"
  | "camera"
  | "monitor"
  | "printer"
  | "audio"
  | "gamepad"
  | "scanner"
  | "reader"
  | "biometric"
  | "network"
  | "other";

export type PeripheralBus = "usb" | "bluetooth" | "internal" | "network" | "display" | "other";

/** Kompyuterga ulangan (yoki avval ulangan) tashqi qurilma */
export interface Peripheral {
  key: string;
  kind: PeripheralKind;
  name: string;
  vendor: string;
  serial: string;
  bus: PeripheralBus;
  /** "046D:C52B" (VID:PID) */
  usb_id: string;
  capacity_bytes: number | null;
  detail: string;
  connected: boolean;
  first_seen_at: string;
  last_connected_at: string;
  last_disconnected_at: string | null;
  connect_count: number;
}

export interface PeripheralEvent {
  time: string;
  key: string;
  kind: PeripheralKind;
  name: string;
  action: "connected" | "disconnected";
}

export interface PeripheralsData {
  /** false — agent eski (tashqi qurilmalarni yubormaydi) */
  supported: boolean;
  updated_at: string | null;
  items: Peripheral[];
  events: PeripheralEvent[];
}

export interface SoftwareChange {
  change: "installed" | "removed" | "updated";
  name: string;
  version: string;
  detected_at: string;
}

export interface Component {
  kind: string;
  serial: string;
  model: string;
  vendor: string;
  slot: string;
  /** RAM: "DDR4"; disk: "NVMe" | "SSD" | "HDD"; boshqalar — bo'sh */
  type: string;
  capacity_bytes: number | null;
  first_seen_at: string;
  last_seen_at: string;
  removed_at: string | null;
}

export interface Release {
  id: number;
  version: string;
  platform: string;
  channel: string;
  url: string;
  sha256: string;
  size_bytes: number;
  rollout_percent: number;
  region_ids: number[];
  district_ids: number[];
  is_paused: boolean;
  created_at: string;
  installed_devices: number;
}

/** /ws/dashboard orqali keladigan jonli xabarlar (server faqat foydalanuvchi doirasidagilarini yuboradi). */
interface LiveEventBase {
  device_id: string;
  ts: string;
  region_id: number;
  district_id: number;
  school_id: number;
}

/** Kompyuter holati o'zgardi. */
export interface StatusEvent extends LiveEventBase {
  type: "status";
  status: DeviceStatus;
  reason: string;
}

/** Yangi ogohlantirish (hardware o'zgarishi, tamper, update xatosi). */
export interface AlertEvent extends LiveEventBase {
  type: "alert";
  alert_id: number;
  category: Alert["category"];
  kind: string;
}

export type LiveEvent = StatusEvent | AlertEvent;

/** GET /api/stats/overview */
export interface Overview {
  generated_at: string;
  alive_ttl_seconds: number;
  coverage: { regions: number; regions_covered: number; districts: number; districts_covered: number; schools: number; schools_covered: number };
  agents: { latest: string; on_latest: number; total: number; versions: { version: string; devices: number }[] };
}

/** GET /api/stats/schools */
export interface SchoolStat {
  id: number;
  name: string;
  district_name: string;
  region_name: string;
  total: number;
  online: number;
  no_connection: number;
  offline: number;
  last_seen_at: string | null;
}
export interface SchoolStats {
  items: SchoolStat[];
  counts: { all: number; problem: number; offline: number };
}

/** GET /api/events — holat o'zgarishi, ogohlantirish yoki agent logi */
export interface EventItem {
  time: string;
  type: "status" | "alert" | "log";
  level: "info" | "warn" | "error";
  kind: string;
  category?: string;
  message?: string;
  alert_id?: number;
  device_id: string;
  hostname: string;
  school_id: number;
  school_name: string;
  district_name: string;
  region_name: string;
}

/** GET /api/stats/command — Boshqaruv markazi */
export interface CommandNode {
  id: number;
  name: string;
  schools: number;
  schools_covered: number;
  total: number;
  online: number;
  no_connection: number;
  offline: number;
  open_alerts: number;
  alerts_7d: number;
  alerts_prev_7d: number;
  active_today: number;
  /** kecha shu vaqtgacha yoqilganlar */
  active_yesterday: number;
}
export interface CommandCenter {
  generated_at: string;
  level: Level;
  child_level: Level | "";
  totals: CommandNode;
  children: CommandNode[];
  insights: { tone: "success" | "warning" | "error"; icon: string; title: string; text: string; link?: string }[];
  security: { score: number | null; checks: { key: string; label: string; hint: string; ok: number; total: number }[] };
  open_alerts: { category: string; kind: string; severity: AlertSeverity; alerts: number; devices: number }[];
  agent_latest: string;
}

/** GET /api/events/stats — Loglar: darajalar jami va vaqt gistogrammasi */
export interface EventBucket {
  time: string;
  info: number;
  warn: number;
  error: number;
}
export interface EventStats {
  since: string;
  until: string;
  step_seconds: number;
  totals: { info: number; warn: number; error: number; total: number };
  last_minute: number;
  buckets: EventBucket[];
}

/** Xavf darajasi (server ogohlantirish turidan aniqlaydi) */
export type AlertSeverity = "critical" | "high" | "medium" | "low";

/** GET /api/alerts — Xavflar ro'yxati */
export interface AlertItem {
  id: number;
  category: string;
  kind: string;
  severity: AlertSeverity;
  details: Record<string, unknown>;
  occurred_at: string;
  resolved_at: string | null;
  resolved_by: string | null;
  device_id: string;
  hostname: string;
  device_status: DeviceStatus;
  last_seen_at: string | null;
  school_id: number;
  school_name: string;
  district_name: string;
  region_name: string;
}
export interface AlertList {
  items: AlertItem[];
  next_cursor: string | null;
}

/** GET /api/alerts/summary — Xavflar xulosasi */
export interface AlertSummary {
  strip: { open: Record<AlertSeverity, number>; open_devices: number; new_24h: number; resolved_7d: number };
  severity_counts: Record<AlertSeverity, number>;
  by_kind: { category: string; kind: string; severity: AlertSeverity; alerts: number; devices: number }[];
  top_schools: { id: number; name: string; district: string; alerts: number; devices: number }[];
  child_level: "region" | "district" | "school" | null;
  by_child: { id: number; name: string; code?: string; alerts: number }[];
}

/** GET /api/stats/districts — doiradagi tumanlar (hozirgi holat) */
export interface DistrictStat {
  id: number;
  name: string;
  region_id: number;
  region_name: string;
  region_code: string;
  schools: number;
  /** koordinatasi kiritilgan maktablar */
  located: number;
  /** kamida bitta kompyuteri bor maktablar */
  schools_covered: number;
  devices: number;
  online: number;
  no_connection: number;
  offline: number;
  broken: number;
  open_alerts: number;
  alert_devices: number;
}
