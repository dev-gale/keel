export interface User {
  id: number;
  username: string;
  nickname: string;
  email: string;
  phone: string;
  avatar: string;
  org_id?: number | null;
  org_name?: string;
  status: 'enabled' | 'disabled';
  role_ids: number[];
  role_names: string[];
  position_ids: number[];
  position_names: string[];
  created_at: string;
}

export interface Role {
  id: number;
  code: string;
  name: string;
  data_scope: 'all' | 'custom_org' | 'org' | 'org_children' | 'self';
  org_ids?: number[];
  status: 'enabled' | 'disabled';
  user_count: number;
  menu_ids?: number[];
  created_at: string;
}

export interface Menu {
  id: number;
  parent_id?: number | null;
  type: 'directory' | 'menu' | 'button';
  code: string;
  name: string;
  path: string;
  component: string;
  perm_code: string;
  icon: string;
  sort: number;
  visible: boolean;
  status: 'enabled' | 'disabled';
  api_ids: number[];
  children?: Menu[];
}

export interface API {
  id: number;
  method: string;
  path: string;
  name: string;
  group_name: string;
  status: 'enabled' | 'disabled';
}

export interface Org {
  id: number;
  parent_id?: number | null;
  name: string;
  code: string;
  sort: number;
  status: 'enabled' | 'disabled';
  children?: Org[];
}

export interface Position {
  id: number;
  code: string;
  name: string;
  sort: number;
  status: 'enabled' | 'disabled';
}

export interface DictType {
  id: number;
  code: string;
  name: string;
  status: 'enabled' | 'disabled';
  created_at: string;
  updated_at: string;
}

export interface DictItem {
  id: number;
  dict_type_id: number;
  label: string;
  value: string;
  color: string;
  sort: number;
  status: 'enabled' | 'disabled';
}

export interface FileRecord {
  id: number;
  provider: string;
  bucket: string;
  object_key: string;
  original_name: string;
  extension: string;
  mime: string;
  size_bytes: number;
  sha256: string;
  file_type: string;
  source: string;
  biz_type: string;
  biz_id: string;
  uploader_id: number;
  status: string;
  scan_status: 'pending_scan' | 'scanning' | 'clean' | 'infected' | 'failed';
  scan_engine: string;
  scan_signature_version: string;
  scanned_at?: string | null;
  scan_duration_ms: number;
  scan_result: string;
  scan_error: string;
  scan_attempts: number;
  created_at: string;
}

export interface Job {
  id: number;
  name: string;
  job_type: 'go' | 'http';
  target_key: string;
  params_json: string;
  cron_expr: string;
  timeout_seconds: number;
  next_run_at?: string | null;
  status: 'enabled' | 'disabled';
  created_at: string;
}

export interface JobRun {
  id: number;
  job_id: number;
  job_name: string;
  trigger_type: string;
  scheduled_at?: string | null;
  started_at: string;
  finished_at?: string | null;
  status: string;
  duration_ms: number;
  error_message: string;
  request_id: string;
}

export interface OperationLog {
  id: number;
  user_id: number;
  username: string;
  module: string;
  action: string;
  target_type: string;
  target_id: string;
  detail_json: string;
  result?: string;
  status_code?: number;
  request_id: string;
  ip: string;
  created_at: string;
}

export interface LoginLog {
  id: number;
  username: string;
  success: boolean;
  reason_code: string;
  ip: string;
  user_agent: string;
  session_id?: number | null;
  created_at: string;
}

export interface RequestLog {
  id: number;
  user_id: number;
  request_id: string;
  method: string;
  route_path: string;
  status: number;
  latency_ms: number;
  ip: string;
  error_code: number;
  created_at: string;
}

export interface SysLog {
  id: number;
  type: 'operation' | 'login' | 'request';
  tenant_id: number;
  user_id: number;
  username: string;
  module: string;
  action: string;
  target_type: string;
  target_id: string;
  detail_json: string;
  request_id: string;
  method: string;
  route_path: string;
  status: number;
  latency_ms: number;
  result: '' | 'attempted' | 'denied' | 'succeeded' | 'failed';
  status_code: number;
  success: boolean | null;
  reason_code: string;
  user_agent: string;
  session_id: number | null;
  created_at: string;
}

export interface AuthSession {
  id: number;
  device_name: string;
  ip: string;
  user_agent: string;
  last_seen_at: string;
  expires_at: string;
  current: boolean;
  revoked_at?: string | null;
}

export interface TenantPackage {
  id: number;
  name: string;
  code: string;
  limits_json: string;
  status: 'enabled' | 'disabled';
}

export interface Tenant {
  id: number;
  name: string;
  code: string;
  package_id?: number | null;
  status: 'enabled' | 'disabled';
  expires_at?: string | null;
}

export interface MFASetup {
  secret: string;
  otpauth_url: string;
}

export interface SecurityInfo {
  mfa_enabled: boolean;
  mfa_required: boolean;
  factor?: { type: string; confirmed_at?: string; last_used_at?: string };
  recovery_codes_remaining: number;
  identities: { provider: string; email: string; created_at: string }[];
}

export interface LoginCaptcha {
  enabled: boolean;
  captcha_id?: string;
  image?: string;
}

export interface LoginOIDCProvider {
  name: string;
  display_name: string;
  login_url: string;
}

/** ProTable 列表页请求参数（分页 + 关键词）。 */
export type TableRequestParams = Record<string, unknown> & {
  current?: number;
  pageSize?: number;
  keyword?: string;
};

/** 树形下拉选项（label/value/children）。 */
export interface TreeSelectOption {
  label: string;
  value: number;
  children?: TreeSelectOption[];
}
