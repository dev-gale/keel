import { apiRequest } from '../request';
import type { PageData } from '../types';

export interface API {
  id: number;
  method: string;
  path: string;
  name: string;
  group_name: string;
  status: 'enabled' | 'disabled';
}

type APIInput = Omit<API, 'id' | 'group_name'> & { group_name?: string };

export const listAPIs = (query: URLSearchParams) => apiRequest<PageData<API>>(`/apis?${query}`);
export const listAPIOptions = (query: URLSearchParams) =>
  apiRequest<{ id: number; label: string }[]>(`/apis/options?${query}`);
export const saveAPI = (body: APIInput, id?: number) =>
  apiRequest<void>(id === undefined ? '/apis' : `/apis/${id}`, {
    method: id === undefined ? 'POST' : 'PUT',
    body,
  });
export const deleteAPI = (id: number) => apiRequest<void>(`/apis/${id}`, { method: 'DELETE' });
