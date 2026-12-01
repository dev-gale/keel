import { apiRequest } from '../request';

export interface Org {
  id: number;
  parent_id?: number | null;
  name: string;
  code: string;
  sort: number;
  status: 'enabled' | 'disabled';
  children?: Org[];
}

type OrgInput = Omit<Org, 'id' | 'children'>;

export const listOrgs = () => apiRequest<Org[]>('/orgs');
export const saveOrg = (body: OrgInput, id?: number) =>
  apiRequest<void>(id === undefined ? '/orgs' : `/orgs/${id}`, {
    method: id === undefined ? 'POST' : 'PUT',
    body,
  });
export const deleteOrg = (id: number) => apiRequest<void>(`/orgs/${id}`, { method: 'DELETE' });
