import { apiRequest } from '../request';
import type { PageData } from '../types';

export interface Position {
  id: number;
  code: string;
  name: string;
  sort: number;
  status: 'enabled' | 'disabled';
}

type PositionInput = Omit<Position, 'id'>;

export const listPositions = (query: URLSearchParams) => apiRequest<PageData<Position>>(`/positions?${query}`);
export const listPositionOptions = (query: URLSearchParams) =>
  apiRequest<{ id: number; label: string; status: string }[]>(`/positions/options?${query}`);
export const savePosition = (body: PositionInput, id?: number) =>
  apiRequest<void>(id === undefined ? '/positions' : `/positions/${id}`, {
    method: id === undefined ? 'POST' : 'PUT',
    body,
  });
export const deletePosition = (id: number) => apiRequest<void>(`/positions/${id}`, { method: 'DELETE' });
