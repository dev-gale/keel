import { apiRequest } from '../request';
import type { PageData } from '../types';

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

export type UserInput = Pick<User, 'username' | 'nickname' | 'email' | 'phone' | 'role_ids' | 'position_ids'> & {
  org_id: number | null;
  status: User['status'];
};

export const listUsers = (query: URLSearchParams) => apiRequest<PageData<User>>(`/users?${query}`);
export const createUser = (body: UserInput & { password: string }) =>
  apiRequest<{ id: number }>('/users', { method: 'POST', body });
export const updateUser = (id: number, body: UserInput) =>
  apiRequest<void>(`/users/${id}`, { method: 'PUT', body });
export const updateUserStatus = (id: number, status: User['status']) =>
  apiRequest<void>(`/users/${id}/status`, { method: 'PUT', body: { status } });
export const resetUserPassword = (id: number, password: string) =>
  apiRequest<void>(`/users/${id}/reset-password`, { method: 'POST', body: { password } });
export const revokeUserSessions = (id: number) =>
  apiRequest<void>(`/users/${id}/revoke-sessions`, { method: 'POST' });
export const resetUserMFA = (id: number) => apiRequest<void>(`/users/${id}/mfa/reset`, { method: 'POST' });
export const deleteUser = (id: number) => apiRequest<void>(`/users/${id}`, { method: 'DELETE' });
