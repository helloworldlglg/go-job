import { Button, Card, Descriptions, Form, Input, Space, Tag, Typography, message } from 'antd';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useNavigate } from 'react-router-dom';
import { changePassword, currentUser, listGroups } from '../api/admin';
import { getErrorMessage } from '../lib/api-error';
import { useLocaleText } from '../locales';
import { useAuthStore } from '../stores/auth';

export function ProfilePage() {
  const t = useLocaleText();
  const [form] = Form.useForm<{ password: string }>();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const authUser = useAuthStore((state) => state.user);
  const authCsrfToken = useAuthStore((state) => state.csrfToken);
  const token = useAuthStore((state) => state.token);
  const setSession = useAuthStore((state) => state.setSession);
  const setUser = useAuthStore((state) => state.setUser);
  const clearSession = useAuthStore((state) => state.clear);
  const { data: me, refetch, isFetching } = useQuery({
    queryKey: ['me'],
    queryFn: currentUser,
    onSuccess: (current) => {
      setSession(token, current.csrfToken);
      setUser(current);
    }
  });
  const { data: groups = [] } = useQuery({
    queryKey: ['job-groups', 'permission-options'],
    queryFn: () => listGroups()
  });
  const user = me ?? (authUser ? {
    username: authUser.username,
    role: authUser.role,
    permission: authUser.permission,
    csrfToken: authCsrfToken,
    createdAt: undefined,
    updatedAt: undefined
  } : undefined);
  const permissionIds = user?.permission
    ? user.permission.split(',').map((item) => item.trim()).filter(Boolean)
    : [];
  const permissionSummary = permissionIds.length === 0 ? t.allExecutors : t.scopedExecutors(permissionIds.length);
  const mutation = useMutation({
    mutationFn: changePassword,
    onSuccess: (result) => {
      message.success(result.summary || t.passwordUpdatedRelogin);
      form.resetFields();
      clearSession();
      queryClient.clear();
      navigate('/login', { replace: true });
    },
    onError: (error) => {
      message.error(getErrorMessage(error, t.changePasswordFailed));
    }
  });
  return (
    <>
      <Typography.Title level={3}>{t.profile}</Typography.Title>
      <Card title={t.currentAccount} className="profile-card">
        <Space style={{ marginBottom: 16 }}>
          <Button onClick={() => void refetch()} loading={isFetching}>
            {t.refreshProfile}
          </Button>
        </Space>
        <Space direction="vertical" size={8} style={{ marginBottom: 16, width: '100%' }}>
          <Space wrap>
            <Tag color={user?.role === 1 ? 'blue' : 'default'}>{user?.role === 1 ? t.adminRole : t.userRole}</Tag>
            <Tag color={permissionIds.length === 0 ? 'green' : 'blue'}>{permissionSummary}</Tag>
            <Tag color={user?.csrfToken ? 'processing' : 'default'}>{user?.csrfToken ? t.csrfReady : t.csrfMissing}</Tag>
          </Space>
          <Typography.Text type="secondary">
            {permissionIds.length === 0 ? t.currentAccountAccessAll : t.currentAccountAccessScoped(permissionIds.length)}
          </Typography.Text>
          <Typography.Text type="secondary">
            {t.createdUpdatedCsrfSummary(user?.createdAt || '-', user?.updatedAt || '-', user?.csrfToken ? `${user.csrfToken.slice(0, 8)}...` : t.csrfMissingShort)}
          </Typography.Text>
        </Space>
        <Descriptions column={1} size="small">
          <Descriptions.Item label={t.userNameLabel}>{user?.username || '-'}</Descriptions.Item>
          <Descriptions.Item label={t.sessionStatus}>
            <Tag color={isFetching ? 'processing' : 'green'}>{isFetching ? t.sessionRefreshing : t.sessionReady}</Tag>
          </Descriptions.Item>
          <Descriptions.Item label={t.role}>
            {user?.role === 1 ? <Tag color="blue">{t.adminRole}</Tag> : <Tag>{t.userRole}</Tag>}
          </Descriptions.Item>
          <Descriptions.Item label={t.permissionScope}>
            <Space direction="vertical" size={8}>
              <Tag color={permissionIds.length === 0 ? 'green' : 'blue'}>{permissionSummary}</Tag>
              <Typography.Text type="secondary">
                {user?.role === 1 ? t.permissionGlobalLabel : t.permissionScopeLabel}
              </Typography.Text>
              {permissionIds.length > 0 ? (
                <Space wrap>
                  {permissionIds.map((id) => {
                    const group = groups.find((item) => String(item.id) === id);
                    const label = group ? `${group.title} (ID ${id})` : t.executorIdTag(id);
                    return <Tag key={id}>{label}</Tag>;
                  })}
                </Space>
              ) : null}
            </Space>
          </Descriptions.Item>
          <Descriptions.Item label={t.createdTime}>{user?.createdAt || '-'}</Descriptions.Item>
          <Descriptions.Item label={t.updatedTime}>{user?.updatedAt || '-'}</Descriptions.Item>
          <Descriptions.Item label={t.csrfTokenLabel}>
            <Typography.Text copyable code>{user?.csrfToken || '-'}</Typography.Text>
          </Descriptions.Item>
        </Descriptions>
      </Card>
      <Card title={t.changePassword} className="profile-card">
        <Form form={form} layout="vertical" onFinish={({ password }) => mutation.mutate(password)}>
          <Form.Item name="password" label={t.newPassword} rules={[{ required: true, min: 8 }]}>
            <Input.Password autoComplete="new-password" />
          </Form.Item>
          <Button type="primary" htmlType="submit" loading={mutation.isPending}>
            {t.saveChanges}
          </Button>
        </Form>
      </Card>
    </>
  );
}
