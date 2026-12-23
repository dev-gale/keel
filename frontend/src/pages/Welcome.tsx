import {
  ApartmentOutlined,
  FileTextOutlined,
  TeamOutlined,
  UserOutlined,
} from '@ant-design/icons';
import { PageContainer, ProCard, StatisticCard } from '@ant-design/pro-components';
import { history, useModel } from '@umijs/max';
import { Empty, Listy, Result, Space, Spin, Tag, Typography, theme } from 'antd';
import { useEffect, useState } from 'react';
import type { ReactNode } from 'react';
import { getIcon } from '@/constants/icons';
import type { InitialState } from '@/services/access';
import { canPath } from '@/services/access';
import { listFiles } from '@/services/infrastructure/file';
import { listLogs, type SysLog } from '@/services/system/log';
import { listOrgs, type Org } from '@/services/system/org';
import { listRoles } from '@/services/system/role';
import { listUsers } from '@/services/system/user';
import type { MenuNode } from '@/services/types';

function countOrgNodes(orgs: Org[]): number {
  return orgs.reduce((total, org) => total + 1 + (org.children ? countOrgNodes(org.children) : 0), 0);
}

function flattenMenus(menus: MenuNode[]): MenuNode[] {
  return menus.flatMap((menu) => [menu, ...flattenMenus(menu.children ?? [])]);
}

type RecentLog = Pick<SysLog, 'id' | 'created_at' | 'module' | 'action' | 'result'>;

const RESULT_COLOR: Record<string, string> = {
  success: 'success',
  failed: 'error',
  error: 'error',
};

type StatKey = 'users' | 'roles' | 'orgs' | 'files';

interface StatCard {
  key: StatKey;
  path: string;
  title: string;
  suffix: string;
  icon: ReactNode;
  load: () => Promise<number>;
}

const STAT_CARDS: StatCard[] = [
  {
    key: 'users',
    path: '/system/users',
    title: '系统用户',
    suffix: '人',
    icon: <UserOutlined />,
    load: () => listUsers(new URLSearchParams({ page_size: '1' })).then((data) => data.total),
  },
  {
    key: 'roles',
    path: '/system/roles',
    title: '角色数量',
    suffix: '个',
    icon: <TeamOutlined />,
    load: () => listRoles(new URLSearchParams({ page_size: '1' })).then((data) => data.total),
  },
  {
    key: 'orgs',
    path: '/system/orgs',
    title: '组织节点',
    suffix: '个',
    icon: <ApartmentOutlined />,
    load: () =>
      listOrgs().then((data) => (Array.isArray(data) ? countOrgNodes(data) : 0)),
  },
  {
    key: 'files',
    path: '/infrastructure/files',
    title: '文件总数',
    suffix: '个',
    icon: <FileTextOutlined />,
    load: () => listFiles(new URLSearchParams({ page_size: '1' })).then((data) => data.total),
  },
];

export default function Welcome() {
  const { initialState } = useModel('@@initialState');
  const state = initialState as InitialState | undefined;
  const profile = state?.profile;
  const { token } = theme.useToken();
  const [stats, setStats] = useState<Record<StatKey, number | null>>({
    users: null,
    roles: null,
    orgs: null,
    files: null,
  });
  const [loading, setLoading] = useState(true);
  const [recentLogs, setRecentLogs] = useState<RecentLog[] | null>(null);
  const [logsLoading, setLogsLoading] = useState(false);

  const visibleCards = STAT_CARDS.filter((card) => canPath(profile, card.path));
  const quickEntries = flattenMenus(profile?.menus ?? [])
    .filter((node) => node.type === 'menu' && node.path)
    .slice(0, 8);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    const tasks = STAT_CARDS.filter((card) => canPath(profile, card.path)).map(async (card) => {
      try {
        const value = await card.load();
        if (!cancelled) {
          setStats((current) => ({ ...current, [card.key]: value }));
        }
      } catch {
        // 加载失败保持占位“-”，不覆盖为 0
      }
    });
    void Promise.allSettled(tasks).then(() => {
      if (!cancelled) setLoading(false);
    });
    return () => {
      cancelled = true;
    };
  }, [profile]);

  useEffect(() => {
    if (!profile) return;
    let cancelled = false;
    setLogsLoading(true);
    listLogs(new URLSearchParams({ type: 'operation', mine: '1', page_size: '8' }))
      .then((data) => {
        if (!cancelled) setRecentLogs(data.items);
      })
      .catch(() => {
        // 403/接口未就绪时整卡静默隐藏
        if (!cancelled) setRecentLogs(null);
      })
      .finally(() => {
        if (!cancelled) setLogsLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [profile]);

  if (profile && profile.menus.length === 0) {
    return (
      <PageContainer title={false}>
        <Result status="403" title="403" subTitle="当前账号尚未分配任何菜单权限，请联系管理员授权" />
      </PageContainer>
    );
  }

  return (
    <PageContainer title={false}>
      <ProCard direction="column" ghost gutter={[16, 16]}>
        <ProCard gutter={16} ghost wrap>
          {visibleCards.map((card) => {
            const value = stats[card.key];
            return (
              <StatisticCard
                key={card.key}
                colSpan={{ xs: 24, sm: 12, md: 6 }}
                loading={loading}
                statistic={{
                  title: card.title,
                  value: value ?? '-',
                  suffix: value === null ? undefined : card.suffix,
                  icon: card.icon,
                }}
              />
            );
          })}
        </ProCard>
        <ProCard gutter={16} ghost wrap>
          <ProCard
            colSpan={{ xs: 24, lg: 12 }}
            title="快捷入口"
            headerBordered
          >
            <Space wrap size={12}>
              {quickEntries.map((node) => {
                const Icon = getIcon(node.icon);
                return (
                  <div
                    key={node.id}
                    onClick={() => history.push(node.path)}
                    style={{
                      display: 'flex',
                      alignItems: 'center',
                      gap: 8,
                      padding: '10px 16px',
                      border: `1px solid ${token.colorBorderSecondary}`,
                      borderRadius: token.borderRadiusLG,
                      cursor: 'pointer',
                    }}
                  >
                    {Icon ? (
                      <span style={{ fontSize: 18, color: token.colorPrimary }}>
                        <Icon />
                      </span>
                    ) : null}
                    <Typography.Text>{node.name}</Typography.Text>
                  </div>
                );
              })}
            </Space>
          </ProCard>
          {(logsLoading || recentLogs !== null) && (
            <ProCard colSpan={{ xs: 24, lg: 12 }} title="最近操作" headerBordered>
              <Spin spinning={logsLoading}>
                {recentLogs?.length ? (
                  <Listy
                    items={recentLogs}
                    rowKey="id"
                    rowHoverable={false}
                    styles={{ item: { padding: '8px 0' } }}
                    itemRender={(item) => (
                      <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                        <div style={{ flex: 1, minWidth: 0 }}>
                          <Typography.Text strong>{item.action}</Typography.Text>
                          <div>
                            <Space wrap size={8}>
                              <Typography.Text type="secondary">{item.module}</Typography.Text>
                              <Typography.Text type="secondary">{item.created_at}</Typography.Text>
                            </Space>
                          </div>
                        </div>
                        <Tag color={RESULT_COLOR[item.result] ?? 'default'}>{item.result}</Tag>
                      </div>
                    )}
                  />
                ) : (
                  <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无操作记录" />
                )}
              </Spin>
            </ProCard>
          )}
        </ProCard>
        <ProCard title="当前账号" headerBordered>
          <Typography.Paragraph>
            账号：{profile?.user.nickname || profile?.user.username || '-'}　
            角色：{profile?.roles.join('、') || '-'}
          </Typography.Paragraph>
          <Typography.Paragraph type="secondary">
            顶部导航菜单由后端权限动态下发，不同角色可见范围不同。
          </Typography.Paragraph>
        </ProCard>
      </ProCard>
    </PageContainer>
  );
}
