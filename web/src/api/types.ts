export type Envelope<T> = {
  meta: { from: number; to: number; source: string; step: number };
  data: T;
};

export type Summary = {
  logs: number;
  sessions: number;
  sent_bytes: number;
  rcvd_bytes: number;
  blocked: number;
  threats: number; // saldırı ve politika engeli birlikte
  attacks: number;
  eps: number;
};

export type SeriesPoint = {
  t: number;
  key: string;
  logs: number;
  sessions: number;
  sent_bytes: number;
  rcvd_bytes: number;
};

export type TopRow = {
  key: string;
  logs: number;
  sessions: number;
  sent_bytes: number;
  rcvd_bytes: number;
};

export type ThreatRow = { key: string; logs: number };

export type Device = {
  devid: string;
  devname: string;
  source_ip: string;
  transport: string;
  first_seen: number;
  last_seen: number;
  logs_24h: number;
  bytes_24h: number;
  eps_1h: number;
  note: string;
  status: "active" | "blocked";
  origin: "auto" | "manual";
  key_type: "devid" | "ip";
  vendor?: string; // fortinet | paloalto; log göndermemiş kayıtta boş
};

export type UnknownSender = {
  source_ip: string;
  devid: string;
  devname: string;
  count: number;
  first_seen: number;
  last_seen: number;
  sample: string;
};

export type TableInfo = {
  name: string;
  rows: number;
  compressed: number;
  uncompressed: number;
  on_disk: number;
};

export type Counters = {
  received: number;
  parsed: number;
  parse_errors: number;
  truncated: number;
  written: number;
  spooled: number;
  spool_replayed: number;
  dropped: number;
  udp_kernel_drops: number;
};

export type SystemInfo = {
  disk_total: number;
  disk_free: number;
  tables: TableInfo[];
  ratio: number;
  oldest_log: number;
  daily_growth: number;
  days_left: number;
  collector_last: number;
  collector_alive: boolean;
  last_1h: Counters;
  last_24h: Counters;
  disk_cap: number;
  filtered_1h: number;
  filtered_24h: number;
  rejected_1h: number;
  rejected_24h: number;
  geoip_version?: string;
};

export type LogRow = Record<string, unknown>;

export type LogCount = { total: number | null };

export type LogPage = { rows: LogRow[]; next: string };

export type SettingKind = "int" | "bool" | "enum" | "rules";
export type SettingDef = {
  key: string;
  module: string;
  label: string;
  help: string;
  kind: SettingKind;
  default: unknown;
  advanced: boolean;
  enum: { value: string; label: string }[];
  min: number | null;
  max: number | null;
  unit: string;
};
export type SettingsSchema = { defs: SettingDef[]; presets: Record<string, Record<string, unknown>> };
export type SettingsState = { values: Record<string, unknown>; applied: Record<string, string> };
export type Rule = { type: string; subtype: string; action: string };

export type Role = "yonetici" | "izleyici";
export type Me = { username: string; role: Role; totp_enabled?: boolean };
export type UserRow = {
  username: string;
  role: Role;
  disabled: boolean;
  created_at: number;
  last_login: number;
  totp_enabled?: boolean;
};

// Oturum: zaman damgaları unix milisaniye (sayı); token hiç açığa çıkmaz (id = özetin ilk 16 hex karakteri).
export type SessionRow = { id: string; created_at: number; last_seen: number; ip: string; user_agent: string; current: boolean };
export type AdminSessionRow = SessionRow & { username: string };

export type UpdateCommit = { hash: string; date: string | null; subject: string };
export type UpdateJobName = "check" | "update" | "backup";
export type UpdateJobRecord = {
  id: string;
  job: UpdateJobName;
  ok: boolean;
  started: string | null;
  finished: string | null;
  requested_by: string;
  prev: string;
  new: string;
  error: string;
};
export type UpdateStatus = {
  current: UpdateCommit;
  remote: UpdateCommit;
  behind: number;
  commits: UpdateCommit[] | null;
  last_check: { at: string | null; ok: boolean; error: string };
  running: { job: UpdateJobName; id: string; started: string | null; requested_by: string } | null;
  last_jobs: UpdateJobRecord[] | null;
};
export type BackupRow = { name: string; size: number; created: string };

export type ArchiveRow = { id: string; day: string; bytes: number; created_at: string; restored: boolean; keep_until: string | null };

export type StorageGroupKey = "logs" | "rollups" | "geo" | "archive" | "system" | "other";
export type StorageInfo = {
  groups: { key: StorageGroupKey; bytes: number }[];
  logs: { rows: number; compressed: number; uncompressed: number; ratio: number; bytes_per_log: number; oldest: string | null; newest: string | null };
  rate: { days: number; logs_per_day: number; bytes_per_day: number };
  disk: { free: number; total: number; cap: number };
  estimate: { raw_days_fit: number | null; logs_fit: number | null; archive_bytes_per_day: number | null };
  archive_failures_24h: number;
};

export type TypeCount = { type: string; subtype: string; count: number };

export type IpInfo = {
  ip: string;
  host?: string; // dizinden (AD/DNS) bilgisayar adı
  scope: "public" | "private" | "reserved";
  country_code: string;
  asn: number;
  org: string;
  city: string;
  region: string;
  fgt_country: string;
  seen: {
    first: number | null;
    last: number | null;
    count: number;
    as_src: number;
    as_dst: number;
    sent_bytes: number;
    rcvd_bytes: number;
    allowed: number;
    blocked: number;
  };
  top_ports: { port: number; count: number }[];
  top_peers: { ip: string; count: number }[];
  threats: number;
  geo: { loaded: boolean; version: string };
  intel?: string[]; // adresin bulunduğu tehdit listeleri
};

export type GeoSet = { version: string; loaded_at: string | null; rows: number; size: number };
export type GeoipStatus = {
  sets: { country: GeoSet; asn: GeoSet; city: GeoSet };
  last_check: string | null;
  last_error: string;
  running: boolean;
  auto_update: boolean;
};

export type SavedSearch = { id: string; name: string; query: string; created_at?: string };
export type SearchRule = {
  id: string;
  name: string;
  query: string;
  window_min: number;
  threshold: number;
  enabled: boolean;
};
