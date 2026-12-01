import { apiRequest } from '../request';
import type { PageData } from '../types';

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

export type RoleInput = Pick<Role, 'code' | 'name' | 'data_scope' | 'org_ids' | 'status'>;

export const listRoles = (query: URLSearchParams) => apiRequest<PageData<Role>>(`/roles?${query}`);
export const listRoleOptions = (query: URLSearchParams) =>
  apiRequest<{ id: number; label: string; status: string }[]>(`/roles/options?${query}`);
export const getRole = (id: number) => apiRequest<Role>(`/roles/${id}`);
export const createRole = (body: RoleInput) => apiRequest<{ id: number }>('/roles', { method: 'POST', body });
export const updateRole = (id: number, body: RoleInput) => apiRequest<void>(`/roles/${id}`, { method: 'PUT', body });
export const updateRoleStatus = (id: number, status: Role['status']) =>
  apiRequest<void>(`/roles/${id}/status`, { method: 'PUT', body: { status } });
export const grantRoleMenus = (id: number, menuIDs: number[]) =>
  apiRequest<void>(`/roles/${id}/menus`, { method: 'PUT', body: { menu_ids: menuIDs } });
export const deleteRole = (id: number) => apiRequest<void>(`/roles/${id}`, { method: 'DELETE' });
