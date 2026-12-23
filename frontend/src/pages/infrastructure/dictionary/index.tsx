import { DeleteOutlined, EditOutlined, PlusOutlined, SearchOutlined } from '@ant-design/icons';
import type { ActionType, ProColumns } from '@ant-design/pro-components';
import {
  PageContainer,
  ProFormDigit,
  ProFormSelect,
  ProFormText,
  ProTable,
} from '@ant-design/pro-components';
import { App, Button, Empty, Input, Listy, Spin, Splitter, Tag, Tooltip, Typography, theme } from 'antd';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import DeleteConfirm from '@/components/DeleteConfirm';
import EntityModalForm from '@/components/EntityModalForm';
import { actionColumnWidth } from '@/utils/actionColumnWidth';
import { buildPageQuery } from '@/utils/query';
import { errorMessage } from '@/utils/error';
import { STATUS_ENUM } from '@/constants/status';
import { modalWidthFor } from '@/constants/modalWidth';
import {
  deleteDictItem, deleteDictType, listDictItems, listDictTypes, saveDictItem, saveDictType, type DictItem, type DictType,
} from '@/services/infrastructure/dictionary';

const STATUS_OPTIONS = [
  { label: '启用', value: 'enabled' },
  { label: '停用', value: 'disabled' },
];

interface TypeFormValues {
  code: string;
  name: string;
  status: DictType['status'];
}

interface ItemFormValues {
  label: string;
  value: string;
  color?: string;
  sort: number;
  status: DictItem['status'];
}

function ItemFormFields() {
  return (
    <>
      <ProFormText name="label" label="标签" rules={[{ required: true, message: '请输入标签' }]} />
      <ProFormText name="value" label="值" rules={[{ required: true, message: '请输入值' }]} />
      <ProFormText name="color" label="颜色" placeholder="green / default 等" />
      <ProFormDigit name="sort" label="排序" initialValue={1} min={0} />
      <ProFormSelect name="status" label="状态" initialValue="enabled" options={STATUS_OPTIONS} />
    </>
  );
}

export default function DictionaryPage() {
  const { message } = App.useApp();
  const { token } = theme.useToken();
  const itemAction = useRef<ActionType | null>(null);
  const [types, setTypes] = useState<DictType[]>([]);
  const [typesLoading, setTypesLoading] = useState(false);
  const [keyword, setKeyword] = useState('');
  const [selectedTypeId, setSelectedTypeId] = useState<number | null>(null);
  const [typeFormOpen, setTypeFormOpen] = useState(false);
  const [typeEditing, setTypeEditing] = useState<DictType | null>(null);
  const [itemFormOpen, setItemFormOpen] = useState(false);
  const [itemEditing, setItemEditing] = useState<DictItem | null>(null);

  const loadTypes = useCallback(async () => {
    setTypesLoading(true);
    try {
      const query = buildPageQuery(
        { page: 1, page_size: 200 },
        ['page', 'page_size'],
        {
          page: (value) => Number(value ?? 1),
          page_size: (value) => Number(value ?? 200),
        },
      );
      const data = await listDictTypes(query);
      setTypes(data.items);
    } catch (error) {
      message.error(errorMessage(error));
    } finally {
      setTypesLoading(false);
    }
  }, [message]);

  useEffect(() => {
    void loadTypes();
  }, [loadTypes]);

  const filteredTypes = useMemo(() => {
    const kw = keyword.trim().toLowerCase();
    if (!kw) return types;
    return types.filter(
      (item) => item.code.toLowerCase().includes(kw) || item.name.toLowerCase().includes(kw),
    );
  }, [types, keyword]);

  const activeType = useMemo(
    () => types.find((item) => item.id === selectedTypeId) ?? null,
    [types, selectedTypeId],
  );

  const removeType = async (record: DictType) => {
    try {
      await deleteDictType(record.id);
      message.success(`已删除类型「${record.name}」`);
      if (selectedTypeId === record.id) setSelectedTypeId(null);
      await loadTypes();
    } catch (error) {
      message.error(errorMessage(error));
    }
  };

  const itemColumns: ProColumns<DictItem>[] = [
    { title: '标签', dataIndex: 'label', width: 160 },
    { title: '值', dataIndex: 'value', width: 160 },
    {
      title: '颜色',
      dataIndex: 'color',
      width: 120,
      search: false,
      render: (_, record) => (record.color ? <Tag color={record.color}>{record.color}</Tag> : '-'),
    },
    { title: '排序', dataIndex: 'sort', width: 90, search: false },
    {
      title: '状态',
      dataIndex: 'status',
      width: 110,
      valueEnum: STATUS_ENUM,
    },
    {
      title: '操作',
      valueType: 'option',
      width: actionColumnWidth(['编辑', '删除']),
      render: (_, record) => [
        <Button key="edit" type="link" size="small" onClick={() => {
          setItemEditing(record);
          setItemFormOpen(true);
        }}>
          编辑
        </Button>,
        <DeleteConfirm
          key="delete"
          title="删除该字典项？"
          onConfirm={async () => {
            try {
              await deleteDictItem(record.id);
              message.success(`已删除项「${record.label}」`);
              itemAction.current?.reload();
            } catch (error) {
              message.error(errorMessage(error));
            }
          }}
        >
          <Button type="link" size="small" danger>删除</Button>
        </DeleteConfirm>,
      ],
    },
  ];

  return (
    <PageContainer title={false} className="dict-master-page">
      <Splitter
        style={{
          height: 'calc(100vh - 176px)',
          background: token.colorBgContainer,
          border: `1px solid ${token.colorBorderSecondary}`,
          borderRadius: token.borderRadiusLG,
          overflow: 'hidden',
        }}
      >
        <Splitter.Panel
          defaultSize={360}
          min={360}
          max="50%"
          style={{ display: 'flex', flexDirection: 'column' }}
        >
          <div
            style={{
              padding: '12px 16px',
              fontSize: 16,
              fontWeight: 600,
              borderBottom: `1px solid ${token.colorBorderSecondary}`,
            }}
          >
            字典类型
          </div>
          <div style={{ display: 'flex', gap: 8, padding: '12px 12px 8px' }}>
            <Input
              allowClear
              prefix={<SearchOutlined />}
              placeholder="搜索编码 / 名称"
              value={keyword}
              onChange={(event) => setKeyword(event.target.value)}
            />
            <Button
              type="primary"
              icon={<PlusOutlined />}
              onClick={() => {
                setTypeEditing(null);
                setTypeFormOpen(true);
              }}
            >
              新建类型
            </Button>
          </div>
          <div style={{ flex: 1, minHeight: 0, overflowY: 'auto' }}>
            <Spin spinning={typesLoading}>
              {filteredTypes.length ? (
                <Listy<DictType>
                  items={filteredTypes}
                  rowKey="id"
                  styles={{ item: { padding: 0 } }}
                  itemRender={(item, index) => (
                    <div
                      style={{
                        display: 'flex',
                        alignItems: 'center',
                        gap: 8,
                        padding: '10px 12px',
                        cursor: 'pointer',
                        background: item.id === selectedTypeId ? token.colorPrimaryBg : undefined,
                        borderBottom:
                          index < filteredTypes.length - 1
                            ? `1px solid ${token.colorSplit}`
                            : undefined,
                      }}
                      onClick={() => setSelectedTypeId(item.id)}
                    >
                      <div style={{ minWidth: 0, flex: 1 }}>
                        <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                          <Typography.Text strong ellipsis>
                            {item.name}
                          </Typography.Text>
                          <Tag
                            style={{ marginInlineEnd: 0 }}
                            color={item.status === 'enabled' ? 'success' : 'default'}
                          >
                            {STATUS_ENUM[item.status].text}
                          </Tag>
                        </div>
                        <Typography.Text
                          type="secondary"
                          code
                          style={{
                            fontSize: 12,
                            display: 'block',
                            maxWidth: 200,
                            whiteSpace: 'nowrap',
                            overflow: 'hidden',
                            textOverflow: 'ellipsis',
                          }}
                        >
                          {item.code}
                        </Typography.Text>
                      </div>
                      <div style={{ display: 'flex', flexShrink: 0 }}>
                        <Tooltip title="编辑">
                          <Button
                            type="text"
                            size="small"
                            icon={<EditOutlined />}
                            onClick={(event) => {
                              event.stopPropagation();
                              setTypeEditing(item);
                              setTypeFormOpen(true);
                            }}
                          />
                        </Tooltip>
                        <span onClick={(event) => event.stopPropagation()}>
                          <DeleteConfirm title="删除该字典类型？" onConfirm={() => void removeType(item)}>
                            <Tooltip title="删除">
                              <Button type="text" size="small" danger icon={<DeleteOutlined />} />
                            </Tooltip>
                          </DeleteConfirm>
                        </span>
                      </div>
                    </div>
                  )}
                />
              ) : (
                <div style={{ padding: '24px 12px' }}>
                  <Empty
                    image={Empty.PRESENTED_IMAGE_SIMPLE}
                    description={keyword ? '无匹配字典类型' : '暂无字典类型'}
                  />
                </div>
              )}
            </Spin>
          </div>
        </Splitter.Panel>
        <Splitter.Panel
          style={{
            display: 'flex',
            flexDirection: 'column',
            minWidth: 0,
            padding: '0 16px 16px',
            overflow: 'auto',
          }}
        >
          {!activeType ? (
            <div style={{ flex: 1, display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
              <Empty description="请先选择左侧字典类型" />
            </div>
          ) : (
            <ProTable<DictItem>
              key={activeType.id}
              actionRef={itemAction}
              rowKey="id"
              headerTitle={`字典项 · ${activeType.name}`}
              columns={itemColumns}
              pagination={{ defaultPageSize: 20 }}
              toolBarRender={() => [
                <Button
                  key="create"
                  type="primary"
                  icon={<PlusOutlined />}
                  onClick={() => {
                    setItemEditing(null);
                    setItemFormOpen(true);
                  }}
                >
                  新建项
                </Button>,
              ]}
              request={async (params) => {
                const query = buildPageQuery(
                  {
                    ...params,
                    page: params.current,
                    page_size: params.pageSize,
                    dict_type_id: activeType.id,
                  },
                  ['page', 'page_size', 'dict_type_id', 'label', 'value', 'status'],
                  {
                    page: (value) => Number(value ?? 1),
                    page_size: (value) => Number(value ?? 20),
                    dict_type_id: (value) => Number(value),
                    label: (value) => (typeof value === 'string' ? value.trim() : ''),
                    value: (value) => (typeof value === 'string' ? value.trim() : ''),
                  },
                );
                const data = await listDictItems(query);
                return { data: data.items, total: data.total, success: true };
              }}
            />
          )}
        </Splitter.Panel>
      </Splitter>
      <EntityModalForm<TypeFormValues>
        key={`type-${typeEditing?.id ?? 'create'}`}
        open={typeFormOpen}
        title={typeEditing ? '编辑字典类型' : '新建字典类型'}
        width={modalWidthFor(3)}
        labelCol={['编码', '名称', '状态']}
        initialValues={typeEditing ?? { status: 'enabled' }}
        onCancel={() => setTypeFormOpen(false)}
        onFinish={async (values) => {
          try {
            await saveDictType(values, typeEditing?.id);
            message.success(typeEditing ? '已保存' : '已创建');
            setTypeFormOpen(false);
            await loadTypes();
            return true;
          } catch (error) {
            message.error(errorMessage(error));
            return false;
          }
        }}
      >
        <ProFormText name="code" label="编码" rules={[{ required: true }]} />
        <ProFormText name="name" label="名称" rules={[{ required: true }]} />
        <ProFormSelect name="status" label="状态" options={STATUS_OPTIONS} />
      </EntityModalForm>
      <EntityModalForm<ItemFormValues>
        key={`item-${itemEditing?.id ?? 'create'}`}
        open={itemFormOpen}
        title={itemEditing ? '编辑字典项' : '新增字典项'}
        width={modalWidthFor(5)}
        labelCol={['标签', '值', '颜色', '排序', '状态']}
        initialValues={itemEditing ?? { sort: 1, status: 'enabled' }}
        onCancel={() => setItemFormOpen(false)}
        onFinish={async (values) => {
          if (!activeType) return false;
          try {
            await saveDictItem({ ...values, dict_type_id: itemEditing?.dict_type_id ?? activeType.id }, itemEditing?.id);
            message.success(itemEditing ? '已保存' : '已创建');
            setItemFormOpen(false);
            itemAction.current?.reload();
            return true;
          } catch (error) {
            message.error(errorMessage(error));
            return false;
          }
        }}
      >
        <ItemFormFields />
      </EntityModalForm>
    </PageContainer>
  );
}
