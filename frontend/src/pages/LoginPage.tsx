import { LockOutlined, UserOutlined } from '@ant-design/icons';
import { Button, Form, Input, Typography, message } from 'antd';
import { useNavigate } from 'react-router-dom';
import { login } from '../api/admin';
import { getErrorMessage } from '../lib/api-error';
import { useLocaleText } from '../locales';
import { useAuthStore } from '../stores/auth';

export function LoginPage() {
  const navigate = useNavigate();
  const setSession = useAuthStore((state) => state.setSession);
  const setUser = useAuthStore((state) => state.setUser);
  const t = useLocaleText();
  return (
    <main className="login-page">
      <section className="login-panel">
        <Typography.Title level={2}>Go Job</Typography.Title>
        <Typography.Paragraph type="secondary">
          {t.appTagline}
        </Typography.Paragraph>
        <Form
          layout="vertical"
          onFinish={async (values) => {
            try {
              const data = await login(values.username, values.password);
              setSession(data.token, data.csrfToken);
              setUser(data.user);
              navigate('/');
            } catch (error) {
              message.error(getErrorMessage(error, '用户名或密码错误'));
            }
          }}
        >
          <Form.Item name="username" label="Username" rules={[{ required: true }]}>
            <Input prefix={<UserOutlined />} autoComplete="username" />
          </Form.Item>
          <Form.Item name="password" label="Password" rules={[{ required: true }]}>
            <Input.Password prefix={<LockOutlined />} autoComplete="current-password" />
          </Form.Item>
          <Button type="primary" htmlType="submit" block>{t.login}</Button>
        </Form>
      </section>
    </main>
  );
}
