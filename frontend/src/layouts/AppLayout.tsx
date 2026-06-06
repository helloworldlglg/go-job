import { BarChartOutlined, CalendarOutlined, ClusterOutlined, DashboardOutlined, FileTextOutlined, UserOutlined, TeamOutlined } from '@ant-design/icons';
import { Layout, Menu, Typography } from 'antd';
import { Link, Outlet, useLocation } from 'react-router-dom';
import { useAuthStore } from '../stores/auth';

const { Header, Sider, Content } = Layout;

export function AppLayout() {
  const location = useLocation();
  const role = useAuthStore((state) => state.user?.role);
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
        <Header className="shell-header">XXL-JOB 兼容调度中心</Header>
        <Content className="shell-content">
          <Outlet />
        </Content>
      </Layout>
    </Layout>
  );
}
