import { Button, Card, Descriptions, Form, Input, Space, Tag, Typography, message } from 'antd';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useNavigate } from 'react-router-dom';
import { changePassword, currentUser, listGroups } from '../api/admin';
import { getErrorMessage } from '../lib/api-error';
import { useAuthStore } from '../stores/auth';

export function ProfilePage() {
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
  const permissionSummary = permissionIds.length === 0 ? '全部执行器' : `指定 ${permissionIds.length} 个执行器`;
  const mutation = useMutation({
    mutationFn: changePassword,
    onSuccess: () => {
      message.success('密码已更新，请重新登录');
      form.resetFields();
      clearSession();
      queryClient.clear();
      navigate('/login', { replace: true });
    },
    onError: (error) => {
      message.error(getErrorMessage(error, '修改密码失败'));
    }
  });
  return (
    <>
      <Typography.Title level={3}>个人信息</Typography.Title>
      <Card title="当前账号" className="profile-card">
        <Space style={{ marginBottom: 16 }}>
          <Button onClick={() => void refetch()} loading={isFetching}>
            刷新资料
          </Button>
        </Space>
        <Space direction="vertical" size={8} style={{ marginBottom: 16, width: '100%' }}>
          <Space wrap>
            <Tag color={user?.role === 1 ? 'blue' : 'default'}>{user?.role === 1 ? '管理员账号' : '普通账号'}</Tag>
            <Tag color={permissionIds.length === 0 ? 'green' : 'blue'}>{permissionSummary}</Tag>
            <Tag color={user?.csrfToken ? 'processing' : 'default'}>{user?.csrfToken ? 'CSRF 已就绪' : 'CSRF 缺失'}</Tag>
          </Space>
          <Typography.Text type="secondary">
            {permissionIds.length === 0 ? '当前账号可访问全部执行器。' : `当前账号可访问 ${permissionIds.length} 个指定执行器。`}
          </Typography.Text>
          <Typography.Text type="secondary">
            {`创建 ${user?.createdAt || '-'} / 更新 ${user?.updatedAt || '-'} / CSRF ${user?.csrfToken ? `${user.csrfToken.slice(0, 8)}...` : '缺失'}`}
          </Typography.Text>
        </Space>
        <Descriptions column={1} size="small">
          <Descriptions.Item label="用户名">{user?.username || '-'}</Descriptions.Item>
          <Descriptions.Item label="角色">
            {user?.role === 1 ? <Tag color="blue">管理员</Tag> : <Tag>普通用户</Tag>}
          </Descriptions.Item>
          <Descriptions.Item label="权限范围">
            <Space direction="vertical" size={8}>
              <Tag color={permissionIds.length === 0 ? 'green' : 'blue'}>{permissionSummary}</Tag>
              {permissionIds.length > 0 ? (
                <Space wrap>
                  {permissionIds.map((id) => {
                    const group = groups.find((item) => String(item.id) === id);
                    const label = group ? `${group.title} (ID ${id})` : `执行器 ID ${id}`;
                    return <Tag key={id}>{label}</Tag>;
                  })}
                </Space>
              ) : null}
            </Space>
          </Descriptions.Item>
          <Descriptions.Item label="创建时间">{user?.createdAt || '-'}</Descriptions.Item>
          <Descriptions.Item label="更新时间">{user?.updatedAt || '-'}</Descriptions.Item>
          <Descriptions.Item label="CSRF Token">
            <Typography.Text copyable code>{user?.csrfToken || '-'}</Typography.Text>
          </Descriptions.Item>
        </Descriptions>
      </Card>
      <Card title="修改密码" className="profile-card">
        <Form form={form} layout="vertical" onFinish={({ password }) => mutation.mutate(password)}>
          <Form.Item name="password" label="新密码" rules={[{ required: true, min: 8 }]}>
            <Input.Password autoComplete="new-password" />
          </Form.Item>
          <Button type="primary" htmlType="submit" loading={mutation.isPending}>
            保存
          </Button>
        </Form>
      </Card>
    </>
  );
}
