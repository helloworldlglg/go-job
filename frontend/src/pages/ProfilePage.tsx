import { Button, Card, Form, Input, Typography, message } from 'antd';
import { useMutation } from '@tanstack/react-query';
import { changePassword } from '../api/admin';
import { getErrorMessage } from '../lib/api-error';

export function ProfilePage() {
  const [form] = Form.useForm<{ password: string }>();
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
