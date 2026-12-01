/** 共享 API 响应封装。 */
export interface Envelope<T> {
  code: number;
  message: string;
  data: T;
  request_id?: string;
}

export interface PageData<T> {
  items: T[];
  total: number;
  page: number;
  page_size: number;
}

/** 登录会话中的导航节点，与菜单管理接口的 DTO 独立。 */
export interface MenuNode {
  id: number;
  parent_id?: number | null;
  type: 'directory' | 'menu' | 'button';
  code: string;
  name: string;
  path: string;
  component: string;
  icon: string;
  sort: number;
  children?: MenuNode[];
}

export interface Profile {
  user: {
    id: number;
    username: string;
    nickname: string;
    email: string;
    phone: string;
    avatar: string;
    org_id?: number | null;
    status: string;
  };
  roles: string[];
  permissions: string[];
  menus: MenuNode[];
}

export interface LoginResult {
  access_token?: string;
  access_expires_at?: string;
  profile?: Profile;
  mfa_required?: boolean;
  mfa_challenge_type?: 'verify' | 'enroll';
  mfa_challenge_token?: string;
  recovery_codes?: string[];
}
