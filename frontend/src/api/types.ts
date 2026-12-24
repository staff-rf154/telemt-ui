export type Role = 'admin' | 'viewer';

export interface User {
  id: string;
  username: string;
  role: Role;
  disabled: boolean;
  created_at: string;
  last_login_at?: string;
  last_ip?: string;
  totp_enabled: boolean;
}

export interface SessionInfo {
  id: string;
  ip?: string;
  user_agent?: string;
  created_at: string;
  last_seen_at?: string;
  expires_at: string;
  current: boolean;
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
  first_seen_at?: string;
  last_seen_at?: string;
  last_ip?: string;
  country_code?: string;
  country_name?: string;
  operator?: string;
  unique_ips: number;
  traffic_today: number;
  traffic_total: number;
  current_connections: number | null;
  active_unique_ips: number | null;
  active_ips?: string[];
}

export interface ClientListResponse {
  clients: Client[];
  total: number;
  page: number;
  page_size: number;
  clients_total: number;
  clients_enabled: number;
  traffic_total: number;
  traffic_today_total: number;
}

export interface ClientImportRow {
  row: number;
  username?: string;
  status: 'created' | 'updated' | 'failed';
  error?: string;
}

export interface ClientImportResponse {
  total: number;
  created: number;
  updated: number;
  failed: number;
  results: ClientImportRow[];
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
  id: number;
  ip?: string;
  active?: boolean;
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

export interface BackupFile {
  name: string;
  size: number;
  modified_at: string;
}

export interface BackupsResponse {
  schedule: BackupSchedule;
  status: BackupStatus;
  quota_reset: QuotaResetSchedule;
  files: BackupFile[];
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

export interface SponsorApplyResult {
  applied: number;
  assignments: number;
  global_applied: boolean;
  restart_required: boolean;
  warnings?: string[];
  errors?: string[];
}

export interface Sponsor {
  id: string;
  name: string;
  ad_tag: string;
  channel: string;
  enabled: boolean;
  created_at: string;
  updated_at: string;
  apply?: SponsorApplyResult;
}

export interface SponsorSettings {
  enabled: boolean;
  interval_secs: number;
  global_ad_tag: string;
  use_middle_proxy: boolean;
  apply_to_telemt: boolean;
  last_rotated_at?: string;
  updated_at: string;
  updated_by: string;
}

export interface SponsorSettingsResponse {
  settings: SponsorSettings;
  applied: boolean;
  restart_required: boolean;
  warnings?: string[];
}

export interface SponsorAssignment {
  client_id: string;
  username: string;
  sponsor_id: string;
  sponsor_name: string;
  ad_tag: string;
  assigned_at: string;
  until_at?: string;
}

export interface SponsorImpression {
  day: string;
  sponsor_id: string;
  sponsor_name: string;
  client_id: string;
  username: string;
  impressions: number;
  first_seen: string;
  last_seen: string;
}

export interface SponsorStat {
  sponsor_id: string;
  sponsor_name: string;
  today: number;
  all_time: number;
}

export interface SponsorStatsResponse {
  day: string;
  today: number;
  all_time: number;
  active_assignments: number;
  enabled_sponsors: number;
  per_sponsor: SponsorStat[];
}

export interface RotationResult {
  rotated: boolean;
  assignments: number;
  applied: number;
  warnings?: string[];
  errors?: string[];
  last_rotated_at: string;
}

export type TLSMode = 'selfsigned' | 'custom';

export interface TLSCertInfo {
  subject: string;
  issuer: string;
  dns_names: string[];
  ip_addresses: string[];
  not_before: string;
  not_after: string;
  fingerprint_sha256: string;
  self_signed: boolean;
  expired: boolean;
}

export interface TLSSettingsResponse {
  mode: TLSMode;
  cert_path: string;
  key_path: string;
  source: 'db' | 'env' | 'default';
  cert?: TLSCertInfo;
}

export interface TLSSettingsUpdateResponse {
  ok: boolean;
  restart_required: boolean;
  settings: TLSSettingsResponse;
}

export interface GeoIPDatabaseStatus {
  loaded: boolean;
  path: string;
  size: number;
  updated_at?: string;
  database_type?: string;
  source?: 'uploaded' | 'auto' | 'env' | 'bundled' | 'custom' | string;
}

export interface GeoIPUpdateStatus {
  enabled: boolean;
  interval_seconds: number;
  source: string;
  last_checked?: string;
  last_success?: string;
  last_error?: string;
  city_version?: string;
  asn_version?: string;
}

export interface GeoIPStatusResponse {
  available: boolean;
  build_time?: string;
  city: GeoIPDatabaseStatus;
  asn: GeoIPDatabaseStatus;
  update?: GeoIPUpdateStatus;
}

export interface GeoIPUploadResponse {
  ok: boolean;
  kind: 'city' | 'asn';
  database_type: string;
  enriched: number;
  settings: GeoIPStatusResponse;
  warning?: string;
}

export interface MapPoint {
  client_id: string;
  username: string;
  ip?: string;
  ip_hidden?: boolean;
  country_code?: string;
  country_name?: string;
  city?: string;
  asn?: number;
  operator?: string;
  latitude: number;
  longitude: number;
  first_seen: string;
  last_seen: string;
  active: boolean;
}

export interface MapClientOption {
  id: string;
  username: string;
  points: number;
}

export interface MapAddressResponse {
  address: string;
  street?: string;
  house?: string;
  city?: string;
  country?: string;
}

export interface MapPointsResponse {
  points: MapPoint[];
  clients: MapClientOption[];
  total: number;
  truncated: boolean;
  days: number;
  client_id?: string;
}
