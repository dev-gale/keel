import { apiRequest } from '../request';
import type { PageData } from '../types';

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

export type JobInput = Omit<Job, 'id' | 'next_run_at' | 'created_at'>;

export const listJobs = (query: URLSearchParams) => apiRequest<PageData<Job>>(`/jobs?${query}`);
export const listJobRuns = (id: number, query: URLSearchParams) =>
  apiRequest<PageData<JobRun>>(`/jobs/${id}/runs?${query}`);
export const saveJob = (body: JobInput, id?: number) =>
  apiRequest(id === undefined ? '/jobs' : `/jobs/${id}`, { method: id === undefined ? 'POST' : 'PUT', body });
export const triggerJob = (id: number) => apiRequest(`/jobs/${id}/trigger`, { method: 'POST' });
export const updateJobStatus = (id: number, status: Job['status']) =>
  apiRequest(`/jobs/${id}/status`, { method: 'PUT', body: { status } });
export const deleteJob = (id: number) => apiRequest(`/jobs/${id}`, { method: 'DELETE' });
