import { PlusOutlined, ReloadOutlined, SearchOutlined } from '@ant-design/icons';
import { Button, Card, Form, Input, Modal, Popconfirm, Select, Space, Table, Tag, Typography, message } from 'antd';
import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useNavigate } from 'react-router-dom';
import { User, UserListFilters, currentUser, deleteUser, getUser, listGroups, listUsers, saveUser } from '../api/admin';
import { getErrorMessage } from '../lib/api-error';
import { useLocaleText } from '../locales';
import { useAuthStore } from '../stores/auth';
import { PageHeader } from '../components/PageHeader';
import { buildEmptyTableLocale } from '../components/EmptyTableLocale';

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

function renderPermissionTags(t: ReturnType<typeof useLocaleText>, permission: string, groups: { id?: number; title: string }[]) {
  const ids = splitPermission(permission);
  if (ids.length === 0) {
    return <Tag color="green">{t.allExecutors}</Tag>;
  }
  return (
    <Space wrap>
      {ids.map((id) => {
        const group = groups.find((item) => String(item.id) === id);
        const label = group ? `${group.title} (ID ${id})` : t.executorIdTag(id);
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
  const t = useLocaleText();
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
  const adminCount = data.filter((user) => user.role === 1).length;
  const normalCount = data.length - adminCount;
  const globalPermissionCount = data.filter((user) => splitPermission(user.permission).length === 0).length;
  const scopedPermissionCount = data.length - globalPermissionCount;
  const mutation = useMutation({
    mutationFn: saveUser,
    onSuccess: async (result, variables) => {
      queryClient.invalidateQueries({ queryKey: ['users'] });
      message.success(result.summary || t.saveSuccess);
      closeEditor();
      if (variables.username === currentUsername) {
        const me = await currentUser();
        setSession(useAuthStore.getState().token, me.csrfToken || csrfToken);
        setUser(me);
      }
    },
    onError: (error) => message.error(getErrorMessage(error, t.saveUserFailed))
  });
  const loadUserMutation = useMutation({
    mutationFn: getUser,
    onError: (error) => message.error(getErrorMessage(error, t.loadUserDetailFailed))
  });
  const deleteMutation = useMutation({
    mutationFn: deleteUser,
    onSuccess: (result, deletedUserId) => {
      queryClient.invalidateQueries({ queryKey: ['users'] });
      message.success(result.summary || t.deleteSuccess);
      const deletedUser = data.find((item) => item.id === deletedUserId);
      if (deletedUser?.username === currentUsername) {
        clearSession();
        queryClient.clear();
        navigate('/login', { replace: true });
      }
    },
    onError: (error) => message.error(getErrorMessage(error, t.deleteUserFailed))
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
      return t.allExecutors;
    }
    return t.scopedExecutors(ids.length);
  };
  return (
    <>
      <PageHeader
        title={t.usersPageTitle}
        breadcrumbs={[{ key: 'home', title: t.breadcrumbHome }, { key: 'users', title: t.usersPageTitle }]}
        extra={<Button icon={<PlusOutlined />} type="primary" onClick={() => openEditor()}>{t.createUser}</Button>}
      />
      <Card>
        <Form form={filterForm} layout="inline" onFinish={applyFilters} className="table-toolbar">
          <Form.Item name="username" label={t.username}>
            <Input allowClear aria-label={t.username} placeholder={t.username} />
          </Form.Item>
          <Form.Item name="role" label={t.role}>
            <Select
              allowClear
              aria-label={t.role}
              placeholder={t.allRoles}
              options={[
                { value: 1, label: t.adminRole },
                { value: 0, label: t.userRole }
              ]}
              style={{ width: 140 }}
            />
          </Form.Item>
          <Form.Item>
            <Space>
              <Button icon={<SearchOutlined />} type="primary" htmlType="submit">{t.search}</Button>
              <Button icon={<ReloadOutlined />} onClick={resetFilters}>{t.reset}</Button>
            </Space>
          </Form.Item>
        </Form>
        <Space direction="vertical" size={4} style={{ marginBottom: 16 }}>
          <Typography.Text type="secondary">
            {data.length > 0 ? t.matchedUsersCount(data.length) : t.totalUsers(0)}
          </Typography.Text>
          <Typography.Text type="secondary">
            {t.adminUserSummary(adminCount, normalCount)}
          </Typography.Text>
          <Typography.Text type="secondary">
            {t.permissionScopeSummary(globalPermissionCount, scopedPermissionCount)}
          </Typography.Text>
        </Space>
        <Table rowKey="username" dataSource={data} pagination={{ pageSize: 10, showSizeChanger: true }} locale={buildEmptyTableLocale(t.noUsersData)} columns={[
          { title: t.userId, dataIndex: 'id', width: 96 },
          {
            title: t.account,
            render: (_, record) => (
              <Space direction="vertical" size={4}>
                <Typography.Text>{record.username}</Typography.Text>
                <Space wrap>
                  {record.role === 1 ? <Tag color="blue">{t.adminRole}</Tag> : <Tag>{t.userRole}</Tag>}
                  <Tag>{renderPermissionSummary(record.permission)}</Tag>
                </Space>
              </Space>
            )
          },
          {
            title: t.roleTime,
            render: (_, record) => (
              <Space direction="vertical" size={4}>
                <Typography.Text>{record.role === 1 ? t.adminAccount : t.normalAccount}</Typography.Text>
                <Typography.Text type="secondary">{t.createdAtText(record.createdAt)}</Typography.Text>
                <Typography.Text type="secondary">{t.updatedAtText(record.updatedAt)}</Typography.Text>
              </Space>
            )
          },
          {
            title: t.executorPermission,
            dataIndex: 'permission',
            render: (permission: string) => {
              const ids = splitPermission(permission);
              if (ids.length === 0) {
                return (
                  <Space direction="vertical" size={4}>
                    <Tag color="green">{t.allExecutors}</Tag>
                    <Typography.Text type="secondary">{t.allExecutorsAccess}</Typography.Text>
                  </Space>
                );
              }
              return (
                <Space direction="vertical" size={4}>
                  <Typography.Text type="secondary">{t.scopedExecutors(ids.length)}</Typography.Text>
                  <Typography.Text type="secondary">{t.scopedExecutorsAccess}</Typography.Text>
                  <Space wrap>
                    {ids.map((id) => {
                      const group = groups.find((item) => String(item.id) === id);
                      const label = group ? `${group.title} (ID ${id})` : t.executorIdTag(id);
                      return <Tag key={id}>{label}</Tag>;
                    })}
                  </Space>
                </Space>
              );
            }
          },
          {
            title: t.actions,
            render: (_, record) => (
              <Space>
                <Button type="link" loading={loadUserMutation.isPending && loadUserMutation.variables === record.id} onClick={() => record.id && openEditorByID(record.id)}>{t.edit}</Button>
                <Popconfirm title={t.delete} description={t.deleteIrreversible} onConfirm={() => record.id && deleteMutation.mutate(record.id)}>
                  <Button type="link" danger>{t.delete}</Button>
                </Popconfirm>
              </Space>
            )
          }
        ]} />
      </Card>
      <Modal
        title={editingUser ? t.editUser : t.createUser}
        open={open}
        onCancel={closeEditor}
        onOk={() => form.submit()}
        confirmLoading={mutation.isPending || loadUserMutation.isPending}
        okButtonProps={{ 'data-testid': 'user-editor-submit' }}
      >
        <Form
          form={form}
          layout="vertical"
          onFinish={(values) => mutation.mutate(toUserPayload(values))}
          initialValues={{ role: 0, permissionIds: [] }}
        >
          <Form.Item name="id" hidden><Input /></Form.Item>
          <Form.Item name="username" label={t.username} rules={[{ required: true }]}><Input data-testid="user-editor-username" disabled={Boolean(editingUser)} /></Form.Item>
          {editingUser ? (
            <Form.Item label={t.currentAccountOverview}>
              <Space direction="vertical" size={8} style={{ width: '100%' }}>
                <Space wrap>
                  {editingUser.role === 1 ? <Tag color="blue">{t.adminRole}</Tag> : <Tag>{t.userRole}</Tag>}
                  <Tag>{renderPermissionSummary(editingUser.permission)}</Tag>
                </Space>
                <Space direction="vertical" size={4}>
                  <Typography.Text>{editingUser.username}</Typography.Text>
                  <Typography.Text type="secondary">
                    {editingUser.role === 1 ? t.permissionGlobalLabel : t.permissionScopeLabel}
                  </Typography.Text>
                </Space>
                <Typography.Text type="secondary">{renderPermissionSummary(editingUser.permission)}</Typography.Text>
                {renderPermissionTags(t, editingUser.permission, groups)}
                <Space direction="vertical" size={4}>
                  <Typography.Text type="secondary">{t.createdTimeText(editingUser.createdAt)}</Typography.Text>
                  <Typography.Text type="secondary">{t.updatedTimeText(editingUser.updatedAt)}</Typography.Text>
                </Space>
              </Space>
            </Form.Item>
          ) : null}
          <Form.Item
            name="password"
            label={editingUser ? t.resetPassword : t.initialPassword}
            rules={editingUser ? [{ min: 8 }] : [{ required: true, min: 8 }]}
          >
            <Input.Password placeholder={editingUser ? t.keepPasswordEmpty : undefined} />
          </Form.Item>
          <Form.Item
            name="role"
            label={t.role}
            rules={[{ required: true }]}
          >
            <Select
              options={[
                { value: 1, label: t.adminRole },
                { value: 0, label: t.userRole }
              ]}
            />
          </Form.Item>
          <Form.Item name="permissionIds" label={t.executorPermission}>
            <Select
              mode="multiple"
              allowClear
              placeholder={t.noRestriction}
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
              const summary = permissionIds.length === 0 ? t.allExecutors : t.scopedExecutors(permissionIds.length);
              return (
                <Form.Item label={t.permissionSummary}>
                  <Space direction="vertical" size={4} style={{ width: '100%' }}>
                    <Typography.Text>{role === 1 ? t.adminAccount : t.normalAccount}</Typography.Text>
                    <Typography.Text type="secondary">
                      {role === 1 ? t.adminManagesAll : t.currentSettingSummary(summary)}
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
