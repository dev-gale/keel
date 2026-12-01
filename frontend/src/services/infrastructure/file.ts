import { apiRequest, BASE } from '../request';
import type { PageData } from '../types';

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

export const listFiles = (query: URLSearchParams) => apiRequest<PageData<FileRecord>>(`/files?${query}`);
export const uploadFile = (formData: FormData) => apiRequest('/files', { method: 'POST', formData });
export const rescanAllFiles = () => apiRequest<{ queued: number }>('/files/rescan-all', { method: 'POST' });
export const rescanFile = (id: number) => apiRequest(`/files/${id}/rescan`, { method: 'POST' });
export const deleteFile = (id: number) => apiRequest(`/files/${id}`, { method: 'DELETE' });

export async function getFileDownloadURL(id: number) {
  const { ticket } = await apiRequest<{ ticket: string }>(`/files/${id}/download-ticket`, { method: 'POST' });
  return `${BASE}/files/${id}/download?ticket=${encodeURIComponent(ticket)}`;
}
