export type Role = 'admin' | 'viewer';

export interface User {
  id: string;
  username: string;
  role: Role;
  disabled: boolean;
  created_at: string;
  last_login_at?: string;
  totp_enabled: boolean;
}

export interface AuthStatus {
  setup_required: boolean;
  authenticated: boolean;
  user?: User;
  csrf_token?: string;
}

export interface MeResponse {
  user: User;
  csrf_token: string;
  onboarding_required: boolean;
  totp_enabled: boolean;
  viewer_show_ip: boolean;
  telemt_configured: boolean;
}

export interface ApiErrorPayload {
  error?: string;
  code?: string;
  fields?: Record<string, string>;
  restart_required?: boolean;
  paths?: string[];
  dangerous_required?: boolean;
}

export interface ClientLimits {
  max_tcp_conns: number | null;
  max_unique_ips: number | null;
  data_quota_bytes: number | null;
  rate_limit_up_bps: number | null;
  rate_limit_down_bps: number | null;
}

export interface ClientQuota {
  period_start?: string;
  used_bytes: number;
}

export interface Client {
  id: string;
  username: string;
  enabled: boolean;
  ad_tag?: string;
  expires_at?: string;
  note?: string;
  created_at: string;
  updated_at: string;
  secret_set: boolean;
  limits: ClientLimits;
  trusted?: string[];
  quota: ClientQuota;
  last_seen_at?: string;
  last_ip?: string;
  country_code?: string;
  country_name?: string;
  operator?: string;
  unique_ips: number;
}

export interface ClientListResponse {
  clients: Client[];
  total: number;
  page: number;
  page_size: number;
}

export interface ClientBody {
  username?: string;
  secret?: string;
  enabled?: boolean;
  ad_tag?: string;
  expires_at?: string;
  note?: string;
  limits?: ClientLimits;
  trusted?: string[];
}

export interface ClientIP {
  ip?: string;
  country_code: string;
  country_name: string;
  asn: number;
  operator: string;
  latitude?: number;
  longitude?: number;
  first_seen: string;
  last_seen: string;
}

export interface ClientIPsResponse {
  ips: ClientIP[];
  page: number;
  page_size: number;
}

export interface TrafficDaily {
  Day: string;
  ClientID: string;
  BytesIn: number;
  BytesOut: number;
  Connections: number;
}

export interface TrafficTotals {
  ClientID: string;
  BytesIn: number;
  BytesOut: number;
  UpdatedAt: string;
}

export interface ClientTrafficResponse {
  totals: TrafficTotals;
  daily: TrafficDaily[] | null;
}

export interface AuditEvent {
  ID: number;
  TS: number;
  ActorID: string;
  ActorUsername: string;
  ActorIP: string;
  ActorCountry: string;
  Action: string;
  Target: string;
  Details: string;
}

export interface AuditResponse {
  events: AuditEvent[] | null;
  total: number;
  page: number;
  page_size: number;
}

export interface TelemtCapabilities {
  api_version: string;
  schema_version: number;
  software_version: string;
  config_schema: string;
  read_only: boolean;
  operations: Array<{
    id: string;
    method: string;
    path: string;
    supported: boolean;
    enabled: boolean;
    available: boolean;
  }>;
}

export interface TelemtStatus {
  api_url: string;
  token_set: boolean;
  connected: boolean;
  version?: string;
  error?: string;
  capabilities?: TelemtCapabilities;
}

export interface SystemInfo {
  version: string;
  target_arch: string;
  target_os: string;
  config_path: string;
  config_hash: string;
  config_reload_count: number;
  process_started_at_epoch_secs: number;
  uptime_seconds: number;
}

export interface ContainerState {
  Status: string;
  Running: boolean;
  Restarting: boolean;
  StartedAt: string;
}

export interface TelemtStatusResponse {
  telemt: TelemtStatus;
  system?: SystemInfo;
  container?: ContainerState;
  container_error?: string;
}

export interface LinkSettings {
  Host: string;
  Port: number;
  Source: string;
}

export interface LinkSettingsResponse {
  ui: LinkSettings;
  env: LinkSettings;
  telemt: LinkSettings;
  effective: LinkSettings;
  preview?: string;
}

export interface ConfigParam {
  key: string;
  label_ru: string;
  description_ru: string;
  group_ru: string;
  type: string;
  unit?: string;
  value: unknown;
  default: unknown;
  min?: number;
  max?: number;
  step?: number;
  enum?: string[];
  advanced: boolean;
  requires_restart: boolean;
  dangerous: boolean;
  deprecated: boolean;
  editable: boolean;
  dynamic: boolean;
  depends_on?: string[];
  sensitivity: string;
  source: string;
}

export interface ConfigGroup {
  id: string;
  label: string;
  params: ConfigParam[];
}

export interface ConfigResponse {
  revision?: string;
  source: string;
  groups: ConfigGroup[];
  warnings?: string[];
}

export interface ConfigHistoryEntry {
  ID: number;
  TS: string;
  Actor: string;
  ChangesJSON: string;
  Applied: boolean;
  RestartRequired: boolean;
}

export interface ConfigHistoryResponse {
  history: ConfigHistoryEntry[] | null;
  page: number;
  page_size: number;
}

export interface ConfigApplyResult {
  applied: boolean;
  restart_required: boolean;
  revision?: string;
  changed_paths?: string[];
  warnings?: string[];
  history_id?: number;
}

export interface CountryCount {
  CountryCode: string;
  CountryName: string;
  Count: number;
}

export interface CollectorStatus {
  running: boolean;
  last_success_at?: string;
  last_error_at?: string;
  last_error?: string;
}

export interface TelemetrySummary {
  clients_total: number;
  clients_enabled: number;
  countries: number;
  foreign_clients: number;
  new_countries_24h: number;
  risk_events: number;
  traffic_in: number;
  traffic_out: number;
  traffic_total: number;
  telemt: TelemtStatus;
  collector?: CollectorStatus;
}

export interface TelemetrySeriesPoint {
  day: string;
  bytes_in: number;
  bytes_out: number;
  connections: number;
}

export interface MapPoint {
  client_id: string;
  username: string;
  ip?: string;
  country_code: string;
  country_name: string;
  operator: string;
  latitude?: number;
  longitude?: number;
  last_seen: string;
}

export interface RiskThreshold {
  ID: string;
  Name: string;
  Value: number;
  UpdatedAt: string;
}

export interface RiskEvent {
  id: number;
  ts: string;
  client_id: string;
  severity: string;
  reason: string;
  country_code: string;
  details: string;
  ip?: string;
}

export interface WebhookEndpoint {
  id: string;
  url: string;
  enabled: boolean;
  events: string[];
  secret_set: boolean;
  created_at: string;
  updated_at: string;
}

export interface WebhookLog {
  ID: number;
  TS: string;
  URL: string;
  Status: string;
  HTTPStatus: number;
  Error: string;
  DurationMS: number;
}

export interface BackupSchedule {
  Enabled: boolean;
  IntervalSecs: number;
  Keep: number;
  UpdatedAt: string;
}

export interface BackupStatus {
  LastStartedAt?: string;
  LastFinishedAt?: string;
  LastStatus: string;
  LastPath: string;
  LastError: string;
  NextRunAt?: string;
}

export interface QuotaResetSchedule {
  Enabled: boolean;
  IntervalSecs: number;
  UpdatedAt: string;
}

export interface BackupsResponse {
  schedule: BackupSchedule;
  status: BackupStatus;
  quota_reset: QuotaResetSchedule;
}

export interface TelemtUser {
  username: string;
  enabled: boolean;
  in_runtime: boolean;
  max_tcp_conns: number | null;
  max_unique_ips: number | null;
  expiration_rfc3339: string;
  data_quota_bytes: number | null;
  rate_limit_up_bps: number | null;
  rate_limit_down_bps: number | null;
  current_connections: number;
  active_unique_ips: number;
  total_octets: number;
  active_ips?: string[];
  recent_ips?: string[];
}

export interface TOTPSetupResponse {
  secret: string;
  otpauth_url: string;
  recovery_codes: string[];
}
