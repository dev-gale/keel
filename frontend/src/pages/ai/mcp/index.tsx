import { Alert, Card, Collapse, Table, Tag, Typography } from 'antd';
import { AIPage } from '../shared';

const { Text } = Typography;

const tools = [
  { name: 'list_users', description: '分页查询用户', parameters: 'page, page_size, status?' },
  { name: 'get_system_status', description: '健康检查与依赖状态', parameters: '—' },
  { name: 'query_logs', description: '查询统一审计日志', parameters: 'type?, username?, result?, start_at?, end_at?, page?, page_size?' },
  { name: 'list_skills', description: '列出官方操作技能', parameters: '—' },
  { name: 'get_skill', description: '读取技能正文', parameters: 'name' },
  { name: 'get_dict_items', description: '按类型码查询启用的字典项', parameters: 'type_code' },
];

const protocolVersion = '2025-06-18';
const initialize = JSON.stringify({
  jsonrpc: '2.0', id: 1, method: 'initialize',
  params: { protocolVersion, capabilities: {}, clientInfo: { name: 'my-agent', version: '1.0.0' } },
});
const ready = JSON.stringify({ jsonrpc: '2.0', method: 'notifications/initialized' });
const list = JSON.stringify({ jsonrpc: '2.0', id: 2, method: 'tools/list' });
const call = JSON.stringify({ jsonrpc: '2.0', id: 3, method: 'tools/call', params: { name: 'get_system_status', arguments: {} } });

const toolsExample = JSON.stringify({
  jsonrpc: '2.0', id: 2, result: { tools: [{
    name: 'get_system_status', description: '健康检查与依赖状态',
    inputSchema: { type: 'object', properties: {}, additionalProperties: false },
    annotations: { readOnlyHint: true },
  }] },
}, null, 2);

export default function MCPServer() {
  const endpoint = `${window.location.origin}/mcp`;
  const headers = 'Authorization: Bearer <access_token>\nContent-Type: application/json\nAccept: application/json, text/event-stream';
  const connection = `POST ${endpoint}\n\n${headers}\n\n${initialize}`;
  const curl = (json: string) => [
    `curl -sS '${endpoint}' \\`,
    '  -H "Authorization: Bearer $TOKEN" \\',
    '  -H "Content-Type: application/json" \\',
    '  -H "Accept: application/json, text/event-stream" \\',
    `  -H "MCP-Protocol-Version: ${protocolVersion}" \\`,
    `  --data '${json}'`,
  ].join('\n');
  const desktop = JSON.stringify({
    mcpServers: {
      'keel': {
        command: 'npx',
        args: ['-y', 'mcp-remote', endpoint, '--header', `Authorization:\${KEEL_AUTH_HEADER}`],
        env: { KEEL_AUTH_HEADER: 'Bearer <access_token>' },
      },
    },
  }, null, 2);

  return (
    <AIPage
      title="MCP Server"
      description={<>通过 Streamable HTTP 连接 <Text code>/mcp</Text>，携带 Bearer Access Token 查询系统数据。工具遵循现有 API 权限。</>}
    >
      <Alert type="warning" showIcon title="为 AI 客户端创建专用低权限角色，仅授予需要的查询权限。避免使用超级管理员 Token。" />
      <Card title="连接信息" extra={<Text copyable={{ text: connection }}>复制连接信息</Text>}>
        <pre className="ai-integration-code"><span className="ai-code-title">POST {endpoint}</span>{`\n\n${headers}\n\n${initialize}`}</pre>
      </Card>
      <Card title="只读工具集（tools/list 响应）">
        <Table
          size="small"
          pagination={false}
          rowKey="name"
          dataSource={tools}
          scroll={{ x: 650 }}
          columns={[
            { title: '工具', dataIndex: 'name', render: (value: string) => <Text code>{value}</Text> },
            { title: '说明', dataIndex: 'description' },
            { title: '关键参数', dataIndex: 'parameters' },
            { title: '能力', key: 'access', width: 72, render: () => <Tag color="green">只读</Tag> },
          ]}
        />
        <Collapse ghost items={[{ key: 'json', label: '查看响应 JSON 示例', children: <pre className="ai-integration-code">{toolsExample}</pre> }]} />
      </Card>
      <Card title="curl 验证">
        <pre className="ai-integration-code">{`# 登录后将 access_token 设置为环境变量 TOKEN\n# 初始化\n${curl(initialize)}\n\n# 通知初始化完成（返回 HTTP 202）\n${curl(ready)}\n\n# 查看工具与调用健康检查\n${curl(list)}\n\n${curl(call)}`}</pre>
      </Card>
      <Card title="客户端接入步骤">
        <ol>
          <li>登录专用账号并获取 Access Token，获取方式见 Agent Skills 的用户管理技能。</li>
          <li>在 Claude Desktop 的 <Text code>claude_desktop_config.json</Text> 中加入以下配置，填入有效 Token 后重启客户端。</li>
          <li>通用客户端可直接使用 Streamable HTTP，完成初始化后调用 <Text code>tools/list</Text>。</li>
        </ol>
        <pre className="ai-integration-code">{desktop}</pre>
      </Card>
    </AIPage>
  );
}
