import { PlusOutlined, AppstoreOutlined } from '@ant-design/icons';
import type { ActionType, ProColumns } from '@ant-design/pro-components';
import {
  ModalForm,
  ProForm,
  ProFormDependency,
  ProFormDigit,
  ProFormSelect,
  ProFormSwitch,
  ProFormText,
  ProFormTreeSelect,
} from '@ant-design/pro-components';
import { App, Button, Popconfirm, Space, Switch, Tag } from 'antd';
import { useRef, useState } from 'react';
import { TablePage } from '@/components/TablePage';
import { actionColumnWidth } from '@/utils/actionColumnWidth';
import { MODAL_MAX_WIDTH, MODAL_TOP, modalWidthFor } from '@/constants/modalWidth';
import { getIcon, ICONS } from '@/constants/icons';
import { formLabelWidth } from '@/utils/formLabelWidth';
import { MENU_TYPE_ENUM, STATUS_ENUM } from '@/constants/status';
import { listAPIOptions } from '@/services/system/api';
import { createMenu, deleteMenu, listMenus, updateMenu, type Menu, type MenuInput } from '@/services/system/menu';
import { errorMessage } from '@/utils/error';
import { findTreePath, type TreeSelectOption } from '@/utils/tree';

interface MenuFormValues {
  parent_id?: number;
  type: Menu['type'];
  code: string;
  name: string;
  path?: string;
  component?: string;
  perm_code?: string;
  icon?: string;
  sort?: number;
  visible?: boolean;
  status?: boolean;
  api_ids?: number[];
}

interface ApiOption {
  label: string;
  value: number;
}

const TYPE_COLOR: Record<Menu['type'], string> = {
  directory: 'blue',
  menu: 'green',
  button: 'orange',
};

const TYPE_OPTIONS = [
  { label: '目录', value: 'directory' },
  { label: '菜单', value: 'menu' },
  { label: '按钮', value: 'button' },
];

/** 与后端 canParent 对齐：目录可挂任意类型，菜单下只能挂按钮，按钮不能再有子项。 */
function canBeParent(parent: Menu['type'], child: Menu['type']): boolean {
  return parent === 'directory' || (parent === 'menu' && child === 'button');
}

function parentTypeOf(menus: Menu[], id?: number | null): Menu['type'] | undefined {
  if (id == null) return undefined;
  return findTreePath(menus, (menu) => menu.id === id)?.at(-1)?.type;
}

/** 递归构建可选父级树；排除自身及其整棵子树，避免把节点挂到自己的后代下。 */
function toParentOptions(menus: Menu[], type: Menu['type'], selfId?: number): TreeSelectOption[] {
  return menus.flatMap((menu) => {
    if (menu.id === selfId || !canBeParent(menu.type, type)) return [];
    const children = menu.children?.length
      ? toParentOptions(menu.children, type, selfId)
      : [];
    return [{ label: menu.name, value: menu.id, children: children.length ? children : undefined }];
  });
}

async function fetchMenus() {
  const menus = await listMenus();
  return { data: menus, success: true };
}

/** F-20：关联接口下拉走 /apis/options 远程搜索，keyword 防抖触发，默认仅启用项。 */
async function loadApiOptions(keyword: unknown): Promise<ApiOption[]> {
  const query = new URLSearchParams();
  const kw = typeof keyword === 'string' ? keyword.trim() : '';
  if (kw) query.set('keyword', kw);
  const items = await listAPIOptions(query);
  return items.map((item) => ({ label: item.label, value: item.id }));
}

function MenuStatusSwitch({ record, onChanged }: { record: Menu; onChanged: () => void }) {
  const { message } = App.useApp();
  const [pending, setPending] = useState(false);

  const handleChange = async (next: boolean) => {
    setPending(true);
    try {
      await updateMenu(record.id, {
        parent_id: record.parent_id ?? null,
        type: record.type,
        code: record.code,
        name: record.name,
        path: record.path,
        component: record.component,
        perm_code: record.perm_code,
        icon: record.icon,
        sort: record.sort,
        visible: record.visible,
        status: next ? 'enabled' : 'disabled',
        api_ids: record.api_ids ?? [],
      });
      message.success(next ? '菜单已启用' : '菜单已停用');
      onChanged();
    } catch (error) {
      message.error(errorMessage(error));
    } finally {
      setPending(false);
    }
  };

  return (
    <Switch
      checked={record.status === 'enabled'}
      checkedChildren="启用"
      unCheckedChildren="停用"
      loading={pending}
      onChange={handleChange}
    />
  );
}

function MenuFormModal({
  record,
  parentId,
  menus,
  onClose,
  onSaved,
}: {
  record?: Menu;
  parentId?: number;
  menus: Menu[];
  onClose: () => void;
  onSaved: () => void;
}) {
  const { message } = App.useApp();
  const defaultType: Menu['type'] =
    record?.type ?? (parentTypeOf(menus, parentId) === 'menu' ? 'button' : 'menu');
  const [type, setType] = useState<Menu['type']>(defaultType);
  const [form] = ProForm.useForm<MenuFormValues>();

  const handleFinish = async (values: MenuFormValues) => {
    const body: MenuInput = {
      parent_id: values.parent_id ?? null,
      type: values.type,
      code: values.code.trim(),
      name: values.name.trim(),
      path: values.path?.trim() ?? '',
      component: values.component?.trim() ?? '',
      perm_code: values.perm_code?.trim() ?? '',
      icon: values.icon?.trim() ?? '',
      sort: Number(values.sort ?? 0),
      visible: values.visible !== false,
      status: values.status === false ? 'disabled' : 'enabled',
      api_ids: values.api_ids ?? [],
    };
    try {
      if (record) {
        await updateMenu(record.id, body);
        message.success('菜单已更新');
      } else {
        await createMenu(body);
        message.success('菜单已创建');
      }
      onSaved();
      return true;
    } catch (error) {
      message.error(errorMessage(error));
      return false;
    }
  };

  return (
    <ModalForm<MenuFormValues>
      open
      form={form}
      title={record ? '编辑菜单' : '新建菜单'}
      layout="horizontal"
      labelAlign="right"
      labelCol={{ flex: formLabelWidth(['类型', '上级菜单', '菜单编码', '菜单名称', '路由路径', '前端组件', '权限标识', '图标名称', '排序', '菜单可见', '关联接口', '状态']) }}
      wrapperCol={{ flex: 'auto' }}
      modalProps={{
        destroyOnHidden: true,
        style: { top: MODAL_TOP },
        width: modalWidthFor(12),
        styles: { body: { maxWidth: MODAL_MAX_WIDTH } },
      }}
      initialValues={{
        parent_id: record?.parent_id ?? parentId,
        type: defaultType,
        code: record?.code,
        name: record?.name,
        path: record?.path,
        component: record?.component,
        perm_code: record?.perm_code,
        icon: record?.icon,
        sort: record?.sort ?? 0,
        visible: record ? record.visible : true,
        status: record ? record.status === 'enabled' : true,
        api_ids: record?.api_ids ?? [],
      }}
      onOpenChange={(visible) => {
        if (!visible) onClose();
      }}
      onFinish={handleFinish}
    >
      <ProFormSelect
        name="type"
        label="类型"
        options={TYPE_OPTIONS}
        rules={[{ required: true, message: '请选择类型' }]}
        fieldProps={{
          onChange: (value: Menu['type']) => {
            setType(value);
            const selected = form.getFieldValue('parent_id') as number | undefined;
            const parentType = parentTypeOf(menus, selected);
            if (parentType && !canBeParent(parentType, value)) {
              form.setFieldValue('parent_id', undefined);
            }
          },
        }}
      />
      <ProFormTreeSelect
        name="parent_id"
        label="上级菜单"
        placeholder="留空表示顶级"
        params={{ type }}
        request={async (params) =>
          toParentOptions(menus, (params as { type?: Menu['type'] }).type ?? type, record?.id)
        }
        fieldProps={{
          allowClear: true,
          showSearch: true,
          treeNodeFilterProp: 'label',
          treeDefaultExpandAll: true,
        }}
      />
      <ProFormText
        name="code"
        label="菜单编码"
        placeholder="如 system_user_create"
        rules={[
          { required: true, message: '请输入菜单编码' },
          { pattern: /^[a-z][a-z0-9_:.-]{1,99}$/, message: '以小写字母开头，仅含小写字母、数字或 _ : . -' },
        ]}
      />
      <ProFormText
        name="name"
        label="菜单名称"
        rules={[{ required: true, message: '请输入菜单名称' }]}
      />
      <ProFormDependency name={['type']}>
        {({ type: current }) =>
          current === 'button' ? (
            <ProFormText
              name="perm_code"
              label="权限标识"
              placeholder="如 system:user:create"
              rules={[{ required: true, message: '按钮必须填写权限标识' }]}
            />
          ) : (
            <>
              <ProFormText
                name="path"
                label="路由路径"
                placeholder="如 /system/users"
                extra={current === 'directory' ? '目录可不填路径' : undefined}
                rules={current === 'menu' ? [{ required: true, message: '菜单必须填写路由路径' }] : []}
              />
              <ProFormText
                name="component"
                label="前端组件"
                placeholder="如 System/User"
                rules={current === 'menu' ? [{ required: true, message: '菜单必须填写前端组件' }] : []}
              />
              <ProFormSelect
                name="icon"
                label="图标名称"
                placeholder="从图标白名单中选择"
                options={Object.keys(ICONS)}
                showSearch
                allowClear
                fieldProps={{
                  optionFilterProp: 'value',
                  optionRender: (option) => {
                    const Icon = getIcon(String(option.value)) ?? AppstoreOutlined;
                    return (
                      <Space size={8}>
                        <Icon />
                        <span>{option.value}</span>
                      </Space>
                    );
                  },
                }}
              />
            </>
          )
        }
      </ProFormDependency>
      <ProFormDigit name="sort" label="排序" width="xs" min={0} fieldProps={{ precision: 0 }} />
      <ProFormSelect
        name="api_ids"
        label="关联接口"
        mode="multiple"
        showSearch
        request={(params) => loadApiOptions(params.keyWords)}
        fieldProps={{ debounceTime: 300, filterOption: false }}
        placeholder="输入路径 / 名称搜索接口"
      />
      <ProFormSwitch name="visible" label="菜单可见" checkedChildren="显示" unCheckedChildren="隐藏" />
      <ProFormSwitch name="status" label="状态" checkedChildren="启用" unCheckedChildren="停用" />
    </ModalForm>
  );
}

export default function MenuPage() {
  const actionRef = useRef<ActionType | null>(null);
  const { message } = App.useApp();
  const [menus, setMenus] = useState<Menu[]>([]);
  const [form, setForm] = useState<{ open: boolean; record?: Menu; parentId?: number }>({
    open: false,
  });

  const removeMenu = async (id: number) => {
    try {
      await deleteMenu(id);
      message.success('菜单已删除');
      actionRef.current?.reload();
    } catch (error) {
      message.error(errorMessage(error));
    }
  };

  const columns: ProColumns<Menu>[] = [
    {
      title: '名称',
      dataIndex: 'name',
      width: 200,
      render: (_, record) => <span>{record.name}</span>,
    },
    {
      title: '类型',
      dataIndex: 'type',
      width: 90,
      valueEnum: MENU_TYPE_ENUM,
      render: (_, record) => (
        <Tag color={TYPE_COLOR[record.type]}>{MENU_TYPE_ENUM[record.type].text}</Tag>
      ),
    },
    { title: '编码', dataIndex: 'code', width: 200, copyable: true },
    { title: '路由路径', dataIndex: 'path', width: 200, ellipsis: true },
    { title: '组件', dataIndex: 'component', width: 160, ellipsis: true },
    { title: '权限标识', dataIndex: 'perm_code', width: 180, ellipsis: true },
    { title: '图标', dataIndex: 'icon', width: 140 },
    { title: '排序', dataIndex: 'sort', width: 80 },
    {
      title: '可见',
      dataIndex: 'visible',
      width: 80,
      render: (_, record) => (record.visible ? <Tag color="green">显示</Tag> : <Tag>隐藏</Tag>),
    },
    {
      title: '状态',
      dataIndex: 'status',
      width: 100,
      valueEnum: STATUS_ENUM,
      render: (_, record) => (
        <MenuStatusSwitch record={record} onChanged={() => actionRef.current?.reload()} />
      ),
    },
    {
      title: '操作',
      valueType: 'option',
      fixed: 'right',
      width: actionColumnWidth(['新建子项', '编辑', '删除']),
      render: (_, record) => [
        ...(record.type === 'button'
          ? []
          : [
              <Button
                key="create"
                type="link"
                size="small"
                onClick={() => setForm({ open: true, parentId: record.id })}
              >
                新建子项
              </Button>,
            ]),
        <Button
          key="edit"
          type="link"
          size="small"
          onClick={() => setForm({ open: true, record })}
        >
          编辑
        </Button>,
        <Popconfirm
          key="delete"
          title="删除该菜单？"
          okText="删除"
          cancelText="取消"
          okButtonProps={{ danger: true }}
          onConfirm={() => removeMenu(record.id)}
        >
          <Button type="link" size="small" danger>
            删除
          </Button>
        </Popconfirm>,
      ],
    },
  ];

  return (
    <TablePage<Menu>
      table={{
        actionRef,
        columns,
        search: false,
        pagination: false,
        request: async () => {
          const result = await fetchMenus();
          setMenus(result.data);
          return result;
        },
        onRequestError: (error) => message.error(error.message),
        expandable: { defaultExpandAllRows: true },
        toolBarRender: () => [
          <Button
            key="create"
            type="primary"
            icon={<PlusOutlined />}
            onClick={() => setForm({ open: true })}
          >
            新建菜单
          </Button>,
        ],
      }}
    >
      {form.open && (
        <MenuFormModal
          record={form.record}
          parentId={form.parentId}
          menus={menus}
          onClose={() => setForm({ open: false })}
          onSaved={() => {
            setForm({ open: false });
            actionRef.current?.reload();
          }}
        />
      )}
    </TablePage>
  );
}
