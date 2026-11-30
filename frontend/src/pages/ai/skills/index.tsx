import { BookOutlined, DatabaseOutlined, HeartOutlined, UserOutlined } from '@ant-design/icons';
import { Alert, Card, Drawer, Empty, Skeleton, Typography, theme } from 'antd';
import { type CSSProperties, useEffect, useState } from 'react';
import { apiRequest } from '@/services/request';
import { errorMessage } from '@/utils/error';
import { AIPage } from '../shared';
import { Markdown } from './Markdown';

interface SkillSummary {
  name: string;
  description: string;
}

interface Skill extends SkillSummary {
  content: string;
}

const icons = new Map([
  ['user-management', UserOutlined],
  ['system-health', HeartOutlined],
  ['backup-ops', DatabaseOutlined],
]);

export default function Skills() {
  const { token } = theme.useToken();
  const [items, setItems] = useState<SkillSummary[]>();
  const [listError, setListError] = useState('');
  const [selection, setSelection] = useState<SkillSummary>();
  const [skill, setSkill] = useState<Skill>();
  const [detailError, setDetailError] = useState('');

  useEffect(() => {
    const controller = new AbortController();
    apiRequest<{ items: SkillSummary[] }>('/skills', { signal: controller.signal })
      .then((data) => { if (!controller.signal.aborted) setItems(data.items); })
      .catch((error: unknown) => { if (!controller.signal.aborted) setListError(errorMessage(error)); });
    return () => controller.abort();
  }, []);

  useEffect(() => {
    if (!selection) return;
    const controller = new AbortController();
    apiRequest<Skill>(`/skills/${encodeURIComponent(selection.name)}`, { signal: controller.signal })
      .then((data) => { if (!controller.signal.aborted) setSkill(data); })
      .catch((error: unknown) => { if (!controller.signal.aborted) setDetailError(errorMessage(error)); });
    return () => controller.abort();
  }, [selection]);

  const open = (item: SkillSummary) => {
    setSkill(undefined);
    setDetailError('');
    setSelection(item);
  };

  const colors = {
    '--ai-card-border': token.colorBorderSecondary,
    '--ai-card-background': token.colorBgContainer,
    '--ai-card-focus': token.colorPrimaryBorderHover,
    '--ai-icon-color': token.colorPrimaryText,
    '--ai-icon-background': token.colorPrimaryBg,
    '--ai-markdown-background': token.colorFillQuaternary,
  } as CSSProperties;

  return (
    <AIPage
      title="Agent Skills"
      description={<>仓库内置的官方操作指引。通过 <Typography.Text code>GET /api/v1/skills</Typography.Text> 浏览技能，选择卡片查看正文。</>}
    >
      {listError && <Alert type="error" showIcon title={listError} />}
      {!items && !listError && <Card loading />}
      {items?.length === 0 && <Card><Empty description="暂无技能" /></Card>}
      {items && items.length > 0 && (
        <div className="ai-integration-grid" style={colors}>
          {items.map((item) => {
            const Icon = icons.get(item.name) ?? BookOutlined;
            return (
              <button type="button" key={item.name} className="ai-skill-card" onClick={() => open(item)}>
                <span className="ai-skill-icon" aria-hidden="true"><Icon /></span>
                <strong>{item.name}</strong>
                <Typography.Text>{item.description}</Typography.Text>
                <Typography.Text type="secondary"><small>skills/{item.name}/SKILL.md</small></Typography.Text>
              </button>
            );
          })}
        </div>
      )}
      <Card title="新增技能">
        在仓库添加 <Typography.Text code>{'skills/{name}/SKILL.md'}</Typography.Text>，填入 <Typography.Text code>name</Typography.Text> 和 <Typography.Text code>description</Typography.Text> 后即可收录。
      </Card>
      <Drawer
        title={selection ? `技能详情 · ${selection.name}` : '技能详情'}
        size={420}
        open={Boolean(selection)}
        onClose={() => setSelection(undefined)}
      >
        {detailError && <Alert type="error" showIcon title={detailError} />}
        {selection && !skill && !detailError && <Skeleton active />}
        {skill && <article className="ai-skill-markdown" style={colors}><Markdown content={skill.content} /></article>}
      </Drawer>
    </AIPage>
  );
}
