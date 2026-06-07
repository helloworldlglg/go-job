import { PlusOutlined, ReloadOutlined, SearchOutlined } from '@ant-design/icons';
import { Button, Card, Form, Input, Modal, Popconfirm, Select, Space, Table, Tag, Typography, message } from 'antd';
import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useNavigate } from 'react-router-dom';
import { User, UserListFilters, currentUser, deleteUser, getUser, listGroups, listUsers, saveUser } from '../api/admin';
import { getErrorMessage } from '../lib/api-error';
import { useAuthStore } from '../stores/auth';

type UserFormValues = Omit<User, 'permission'> & {
  permissionIds?: string[];
};

function splitPermission(permission: string) {
  return permission
    .split(',')
    .map((part) => part.trim())
    .filter(Boolean);
}

export function normalizePermission(permissionIds?: string[]) {
  if (!permissionIds || permissionIds.length === 0) {
    return '';
  }
  return Array.from(new Set(permissionIds.map((value) => value.trim()).filter(Boolean))).join(',');
}

function renderPermissionTags(permission: string, groups: { id?: number; title: string }[]) {
  const ids = splitPermission(permission);
  if (ids.length === 0) {
    return <Tag color="green">全部执行器</Tag>;
  }
  return (
    <Space wrap>
      {ids.map((id) => {
        const group = groups.find((item) => String(item.id) === id);
        const label = group ? `${group.title} (ID ${id})` : `执行器 ID ${id}`;
        return <Tag key={id}>{label}</Tag>;
      })}
    </Space>
  );
}

export function toUserPayload(values: UserFormValues): User {
  return {
    id: values.id,
    username: values.username,
    password: values.password,
    role: values.role,
    permission: normalizePermission(values.permissionIds)
  };
}

export function UsersPage() {
  const [open, setOpen] = useState(false);
  const [editingUser, setEditingUser] = useState<User>();
  const [filters, setFilters] = useState<UserListFilters>({});
  const [form] = Form.useForm<UserFormValues>();
  const [filterForm] = Form.useForm<UserListFilters>();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const currentUsername = useAuthStore((state) => state.user?.username);
  const csrfToken = useAuthStore((state) => state.csrfToken);
  const setSession = useAuthStore((state) => state.setSession);
  const setUser = useAuthStore((state) => state.setUser);
  const clearSession = useAuthStore((state) => state.clear);
  const { data = [] } = useQuery({ queryKey: ['users', filters], queryFn: () => listUsers(filters) });
  const { data: groups = [] } = useQuery({ queryKey: ['job-groups', 'permission-options'], queryFn: () => listGroups() });
  const mutation = useMutation({
    mutationFn: saveUser,
    onSuccess: async (_, variables) => {
      queryClient.invalidateQueries({ queryKey: ['users'] });
      if (variables.username === currentUsername) {
        const me = await currentUser();
        setSession(useAuthStore.getState().token, me.csrfToken || csrfToken);
        setUser(me);
      }
    },
    onError: (error) => message.error(getErrorMessage(error, '保存用户失败'))
  });
  const loadUserMutation = useMutation({
    mutationFn: getUser,
    onError: (error) => message.error(getErrorMessage(error, '加载用户详情失败'))
  });
  const deleteMutation = useMutation({
    mutationFn: deleteUser,
    onSuccess: (_, deletedUserId) => {
      queryClient.invalidateQueries({ queryKey: ['users'] });
      const deletedUser = data.find((item) => item.id === deletedUserId);
      if (deletedUser?.username === currentUsername) {
        clearSession();
        queryClient.clear();
        navigate('/login', { replace: true });
      }
    },
    onError: (error) => message.error(getErrorMessage(error, '删除用户失败'))
  });
  const applyFilters = (values: UserListFilters) => {
    setFilters({
      username: values.username?.trim() || undefined,
      role: values.role
    });
  };
  const resetFilters = () => {
    filterForm.resetFields();
    setFilters({});
  };
  const openEditor = (user?: User) => {
    setEditingUser(user);
    form.setFieldsValue(user ? { ...user, password: '', permissionIds: splitPermission(user.permission) } : { username: '', password: '', role: 0, permissionIds: [] });
    setOpen(true);
  };
  const openEditorByID = async (id: number) => {
    const user = await loadUserMutation.mutateAsync(id);
    setEditingUser(user);
    form.setFieldsValue({ ...user, password: '', permissionIds: splitPermission(user.permission) });
    setOpen(true);
  };
  const closeEditor = () => {
    setOpen(false);
    setEditingUser(undefined);
    form.resetFields();
  };

  const renderPermissionSummary = (permission: string) => {
    const ids = splitPermission(permission);
    if (ids.length === 0) {
      return '全部执行器';
    }
    return `指定 ${ids.length} 个执行器`;
  };
  return (
    <>
      <div className="page-title">
        <Typography.Title level={3}>用户权限</Typography.Title>
        <Button icon={<PlusOutlined />} type="primary" onClick={() => openEditor()}>新增用户</Button>
      </div>
      <Card>
        <Form form={filterForm} layout="inline" onFinish={applyFilters} className="table-toolbar">
          <Form.Item name="username" label="用户名">
            <Input allowClear aria-label="搜索用户" placeholder="用户名" />
          </Form.Item>
          <Form.Item name="role" label="角色">
            <Select
              allowClear
              aria-label="筛选用户角色"
              placeholder="全部角色"
              options={[
                { value: 1, label: '管理员' },
                { value: 0, label: '普通用户' }
              ]}
              style={{ width: 140 }}
            />
          </Form.Item>
          <Form.Item>
            <Space>
              <Button icon={<SearchOutlined />} type="primary" htmlType="submit">搜索</Button>
              <Button icon={<ReloadOutlined />} onClick={resetFilters}>重置</Button>
            </Space>
          </Form.Item>
        </Form>
        <Table rowKey="username" dataSource={data} columns={[
          { title: '用户 ID', dataIndex: 'id', width: 96 },
          {
            title: '账号',
            render: (_, record) => (
              <Space direction="vertical" size={4}>
                <Typography.Text>{record.username}</Typography.Text>
                <Space wrap>
                  {record.role === 1 ? <Tag color="blue">管理员</Tag> : <Tag>普通用户</Tag>}
                  <Tag>{renderPermissionSummary(record.permission)}</Tag>
                </Space>
              </Space>
            )
          },
          {
            title: '角色 / 时间',
            render: (_, record) => (
              <Space direction="vertical" size={4}>
                <Typography.Text>{record.role === 1 ? '管理员账号' : '普通账号'}</Typography.Text>
                <Typography.Text type="secondary">{`创建：${record.createdAt || '-'}`}</Typography.Text>
                <Typography.Text type="secondary">{`更新：${record.updatedAt || '-'}`}</Typography.Text>
              </Space>
            )
          },
          {
            title: '执行器权限',
            dataIndex: 'permission',
            render: (permission: string) => {
              const ids = splitPermission(permission);
              if (ids.length === 0) {
                return (
                  <Space direction="vertical" size={4}>
                    <Tag color="green">全部执行器</Tag>
                    <Typography.Text type="secondary">当前账号可访问所有执行器。</Typography.Text>
                  </Space>
                );
              }
              return (
                <Space direction="vertical" size={4}>
                  <Typography.Text type="secondary">{`指定 ${ids.length} 个执行器`}</Typography.Text>
                  <Typography.Text type="secondary">当前账号仅可访问下列执行器。</Typography.Text>
                  <Space wrap>
                    {ids.map((id) => {
                      const group = groups.find((item) => String(item.id) === id);
                      const label = group ? `${group.title} (ID ${id})` : `执行器 ID ${id}`;
                      return <Tag key={id}>{label}</Tag>;
                    })}
                  </Space>
                </Space>
              );
            }
          },
          {
            title: '操作',
            render: (_, record) => (
              <Space>
                <Button type="link" loading={loadUserMutation.isPending && loadUserMutation.variables === record.id} onClick={() => record.id && openEditorByID(record.id)}>编辑</Button>
                <Popconfirm title="删除用户" description="删除后不可恢复" onConfirm={() => record.id && deleteMutation.mutate(record.id, { onSuccess: () => message.success('已删除') })}>
                  <Button type="link" danger>删除</Button>
                </Popconfirm>
              </Space>
            )
          }
        ]} />
      </Card>
      <Modal
        title={editingUser ? '编辑用户' : '新增用户'}
        open={open}
        onCancel={closeEditor}
        onOk={() => form.submit()}
        confirmLoading={mutation.isPending || loadUserMutation.isPending}
        okButtonProps={{ 'data-testid': 'user-editor-submit' }}
      >
        <Form
          form={form}
          layout="vertical"
          onFinish={(values) => mutation.mutate(toUserPayload(values), { onSuccess: closeEditor })}
          initialValues={{ role: 0, permissionIds: [] }}
        >
          <Form.Item name="id" hidden><Input /></Form.Item>
          <Form.Item name="username" label="用户名" rules={[{ required: true }]}><Input data-testid="user-editor-username" disabled={Boolean(editingUser)} /></Form.Item>
          {editingUser ? (
            <Form.Item label="当前账号概览">
              <Space direction="vertical" size={8} style={{ width: '100%' }}>
                <Space wrap>
                  {editingUser.role === 1 ? <Tag color="blue">管理员</Tag> : <Tag>普通用户</Tag>}
                  <Tag>{renderPermissionSummary(editingUser.permission)}</Tag>
                </Space>
                <Space direction="vertical" size={4}>
                  <Typography.Text>{editingUser.username}</Typography.Text>
                  <Typography.Text type="secondary">
                    {editingUser.role === 1 ? '当前账号拥有管理员全局权限。' : '当前账号受执行器权限范围限制。'}
                  </Typography.Text>
                </Space>
                <Typography.Text type="secondary">{renderPermissionSummary(editingUser.permission)}</Typography.Text>
                {renderPermissionTags(editingUser.permission, groups)}
                <Space direction="vertical" size={4}>
                  <Typography.Text type="secondary">{`创建时间：${editingUser.createdAt || '-'}`}</Typography.Text>
                  <Typography.Text type="secondary">{`更新时间：${editingUser.updatedAt || '-'}`}</Typography.Text>
                </Space>
              </Space>
            </Form.Item>
          ) : null}
          <Form.Item
            name="password"
            label={editingUser ? '重置密码' : '初始密码'}
            rules={editingUser ? [{ min: 8 }] : [{ required: true, min: 8 }]}
          >
            <Input.Password placeholder={editingUser ? '留空则不修改密码' : undefined} />
          </Form.Item>
          <Form.Item
            name="role"
            label="角色"
            rules={[{ required: true }]}
          >
            <Select
              options={[
                { value: 1, label: '管理员' },
                { value: 0, label: '普通用户' }
              ]}
            />
          </Form.Item>
          <Form.Item name="permissionIds" label="执行器权限">
            <Select
              mode="multiple"
              allowClear
              placeholder="空表示不限制"
              optionFilterProp="label"
              options={groups.map((group) => ({
                value: String(group.id),
                label: `${group.title} (ID ${group.id})`
              }))}
            />
          </Form.Item>
          <Form.Item noStyle shouldUpdate={(prev, next) => prev.role !== next.role || prev.permissionIds !== next.permissionIds}>
            {({ getFieldValue }) => {
              const role = getFieldValue('role');
              const permissionIds = (getFieldValue('permissionIds') as string[] | undefined) ?? [];
              const summary = permissionIds.length === 0 ? '全部执行器' : `指定 ${permissionIds.length} 个执行器`;
              return (
                <Form.Item label="权限摘要">
                  <Space direction="vertical" size={4} style={{ width: '100%' }}>
                    <Typography.Text>{role === 1 ? '管理员账号' : '普通账号'}</Typography.Text>
                    <Typography.Text type="secondary">
                      {role === 1 ? '管理员默认可管理所有执行器与用户配置。' : `当前设置为 ${summary}。`}
                    </Typography.Text>
                  </Space>
                </Form.Item>
              );
            }}
          </Form.Item>
        </Form>
      </Modal>
    </>
  );
}
