import { render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { describe, expect, it } from 'vitest';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { LoginPage } from '../src/pages/LoginPage';
import { AppLayout } from '../src/layouts/AppLayout';
import { LogsPage } from '../src/pages/LogsPage';
import { ReportsPage } from '../src/pages/ReportsPage';
import { useAuthStore } from '../src/stores/auth';

describe('LoginPage', () => {
  it('renders login form', () => {
    render(<MemoryRouter><LoginPage /></MemoryRouter>);
    expect(screen.getByText('Go Job')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /登\s*录/ })).toBeInTheDocument();
  });
});

describe('ReportsPage', () => {
  it('renders report surface', () => {
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <ReportsPage />
      </QueryClientProvider>
    );
    expect(screen.getByText('运行报表')).toBeInTheDocument();
    expect(screen.getByText('调度趋势')).toBeInTheDocument();
    expect(screen.getByLabelText('调度趋势图')).toBeInTheDocument();
    expect(screen.getAllByText('运行中').length).toBeGreaterThan(0);
    expect(screen.getAllByText('成功').length).toBeGreaterThan(0);
    expect(screen.getAllByText('失败').length).toBeGreaterThan(0);
  });
});

describe('LogsPage', () => {
  it('renders rolling log entry point', () => {
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <LogsPage />
      </QueryClientProvider>
    );
    expect(screen.getByText('调度日志')).toBeInTheDocument();
  });
});

describe('AppLayout permissions', () => {
  it('hides user management for normal users', () => {
    useAuthStore.setState({ token: 'token', user: { username: 'demo', role: 0 } });
    render(<MemoryRouter><AppLayout /></MemoryRouter>);
    expect(screen.queryByText('用户权限')).not.toBeInTheDocument();
    expect(screen.getByText('个人信息')).toBeInTheDocument();
  });
});
