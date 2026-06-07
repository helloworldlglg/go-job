import React from 'react';
import ReactDOM from 'react-dom/client';
import { ConfigProvider } from 'antd';
import zhCN from 'antd/locale/zh_CN';
import enUS from 'antd/locale/en_US';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { createBrowserRouter, RouterProvider } from 'react-router-dom';
import { AppLayout } from './layouts/AppLayout';
import { LoginPage } from './pages/LoginPage';
import { DashboardPage } from './pages/DashboardPage';
import { JobGroupsPage } from './pages/JobGroupsPage';
import { JobsPage } from './pages/JobsPage';
import { UsersPage } from './pages/UsersPage';
import { LogsPage } from './pages/LogsPage';
import { ReportsPage } from './pages/ReportsPage';
import { ProfilePage } from './pages/ProfilePage';
import { ErrorPage } from './pages/ErrorPage';
import { RequireAdmin, RequireAuth } from './components/RequireAuth';
import { useLocaleStore } from './stores/locale';
import './styles/global.css';

const queryClient = new QueryClient();
const router = createBrowserRouter([
  { path: '/login', element: <LoginPage /> },
  { path: '/403', element: <ErrorPage code={403} /> },
  {
    element: <RequireAuth />,
    children: [
      {
        path: '/',
        element: <AppLayout />,
        children: [
          { index: true, element: <DashboardPage /> },
          { path: 'job-groups', element: <JobGroupsPage /> },
          { path: 'jobs', element: <JobsPage /> },
          { path: 'logs', element: <LogsPage /> },
          { path: 'reports', element: <ReportsPage /> },
          { path: 'profile', element: <ProfilePage /> },
          {
            element: <RequireAdmin />,
            children: [
              { path: 'users', element: <UsersPage /> }
            ]
          },
          { path: '*', element: <ErrorPage code={404} /> }
        ]
      }
    ]
  },
  { path: '*', element: <ErrorPage code={404} /> }
]);

function AppRoot() {
  const locale = useLocaleStore((state) => state.locale);
  const antdLocale = locale === 'en-US' ? enUS : zhCN;

  return (
    <ConfigProvider locale={antdLocale} theme={{ token: { borderRadius: 6, colorPrimary: '#1677ff' } }}>
      <QueryClientProvider client={queryClient}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    </ConfigProvider>
  );
}

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <AppRoot />
  </React.StrictMode>
);
