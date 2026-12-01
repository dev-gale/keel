import { apiRequest } from '../request';
import type { PageData } from '../types';

export interface SysLog {
  id: number;
  type: 'operation' | 'login' | 'request';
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

export const listLogs = (query: URLSearchParams) => apiRequest<PageData<SysLog>>(`/logs?${query}`);
