import { CopyOutlined } from '@ant-design/icons';
import { Alert, App, Button, Card, Tag, Typography } from 'antd';
import { useEffect, useState } from 'react';
import { REQUEST_TIMEOUT_MS } from '@/services/request';
import { errorMessage } from '@/utils/error';
import { AIPage } from '../shared';

const { Text, Paragraph } = Typography;

const consumers = [
  {
    name: 'Claude Code',
    guide: <>在项目中运行 <Text code>/init</Text>，将内容加入 <Text code>CLAUDE.md</Text>，或在项目上下文中引用 <Text code>/llms.txt</Text>。</>,
  },
  {
    name: 'ChatGPT',
    guide: <>将复制的内容粘贴到自定义 GPT 的说明中，或保存为 <Text code>llms.txt</Text> 后上传到知识库。</>,
  },
  {
    name: 'Cursor',
    guide: <>在项目的 <Text code>.cursor/rules</Text> 中引用 <Text code>/llms.txt</Text>，为接口调用提供项目上下文。</>,
  },
];

export default function LLMsTxt() {
  const { message } = App.useApp();
  const [content, setContent] = useState<string>();
  const [error, setError] = useState('');

  useEffect(() => {
    const controller = new AbortController();
    let active = true;
    const timer = setTimeout(() => controller.abort(), REQUEST_TIMEOUT_MS);
    fetch('/llms.txt', { credentials: 'omit', signal: controller.signal })
      .then((response) => {
        if (!response.ok || !response.headers.get('Content-Type')?.startsWith('text/plain')) {
          throw new Error(`无法读取 llms.txt（HTTP ${response.status}）`);
        }
        return response.text();
      })
      .then((text) => { if (active) setContent(text); })
      .catch((cause: unknown) => {
        if (active) setError(controller.signal.aborted ? '请求超时，请稍后重试' : errorMessage(cause));
      })
      .finally(() => clearTimeout(timer));
    return () => {
      active = false;
      clearTimeout(timer);
      controller.abort();
    };
  }, []);

  const copy = async () => {
    if (content === undefined) return;
    try {
      await navigator.clipboard.writeText(content);
      message.success('已复制内容');
    } catch {
      message.error('复制失败，可选中文本手动复制');
    }
  };

  return (
    <AIPage
      title="LLMs.txt"
      description={<>面向 AI 客户端的项目索引。通过公开接口 <Text code>GET /llms.txt</Text> 查阅文档、业务接口和官方技能。</>}
      extra={<Button type="primary" icon={<CopyOutlined />} disabled={content === undefined} onClick={copy}>复制内容</Button>}
    >
      <Card title="生成内容（GET /llms.txt · text/plain）" loading={content === undefined && !error}>
        {error ? <Alert type="error" showIcon title={error} /> : (
          <pre className="ai-integration-code ai-llms-preview">{content?.match(/[^\n]*\n|[^\n]+$/g)?.map((line, index) => {
            const style = line.startsWith('# ') ? 'ai-code-title' : line.startsWith('##') ? 'ai-code-section' : line.startsWith('>') ? 'ai-code-comment' : undefined;
            return <span key={`${index}:${line}`} className={style}>{line}</span>;
          })}</pre>
        )}
      </Card>
      <div className="ai-integration-grid">
        {consumers.map(({ name, guide }) => (
          <Card key={name}>
            <Tag color="blue">{name}</Tag>
            <Paragraph style={{ margin: '8px 0 0' }}>{guide}</Paragraph>
          </Card>
        ))}
      </div>
    </AIPage>
  );
}
