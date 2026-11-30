import { PlusOutlined } from '@ant-design/icons';
import type { ActionType, ProColumns } from '@ant-design/pro-components';
import {
  ModalForm,
  ProFormDigit,
  ProFormSelect,
  ProFormText,
  ProFormTextArea,
  ProTable,
} from '@ant-design/pro-components';
import { App, Button, Drawer, Popconfirm, Tag } from 'antd';
import { useRef, useState } from 'react';
import { TablePage } from '@/components/TablePage';
import DeleteConfirm from '@/components/DeleteConfirm';
import { actionColumnWidth } from '@/utils/actionColumnWidth';
import { buildPageQuery } from '@/utils/query';
import { errorMessage } from '@/utils/error';
import { STATUS_ENUM } from '@/constants/status';
import { MODAL_MAX_WIDTH, MODAL_TOP, modalWidthFor } from '@/constants/modalWidth';
import { formLabelWidth } from '@/utils/formLabelWidth';
import { apiRequest, type PageData } from '@/services/request';
import type { Job, JobRun } from '@/services/types';

const columns: ProColumns<Job>[] = [
  { title: '名称', dataIndex: 'name', width: 180 },
  {
    title: '类型',
    dataIndex: 'job_type',
    width: 100,
    search: false,
    render: (_, record) => <Tag color={record.job_type === 'go' ? 'blue' : 'purple'}>{record.job_type}</Tag>,
  },
  { title: '目标', dataIndex: 'target_key', width: 200, search: false },
  { title: 'Cron', dataIndex: 'cron_expr', width: 140, search: false },
  { title: '超时(秒)', dataIndex: 'timeout_seconds', width: 100, search: false },
  { title: '下次执行', dataIndex: 'next_run_at', width: 160, search: false, valueType: 'dateTime' },
  {
    title: '状态',
    dataIndex: 'status',
    width: 110,
    valueEnum: STATUS_ENUM,
  },
];

export default function JobPage() {
  const { message } = App.useApp();
  const actionRef = useRef<ActionType>(null);
  const [runsJob, setRunsJob] = useState<Job | null>(null);
  const [editingJob, setEditingJob] = useState<Job | null>(null);

  const formFields = (
    <>
      <ProFormText name="name" label="名称" rules={[{ required: true }]} />
      <ProFormSelect
        name="job_type"
        label="类型"
        options={[
          { label: 'Go 注册任务', value: 'go' },
          { label: 'HTTP 白名单', value: 'http' },
        ]}
        rules={[{ required: true }]}
      />
      <ProFormText
        name="target_key"
        label="目标"
        tooltip="Go 任务填注册名，HTTP 任务填白名单键，禁止任意 URL"
        rules={[{ required: true }]}
      />
      <ProFormText name="cron_expr" label="Cron 表达式" placeholder="0 3 * * *" rules={[{ required: true }]} />
      <ProFormDigit name="timeout_seconds" label="超时(秒)" min={1} max={3600} initialValue={60} />
      <ProFormTextArea name="params_json" label="参数 JSON" placeholder="{}" />
      <ProFormSelect
        name="status"
        label="状态"
        initialValue="disabled"
        options={[
          { label: '启用', value: 'enabled' },
          { label: '停用', value: 'disabled' },
        ]}
      />
    </>
  );

  return (
    <TablePage<Job>
      table={{
        actionRef,
        toolBarRender: () => [
          <ModalForm
            key="create"
            title="新建任务"
            layout="horizontal"
            labelAlign="right"
            labelCol={{ flex: formLabelWidth(['名称', '类型', '目标', 'Cron 表达式', '超时(秒)', '参数 JSON', '状态']) }}
            wrapperCol={{ flex: 'auto' }}
            modalProps={{
              destroyOnHidden: true,
              className: 'app-form-modal',
              style: { top: MODAL_TOP },
              width: modalWidthFor(7),
              styles: { body: { maxWidth: MODAL_MAX_WIDTH } },
            }}
            trigger={<Button type="primary" icon={<PlusOutlined />}>新建任务</Button>}
            onFinish={async (values) => {
              try {
                await apiRequest('/jobs', { method: 'POST', body: values });
                message.success(`已创建任务「${values.name}」`);
                actionRef.current?.reload();
                return true;
              } catch (error) {
                message.error(errorMessage(error));
                return false;
              }
            }}
          >
            {formFields}
          </ModalForm>,
        ],
        columns: [
          ...columns,
          {
            title: '操作',
            valueType: 'option',
            width: actionColumnWidth(['立即执行', '运行记录', '编辑', '更多']),
            render: (_, record) => [
              <Popconfirm
                key="trigger"
                title="立即执行该任务？"
                okText="执行"
                cancelText="取消"
                onConfirm={async () => {
                  try {
                    await apiRequest(`/jobs/${record.id}/trigger`, { method: 'POST' });
                    message.success('已触发');
                    actionRef.current?.reload();
                  } catch (error) {
                    message.error(errorMessage(error));
                  }
                }}
              >
                <Button type="link" size="small">立即执行</Button>
              </Popconfirm>,
              <Button key="runs" type="link" size="small" onClick={() => setRunsJob(record)}>
                运行记录
              </Button>,
              <Button
                key="toggle"
                type="link"
                size="small"
                onClick={async () => {
                  const next = record.status === 'enabled' ? 'disabled' : 'enabled';
                  try {
                    await apiRequest(`/jobs/${record.id}/status`, { method: 'PUT', body: { status: next } });
                    message.success('状态已更新');
                    actionRef.current?.reload();
                  } catch (error) {
                    message.error(errorMessage(error));
                  }
                }}
              >
                {record.status === 'enabled' ? '停用' : '启用'}
              </Button>,
              <Button
                key="edit"
                type="link"
                size="small"
                onClick={() => setEditingJob(record)}
              >
                编辑
              </Button>,
              <DeleteConfirm
                key="delete"
                title="删除该任务？"
                onConfirm={async () => {
                  try {
                    await apiRequest(`/jobs/${record.id}`, { method: 'DELETE' });
                    message.success(`已删除任务「${record.name}」`);
                    actionRef.current?.reload();
                  } catch (error) {
                    message.error(errorMessage(error));
                  }
                }}
              >
                <Button type="link" size="small" danger>删除</Button>
              </DeleteConfirm>,
            ],
          },
        ],
        request: async (params) => {
          const query = buildPageQuery(
            { ...params, page: params.current, page_size: params.pageSize },
            ['page', 'page_size', 'name', 'status'],
            {
              page: (value) => Number(value ?? 1),
              page_size: (value) => Number(value ?? 20),
              name: (value) => (typeof value === 'string' ? value.trim() : ''),
            },
          );
          const data = await apiRequest<PageData<Job>>(`/jobs?${query}`);
          return { data: data.items, total: data.total, success: true };
        },
        pagination: { defaultPageSize: 20 },
      }}
    >
      <Drawer
        title={runsJob ? `运行记录 · ${runsJob.name}` : '运行记录'}
        open={Boolean(runsJob)}
        onClose={() => setRunsJob(null)}
        size={860}
        style={{ maxWidth: MODAL_MAX_WIDTH }}
        destroyOnHidden
      >
        {runsJob ? <RunTable job={runsJob} /> : null}
      </Drawer>
      {editingJob && (
        <ModalForm
          open
          title="编辑任务"
          initialValues={editingJob}
          layout="horizontal"
          labelAlign="right"
          labelCol={{ flex: formLabelWidth(['名称', '类型', '目标', 'Cron 表达式', '超时(秒)', '参数 JSON', '状态']) }}
          wrapperCol={{ flex: 'auto' }}
          modalProps={{
            destroyOnHidden: true,
            className: 'app-form-modal',
            style: { top: MODAL_TOP },
            width: modalWidthFor(7),
            styles: { body: { maxWidth: MODAL_MAX_WIDTH } },
          }}
          onOpenChange={(visible) => {
            if (!visible) setEditingJob(null);
          }}
          onFinish={async (values) => {
            try {
              await apiRequest(`/jobs/${editingJob.id}`, { method: 'PUT', body: values });
              message.success(`已保存任务「${values.name}」`);
              actionRef.current?.reload();
              return true;
            } catch (error) {
              message.error(errorMessage(error));
              return false;
            }
          }}
        >
          {formFields}
        </ModalForm>
      )}
    </TablePage>
  );
}

function RunTable({ job }: { job: Job }) {
  const columns: ProColumns<JobRun>[] = [
    { title: 'ID', dataIndex: 'id', width: 80 },
    { title: '触发方式', dataIndex: 'trigger_type', width: 110 },
    {
      title: '状态',
      dataIndex: 'status',
      width: 110,
      render: (_, record) => (
        <Tag color={record.status === 'success' ? 'success' : record.status === 'failed' ? 'error' : 'default'}>
          {record.status}
        </Tag>
      ),
    },
    { title: '耗时(ms)', dataIndex: 'duration_ms', width: 110 },
    { title: '开始时间', dataIndex: 'started_at', width: 180 },
    { title: '错误', dataIndex: 'error_message', ellipsis: true },
  ];

  return (
    <ProTable<JobRun>
      rowKey="id"
      columns={columns}
      search={false}
      options={false}
      pagination={{ defaultPageSize: 10 }}
      request={async (params) => {
        const query = new URLSearchParams({
          page: String(params.current ?? 1),
          page_size: String(params.pageSize ?? 10),
        });
        const data = await apiRequest<PageData<JobRun>>(`/jobs/${job.id}/runs?${query}`);
        return { data: data.items, total: data.total, success: true };
      }}
    />
  );
}
