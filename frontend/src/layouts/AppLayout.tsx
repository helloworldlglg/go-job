import { BarChartOutlined, CalendarOutlined, ClusterOutlined, DashboardOutlined, FileTextOutlined, LogoutOutlined, TeamOutlined, UserOutlined } from '@ant-design/icons';
import { Button, Layout, Menu, Segmented, Space, Tag, Typography } from 'antd';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Link, Outlet, useLocation, useNavigate } from 'react-router-dom';
import { listGroups, logout } from '../api/admin';
import { useAuthStore } from '../stores/auth';
import { useLocaleStore } from '../stores/locale';

const { Header, Sider, Content } = Layout;

export function AppLayout() {
  const location = useLocation();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const role = useAuthStore((state) => state.user?.role);
  const username = useAuthStore((state) => state.user?.username);
  const permission = useAuthStore((state) => state.user?.permission);
  const csrfToken = useAuthStore((state) => state.csrfToken);
  const clearSession = useAuthStore((state) => state.clear);
  const locale = useLocaleStore((state) => state.locale);
  const setLocale = useLocaleStore((state) => state.setLocale);
  const { data: groups = [] } = useQuery({ queryKey: ['job-groups', 'layout-permission-options'], queryFn: () => listGroups() });
  const permissionIds = permission
    ? permission.split(',').map((item) => item.trim()).filter(Boolean)
    : [];
  const permissionSummary = permissionIds.length === 0 ? '全部执行器' : `指定 ${permissionIds.length} 个执行器`;
  const logoutMutation = useMutation({
    mutationFn: logout,
    onSettled: () => {
      clearSession();
      queryClient.clear();
      navigate('/login', { replace: true });
    }
  });
  const items = [
    { key: '/', icon: <DashboardOutlined />, label: <Link to="/">运行概览</Link> },
    { key: '/job-groups', icon: <ClusterOutlined />, label: <Link to="/job-groups">执行器管理</Link> },
    { key: '/jobs', icon: <CalendarOutlined />, label: <Link to="/jobs">任务管理</Link> },
    { key: '/logs', icon: <FileTextOutlined />, label: <Link to="/logs">调度日志</Link> },
    { key: '/reports', icon: <BarChartOutlined />, label: <Link to="/reports">运行报表</Link> },
    ...(role === 1 ? [{ key: '/users', icon: <TeamOutlined />, label: <Link to="/users">用户权限</Link> }] : []),
    { key: '/profile', icon: <UserOutlined />, label: <Link to="/profile">个人信息</Link> }
  ];
  return (
    <Layout className="shell">
      <Sider width={232} className="shell-sider">
        <Typography.Title level={4} className="brand">Go Job</Typography.Title>
        <Menu
          selectedKeys={[location.pathname]}
          mode="inline"
          items={items}
        />
      </Sider>
      <Layout>
        <Header className="shell-header">
          <span>XXL-JOB 兼容调度中心</span>
          <Space>
            {username ? <Typography.Text type="secondary">{username}</Typography.Text> : null}
            {role !== undefined ? (
              role === 1 ? <Tag color="blue">管理员</Tag> : <Tag>普通用户</Tag>
            ) : null}
            {username ? <Tag>{permissionSummary}</Tag> : null}
            {username ? <Tag color={csrfToken ? 'processing' : 'default'}>{csrfToken ? 'CSRF 已就绪' : 'CSRF 缺失'}</Tag> : null}
            {username && permissionIds.length > 0 ? (
              <Space size={4} wrap>
                {permissionIds.map((id) => {
                  const group = groups.find((item) => String(item.id) === id);
                  return <Tag key={id}>{group ? `${group.title} (ID ${id})` : `执行器 ID ${id}`}</Tag>;
                })}
              </Space>
            ) : null}
            {username && csrfToken ? (
              <Typography.Text type="secondary" copyable={{ text: csrfToken }}>
                {`CSRF ${csrfToken.slice(0, 8)}...`}
              </Typography.Text>
            ) : null}
            <Segmented
              size="small"
              value={locale}
              options={[
                { label: '中文', value: 'zh-CN' },
                { label: 'EN', value: 'en-US' }
              ]}
              onChange={(value) => setLocale(value as 'zh-CN' | 'en-US')}
            />
            <Button
              icon={<LogoutOutlined />}
              loading={logoutMutation.isPending}
              onClick={() => logoutMutation.mutate()}
            >
              退出
            </Button>
          </Space>
        </Header>
        <Content className="shell-content">
          <Outlet />
        </Content>
      </Layout>
    </Layout>
  );
}
