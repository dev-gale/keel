import { apiRequest } from '../request';
import type { PageData } from '../types';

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

type DictTypeInput = Pick<DictType, 'code' | 'name' | 'status'>;
type DictItemInput = Omit<DictItem, 'id' | 'color'> & { color?: string };

export const listDictTypes = (query: URLSearchParams) => apiRequest<PageData<DictType>>(`/dict-types?${query}`);
export const listDictItems = (query: URLSearchParams) => apiRequest<PageData<DictItem>>(`/dict-items?${query}`);
export const saveDictType = (body: DictTypeInput, id?: number) =>
  apiRequest<void>(id === undefined ? '/dict-types' : `/dict-types/${id}`, {
    method: id === undefined ? 'POST' : 'PUT',
    body,
  });
export const saveDictItem = (body: DictItemInput, id?: number) =>
  apiRequest<void>(id === undefined ? '/dict-items' : `/dict-items/${id}`, {
    method: id === undefined ? 'POST' : 'PUT',
    body,
  });
export const deleteDictType = (id: number) => apiRequest<void>(`/dict-types/${id}`, { method: 'DELETE' });
export const deleteDictItem = (id: number) => apiRequest<void>(`/dict-items/${id}`, { method: 'DELETE' });
