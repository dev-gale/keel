import { apiRequest } from '../request';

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

export type MenuInput = Omit<Menu, 'id' | 'children'>;

export const listMenus = () => apiRequest<Menu[]>('/menus');
export const createMenu = (body: MenuInput) => apiRequest<{ id: number }>('/menus', { method: 'POST', body });
export const updateMenu = (id: number, body: MenuInput) => apiRequest<void>(`/menus/${id}`, { method: 'PUT', body });
export const deleteMenu = (id: number) => apiRequest<void>(`/menus/${id}`, { method: 'DELETE' });
