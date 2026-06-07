import { Button, Card, Descriptions, Form, Input, Tag, Typography, message } from 'antd';
import { useMutation } from '@tanstack/react-query';
import { changePassword } from '../api/admin';
import { getErrorMessage } from '../lib/api-error';
import { useAuthStore } from '../stores/auth';

export function ProfilePage() {
  const [form] = Form.useForm<{ password: string }>();
  const user = useAuthStore((state) => state.user);
  const csrfToken = useAuthStore((state) => state.csrfToken);
  const permissionIds = user?.permission
    ? user.permission.split(',').map((item) => item.trim()).filter(Boolean)
    : [];
  const mutation = useMutation({
    mutationFn: changePassword,
    onSuccess: () => {
      message.success('密码已更新');
      form.resetFields();
    },
    onError: (error) => {
      message.error(getErrorMessage(error, '修改密码失败'));
    }
  });
  return (
    <>
      <Typography.Title level={3}>个人信息</Typography.Title>
      <Card title="当前账号" className="profile-card">
        <Descriptions column={1} size="small">
          <Descriptions.Item label="用户名">{user?.username || '-'}</Descriptions.Item>
          <Descriptions.Item label="角色">
            {user?.role === 1 ? <Tag color="blue">管理员</Tag> : <Tag>普通用户</Tag>}
          </Descriptions.Item>
          <Descriptions.Item label="权限范围">
            {permissionIds.length === 0 ? (
              <Tag color="green">全部执行器</Tag>
            ) : (
              <Typography.Text>{`指定 ${permissionIds.length} 个执行器`}</Typography.Text>
            )}
          </Descriptions.Item>
          <Descriptions.Item label="CSRF Token">
            <Typography.Text copyable code>{csrfToken || '-'}</Typography.Text>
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
