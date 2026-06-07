import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { message } from 'antd';
import { LoginPage } from '../src/pages/LoginPage';
import { AppLayout } from '../src/layouts/AppLayout';
import { RequireAdmin, RequireAuth } from '../src/components/RequireAuth';
import { JobsPage } from '../src/pages/JobsPage';
import { LogsPage, toLogListFilters } from '../src/pages/LogsPage';
import { ReportsPage } from '../src/pages/ReportsPage';
import { DashboardPage } from '../src/pages/DashboardPage';
import { JobGroupsPage } from '../src/pages/JobGroupsPage';
import { ProfilePage } from '../src/pages/ProfilePage';
import { toUserPayload, UsersPage } from '../src/pages/UsersPage';
import { api } from '../src/api/client';
import { currentUser, getJobGlue, getRollingLog, listGroups, listJobGlueHistory, listJobs, listLogs, listReports, listUsers, login, previewNextTriggerTimes } from '../src/api/admin';
import { useAuthStore } from '../src/stores/auth';
import { normalizePermission } from '../src/pages/UsersPage';
import { toJobGroupPayload } from '../src/pages/JobGroupsPage';

class FakeEventSource {
  static instances: FakeEventSource[] = [];
  url: string;
  withCredentials: boolean;
  listeners = new Map<string, ((event: MessageEvent) => void)[]>();
  closed = false;

  constructor(url: string, init?: EventSourceInit) {
    this.url = url;
    this.withCredentials = init?.withCredentials ?? false;
    FakeEventSource.instances.push(this);
  }

  addEventListener(type: string, listener: (event: MessageEvent) => void) {
    this.listeners.set(type, [...(this.listeners.get(type) ?? []), listener]);
  }

  close() {
    this.closed = true;
  }

  emit(type: string, data: unknown) {
    for (const listener of this.listeners.get(type) ?? []) {
      listener({ data: typeof data === 'string' ? data : JSON.stringify(data) } as MessageEvent);
    }
  }
}

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  useAuthStore.setState({ token: '', csrfToken: '', user: undefined });
  FakeEventSource.instances.length = 0;
});

describe('LoginPage', () => {
  it('renders login form', () => {
    render(<MemoryRouter><LoginPage /></MemoryRouter>);
    expect(screen.getByText('Go Job')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /登\s*录/ })).toBeInTheDocument();
  });

  it('accepts legacy login content envelope', async () => {
    vi.spyOn(api, 'post').mockResolvedValue({
      data: {
        code: 200,
        content: {
          token: 'legacy-token',
          csrfToken: 'legacy-csrf',
          user: { username: 'admin', role: 1, permission: '' }
        }
      }
    });

    await expect(login('admin', 'admin123')).resolves.toEqual({
      token: 'legacy-token',
      csrfToken: 'legacy-csrf',
      user: { username: 'admin', role: 1, permission: '' }
    });
  });

  it('submits login form from legacy content envelope and stores session', async () => {
    vi.spyOn(api, 'post').mockResolvedValue({
      data: {
        code: 200,
        content: {
          token: 'legacy-token',
          csrfToken: 'legacy-csrf',
          user: { username: 'admin', role: 1, permission: '1,2' }
        }
      }
    });

    render(<MemoryRouter><LoginPage /></MemoryRouter>);

    fireEvent.change(screen.getByLabelText('用户名'), { target: { value: 'admin' } });
    fireEvent.change(screen.getByLabelText('密码'), { target: { value: 'admin123' } });
    fireEvent.click(screen.getByRole('button', { name: /登\s*录/ }));

    await waitFor(() => {
      const state = useAuthStore.getState();
      expect(state.token).toBe('legacy-token');
      expect(state.csrfToken).toBe('legacy-csrf');
      expect(state.user).toEqual({ username: 'admin', role: 1, permission: '1,2' });
    });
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

  it('renders report totals and detail rows from legacy content envelope', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/reports') {
        return {
          data: {
            code: 200,
            content: [
              { id: 1, triggerDay: '2026-06-05', runningCount: 2, sucCount: 5, failCount: 1 },
              { id: 2, triggerDay: '2026-06-06', runningCount: 3, sucCount: 7, failCount: 2 }
            ]
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });

    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <ReportsPage />
      </QueryClientProvider>
    );

    await screen.findByRole('row', { name: /2026-06-06 3 7 2/ });
    expect(screen.getAllByText('运行中')[0].closest('.ant-statistic')?.textContent).toContain('5');
    expect(screen.getAllByText('成功')[0].closest('.ant-statistic')?.textContent).toContain('12');
    expect(screen.getAllByText('失败')[0].closest('.ant-statistic')?.textContent).toContain('3');
    expect(screen.getAllByText('2026-06-05').length).toBeGreaterThanOrEqual(2);
    expect(screen.getAllByText('2026-06-06').length).toBeGreaterThanOrEqual(2);
  });

  it('renders empty report trend state when no report data is returned', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        data: []
      }
    });

    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <ReportsPage />
      </QueryClientProvider>
    );

    expect(await screen.findByText('暂无报表数据')).toBeInTheDocument();
    expect(screen.getAllByText('运行中')[0].closest('.ant-statistic')?.textContent).toContain('0');
    expect(screen.getAllByText('成功')[0].closest('.ant-statistic')?.textContent).toContain('0');
    expect(screen.getAllByText('失败')[0].closest('.ant-statistic')?.textContent).toContain('0');
  });

  it('renders date-like triggerDay values as local calendar dates in trend and detail rows', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        data: [
          { id: 1, triggerDay: new Date('2026-06-06T12:34:56+08:00'), runningCount: 1, sucCount: 2, failCount: 3 }
        ]
      }
    });

    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <ReportsPage />
      </QueryClientProvider>
    );

    await screen.findByRole('row', { name: /2026-06-06 1 2 3/ });
    expect(screen.getAllByText('2026-06-06').length).toBeGreaterThanOrEqual(2);
  });

  it('scales trend bars against the largest report count', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        data: [
          { id: 1, triggerDay: '2026-06-05', runningCount: 2, sucCount: 8, failCount: 4 }
        ]
      }
    });

    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <ReportsPage />
      </QueryClientProvider>
    );

    await screen.findByRole('row', { name: /2026-06-05 2 8 4/ });
    const chart = screen.getByLabelText('调度趋势图');
    const chartRow = chart.querySelector('.report-chart-row');
    expect(chartRow).not.toBeNull();
    expect(chartRow).toHaveTextContent('2026-06-05');
    const bars = chartRow!.querySelectorAll('.report-chart-bar');
    expect(bars).toHaveLength(3);
    expect((bars[0] as HTMLElement).style.width).toBe('25%');
    expect((bars[1] as HTMLElement).style.width).toBe('100%');
    expect((bars[2] as HTMLElement).style.width).toBe('50%');
  });

  it('keeps zero-value trend bars mounted with explicit zero widths', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        data: [
          { id: 1, triggerDay: '2026-06-05', runningCount: 0, sucCount: 4, failCount: 0 }
        ]
      }
    });

    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <ReportsPage />
      </QueryClientProvider>
    );

    await screen.findByRole('row', { name: /2026-06-05 0 4 0/ });
    const chart = screen.getByLabelText('调度趋势图');
    const chartRow = chart.querySelector('.report-chart-row');
    expect(chartRow).not.toBeNull();
    const bars = chartRow!.querySelectorAll('.report-chart-bar');
    expect(bars).toHaveLength(3);
    expect((bars[0] as HTMLElement).style.width).toBe('0%');
    expect((bars[1] as HTMLElement).style.width).toBe('100%');
    expect((bars[2] as HTMLElement).style.width).toBe('0%');
  });

  it('renders multiple trend rows in returned report order with matching chart dates', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        data: [
          { id: 1, triggerDay: '2026-06-04', runningCount: 1, sucCount: 3, failCount: 2 },
          { id: 2, triggerDay: '2026-06-06', runningCount: 4, sucCount: 2, failCount: 1 },
          { id: 3, triggerDay: '2026-06-05', runningCount: 2, sucCount: 5, failCount: 0 }
        ]
      }
    });

    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <ReportsPage />
      </QueryClientProvider>
    );

    await screen.findByRole('row', { name: /2026-06-06 4 2 1/ });
    const chart = screen.getByLabelText('调度趋势图');
    const chartRows = Array.from(chart.querySelectorAll('.report-chart-row'));
    expect(chartRows).toHaveLength(3);
    expect(chartRows.map((row) => row.querySelector('.report-chart-date')?.textContent)).toEqual([
      '2026-06-04',
      '2026-06-06',
      '2026-06-05'
    ]);
  });
});

describe('DashboardPage', () => {
  it('renders running recent logs as running when trigger succeeds but callback is pending', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/jobs') {
        return { data: { data: [] } };
      }
      if (url === '/api/job-groups') {
        return { data: { data: [] } };
      }
      if (url === '/api/reports') {
        return { data: { data: [] } };
      }
      if (url === '/api/logs') {
        return {
          data: {
            data: [{
              id: 19,
              jobId: 6,
              jobGroup: 2,
              executorAddress: 'http://executor',
              executorHandler: 'runningHandler',
              triggerCode: 200,
              triggerMsg: 'triggered',
              handleCode: 0,
              handleMsg: '',
              triggerTime: '2026-06-06 10:00:00'
            }]
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <DashboardPage />
      </QueryClientProvider>
    );

    const row = await screen.findByRole('row', { name: /6 runningHandler 运行中 2026-06-06 10:00:00/ });
    expect(row).toBeInTheDocument();
    expect(screen.queryByRole('row', { name: /6 runningHandler 待触发 2026-06-06 10:00:00/ })).not.toBeInTheDocument();
    expect(screen.queryByRole('row', { name: /6 runningHandler 失败 2026-06-06 10:00:00/ })).not.toBeInTheDocument();
  });

  it('renders recent logs with non-200 triggerCode as pending instead of running', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/jobs') {
        return { data: { data: [] } };
      }
      if (url === '/api/job-groups') {
        return { data: { data: [] } };
      }
      if (url === '/api/reports') {
        return { data: { data: [] } };
      }
      if (url === '/api/logs') {
        return {
          data: {
            data: [{
              id: 20,
              jobId: 7,
              jobGroup: 2,
              executorAddress: 'http://executor',
              executorHandler: 'pendingHandler',
              triggerCode: 500,
              triggerMsg: 'pending',
              handleCode: 0,
              handleMsg: '',
              triggerTime: '2026-06-06 11:00:00'
            }]
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <DashboardPage />
      </QueryClientProvider>
    );

    const row = await screen.findByRole('row', { name: /7 pendingHandler 待触发 2026-06-06 11:00:00/ });
    expect(row).toBeInTheDocument();
    expect(screen.queryByRole('row', { name: /7 pendingHandler 运行中 2026-06-06 11:00:00/ })).not.toBeInTheDocument();
  });

  it('renders failed recent logs as failed instead of running', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/jobs') {
        return { data: { data: [] } };
      }
      if (url === '/api/job-groups') {
        return { data: { data: [] } };
      }
      if (url === '/api/reports') {
        return { data: { data: [] } };
      }
      if (url === '/api/logs') {
        return {
          data: {
            data: [{
              id: 21,
              jobId: 8,
              jobGroup: 2,
              executorAddress: 'http://executor',
              executorHandler: 'failedHandler',
              triggerCode: 200,
              triggerMsg: 'triggered',
              handleCode: 500,
              handleMsg: 'boom',
              triggerTime: '2026-06-06 12:00:00'
            }]
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <DashboardPage />
      </QueryClientProvider>
    );

    const row = await screen.findByRole('row', { name: /8 failedHandler 失败 2026-06-06 12:00:00/ });
    expect(row).toBeInTheDocument();
    expect(screen.queryByRole('row', { name: /8 failedHandler 运行中 2026-06-06 12:00:00/ })).not.toBeInTheDocument();
  });

  it('aggregates overview cards from legacy list envelopes', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/jobs') {
        return {
          data: {
            code: 200,
            recordsTotal: 2,
            recordsFiltered: 2,
            data: [
              { id: 1, jobGroup: 1, jobDesc: 'running job', author: 'ops', scheduleType: 'CRON', scheduleConf: '0/5 * * * * ?', executorRouteStrategy: 'FIRST', executorHandler: 'runHandler', triggerStatus: 1 },
              { id: 2, jobGroup: 2, jobDesc: 'stopped job', author: 'ops', scheduleType: 'CRON', scheduleConf: '0/5 * * * * ?', executorRouteStrategy: 'FIRST', executorHandler: 'stopHandler', triggerStatus: 0 }
            ]
          }
        };
      }
      if (url === '/api/job-groups') {
        return {
          data: {
            code: 200,
            recordsTotal: 2,
            recordsFiltered: 2,
            data: [
              { id: 1, appName: 'online-group', title: 'Online Group', registryList: 'http://127.0.0.1:9999' },
              { id: 2, appName: 'offline-group', title: 'Offline Group', registryList: '' }
            ]
          }
        };
      }
      if (url === '/api/reports') {
        return {
          data: {
            code: 200,
            content: [
              { id: 1, triggerDay: '2026-06-06', runningCount: 3, sucCount: 7, failCount: 2 }
            ]
          }
        };
      }
      if (url === '/api/logs') {
        return {
          data: {
            code: 200,
            recordsTotal: 1,
            recordsFiltered: 1,
            data: [{
              id: 31,
              jobId: 1,
              jobGroup: 1,
              executorAddress: 'http://executor',
              executorHandler: 'legacyRecentHandler',
              triggerCode: 200,
              triggerMsg: 'triggered',
              handleCode: 200,
              handleMsg: 'done',
              triggerTime: '2026-06-06 12:30:00'
            }]
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const RealDate = Date;
    vi.stubGlobal('Date', class extends RealDate {
      constructor(value?: string | number | Date) {
        super(value ?? '2026-06-06T08:00:00.000Z');
      }

      static now() {
        return new RealDate('2026-06-06T08:00:00.000Z').valueOf();
      }
    } as DateConstructor);

    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <DashboardPage />
      </QueryClientProvider>
    );

    await screen.findByRole('row', { name: /1 legacyRecentHandler 成功 2026-06-06 12:30:00/ });
    expect(screen.getByText('运行中任务').closest('.ant-statistic')?.textContent).toContain('1');
    expect(screen.getByText('今日成功').closest('.ant-statistic')?.textContent).toContain('7');
    expect(screen.getByText('今日失败').closest('.ant-statistic')?.textContent).toContain('2');
    expect(screen.getByText('在线执行器').closest('.ant-statistic')?.textContent).toContain('1');
    expect(screen.getByText('legacyRecentHandler')).toBeInTheDocument();

    vi.unstubAllGlobals();
  });

  it('renders zero-value overview cards and empty recent logs when all dashboard sources are empty', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/jobs') {
        return { data: { data: [] } };
      }
      if (url === '/api/job-groups') {
        return { data: { data: [] } };
      }
      if (url === '/api/reports') {
        return { data: { data: [] } };
      }
      if (url === '/api/logs') {
        return { data: { data: [] } };
      }
      throw new Error(`unexpected GET ${url}`);
    });

    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <DashboardPage />
      </QueryClientProvider>
    );

    expect(await screen.findByText('最近调度日志')).toBeInTheDocument();
    expect(screen.getByText('运行中任务').closest('.ant-statistic')?.textContent).toContain('0');
    expect(screen.getByText('今日成功').closest('.ant-statistic')?.textContent).toContain('0');
    expect(screen.getByText('今日失败').closest('.ant-statistic')?.textContent).toContain('0');
    expect(screen.getByText('在线执行器').closest('.ant-statistic')?.textContent).toContain('0');
    expect(screen.getAllByText('No data').length).toBeGreaterThan(0);
  });

  it('counts executors with registry or manual addresses as online in the dashboard overview', async () => {
    const today = new Date().toISOString().slice(0, 10);
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/jobs') {
        return {
          data: {
            data: [
              { id: 1, triggerStatus: 1 },
              { id: 2, triggerStatus: 0 }
            ]
          }
        };
      }
      if (url === '/api/job-groups') {
        return {
          data: {
            data: [
              { id: 1, appName: 'registry-only', title: 'Registry Only', registryList: 'http://10.0.0.1:9999', addressList: '' },
              { id: 2, appName: 'manual-only', title: 'Manual Only', registryList: '', addressList: 'http://10.0.0.2:9999' },
              { id: 3, appName: 'offline', title: 'Offline', registryList: '', addressList: '' }
            ]
          }
        };
      }
      if (url === '/api/reports') {
        return {
          data: {
            data: [
              { id: 1, triggerDay: today, runningCount: 3, sucCount: 9, failCount: 1 }
            ]
          }
        };
      }
      if (url === '/api/logs') {
        return { data: { data: [] } };
      }
      throw new Error(`unexpected GET ${url}`);
    });

    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <DashboardPage />
      </QueryClientProvider>
    );

    expect(await screen.findByText('最近调度日志')).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.getByText('在线执行器').closest('.ant-statistic')?.textContent).toContain('2');
    });
  });

  it('prefers the report row matching today before falling back to the first overview row', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/jobs') {
        return { data: { data: [{ id: 1, triggerStatus: 1 }] } };
      }
      if (url === '/api/job-groups') {
        return { data: { data: [] } };
      }
      if (url === '/api/reports') {
        return {
          data: {
            data: [
              { id: 1, triggerDay: '2026-06-05', runningCount: 5, sucCount: 40, failCount: 9 },
              { id: 2, triggerDay: '2026-06-06', runningCount: 1, sucCount: 7, failCount: 2 }
            ]
          }
        };
      }
      if (url === '/api/logs') {
        return { data: { data: [] } };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const RealDate = Date;
    vi.stubGlobal('Date', class extends RealDate {
      constructor(value?: string | number | Date) {
        super(value ?? '2026-06-06T08:00:00.000Z');
      }

      static now() {
        return new RealDate('2026-06-06T08:00:00.000Z').valueOf();
      }
    } as DateConstructor);

    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <DashboardPage />
      </QueryClientProvider>
    );

    expect(await screen.findByText('最近调度日志')).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.getByText('今日成功').closest('.ant-statistic')?.textContent).toContain('7');
      expect(screen.getByText('今日失败').closest('.ant-statistic')?.textContent).toContain('2');
      expect(screen.getByText('今日成功').closest('.ant-statistic')?.textContent).not.toContain('40');
      expect(screen.getByText('今日失败').closest('.ant-statistic')?.textContent).not.toContain('9');
    });

    vi.unstubAllGlobals();
  });

  it('falls back to the first report row when no report matches today', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/jobs') {
        return { data: { data: [{ id: 1, triggerStatus: 1 }] } };
      }
      if (url === '/api/job-groups') {
        return { data: { data: [] } };
      }
      if (url === '/api/reports') {
        return {
          data: {
            data: [
              { id: 1, triggerDay: '2026-06-04', runningCount: 5, sucCount: 12, failCount: 4 },
              { id: 2, triggerDay: '2026-06-05', runningCount: 1, sucCount: 7, failCount: 2 }
            ]
          }
        };
      }
      if (url === '/api/logs') {
        return { data: { data: [] } };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const RealDate = Date;
    vi.stubGlobal('Date', class extends RealDate {
      constructor(value?: string | number | Date) {
        super(value ?? '2026-06-06T08:00:00.000Z');
      }

      static now() {
        return new RealDate('2026-06-06T08:00:00.000Z').valueOf();
      }
    } as DateConstructor);

    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <DashboardPage />
      </QueryClientProvider>
    );

    expect(await screen.findByText('最近调度日志')).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.getByText('今日成功').closest('.ant-statistic')?.textContent).toContain('12');
      expect(screen.getByText('今日失败').closest('.ant-statistic')?.textContent).toContain('4');
      expect(screen.getByText('今日成功').closest('.ant-statistic')?.textContent).not.toContain('7');
      expect(screen.getByText('今日失败').closest('.ant-statistic')?.textContent).not.toContain('2');
    });

    vi.unstubAllGlobals();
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

  it('loads rolling log chunks by line cursor', async () => {
    const getSpy = vi.spyOn(api, 'get').mockImplementation(async (url: string, config?: { params?: { fromLineNum?: number } }) => {
      if (url === '/api/logs') {
        return {
          data: {
            data: [{
              id: 7,
              jobGroup: 1,
              jobId: 1,
              executorAddress: 'http://executor',
              executorHandler: 'demoHandler',
              triggerCode: 200,
              triggerMsg: '',
              handleCode: 0,
              handleMsg: ''
            }]
          }
        };
      }
      if (url === '/api/logs/7/rolling' && config?.params?.fromLineNum === 1) {
        return { data: { data: { fromLineNum: 1, toLineNum: 1, content: 'first line', end: false } } };
      }
      if (url === '/api/logs/7/rolling' && config?.params?.fromLineNum === 2) {
        return { data: { data: { fromLineNum: 2, toLineNum: 2, content: 'second line', end: true } } };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <LogsPage />
      </QueryClientProvider>
    );

    fireEvent.click(await screen.findByRole('button', { name: '查看日志' }, { timeout: 5000 }));
    expect(await screen.findByText('first line')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: '加载更多' }));
    await waitFor(() => expect(screen.getByText(/first line\s+second line/)).toBeInTheDocument());
    expect(getSpy).toHaveBeenCalledWith('/api/logs/7/rolling', { params: { fromLineNum: 2 } });
  }, 10000);

  it('loads rolling log chunks from legacy content envelope', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string, config?: { params?: { fromLineNum?: number } }) => {
      if (url === '/api/logs') {
        return {
          data: {
            data: [{
              id: 8,
              jobGroup: 1,
              jobId: 1,
              executorAddress: 'http://executor',
              executorHandler: 'legacyHandler',
              triggerCode: 200,
              triggerMsg: '',
              handleCode: 0,
              handleMsg: ''
            }]
          }
        };
      }
      if (url === '/api/logs/8/rolling' && config?.params?.fromLineNum === 1) {
        return { data: { content: { fromLineNum: 1, toLineNum: 1, content: 'legacy first line', end: false } } };
      }
      if (url === '/api/logs/8/rolling' && config?.params?.fromLineNum === 2) {
        return { data: { content: { fromLineNum: 2, toLineNum: 2, content: 'legacy second line', end: true } } };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <LogsPage />
      </QueryClientProvider>
    );

    fireEvent.click(await screen.findByRole('button', { name: '查看日志' }, { timeout: 5000 }));
    expect(await screen.findByText('legacy first line')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: '加载更多' }));
    await waitFor(() => expect(screen.getByText(/legacy first line\s+legacy second line/)).toBeInTheDocument());
  }, 10000);

  it('disables load more after rolling log reaches the end', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string, config?: { params?: { fromLineNum?: number } }) => {
      if (url === '/api/logs') {
        return {
          data: {
            data: [{
              id: 12,
              jobGroup: 1,
              jobId: 2,
              executorAddress: 'http://executor',
              executorHandler: 'endHandler',
              triggerCode: 200,
              triggerMsg: '',
              handleCode: 0,
              handleMsg: ''
            }]
          }
        };
      }
      if (url === '/api/logs/12/rolling' && config?.params?.fromLineNum === 1) {
        return { data: { data: { fromLineNum: 1, toLineNum: 1, content: 'only line', end: true } } };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <LogsPage />
      </QueryClientProvider>
    );

    fireEvent.click(await screen.findByRole('button', { name: '查看日志' }, { timeout: 5000 }));
    expect(await screen.findByText('only line')).toBeInTheDocument();
    await waitFor(() => expect(screen.getByRole('button', { name: '加载更多' })).toBeDisabled());
  }, 10000);

  it('shows loading state before the first rolling log chunk arrives', async () => {
    vi.spyOn(api, 'get').mockImplementation((url: string, config?: { params?: { fromLineNum?: number } }) => {
      if (url === '/api/logs') {
        return Promise.resolve({
          data: {
            data: [{
              id: 10,
              jobGroup: 1,
              jobId: 5,
              executorAddress: 'http://executor',
              executorHandler: 'slowHandler',
              triggerCode: 200,
              triggerMsg: '',
              handleCode: 0,
              handleMsg: ''
            }]
          }
        });
      }
      if (url === '/api/logs/10/rolling' && config?.params?.fromLineNum === 1) {
        return new Promise((resolve) => {
          setTimeout(() => resolve({ data: { data: { fromLineNum: 1, toLineNum: 1, content: 'slow first line', end: true } } }), 50);
        });
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <LogsPage />
      </QueryClientProvider>
    );

    const row = await screen.findByRole('row', { name: /10 5 http:\/\/executor slowHandler 成功 运行中/ });
    fireEvent.click(within(row).getByRole('button', { name: '查看日志' }));

    expect(await screen.findByText('加载中...')).toBeInTheDocument();
    expect(await screen.findByText('slow first line')).toBeInTheDocument();
  });

  it('shows empty state when rolling log content is blank', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string, config?: { params?: { fromLineNum?: number } }) => {
      if (url === '/api/logs') {
        return {
          data: {
            data: [{
              id: 11,
              jobGroup: 1,
              jobId: 6,
              executorAddress: 'http://executor',
              executorHandler: 'emptyHandler',
              triggerCode: 200,
              triggerMsg: '',
              handleCode: 200,
              handleMsg: ''
            }]
          }
        };
      }
      if (url === '/api/logs/11/rolling' && config?.params?.fromLineNum === 1) {
        return { data: { data: { fromLineNum: 1, toLineNum: 1, content: '', end: true } } };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <LogsPage />
      </QueryClientProvider>
    );

    const row = await screen.findByRole('row', { name: /11 6 http:\/\/executor emptyHandler 成功 成功/ });
    fireEvent.click(within(row).getByRole('button', { name: '查看日志' }));

    expect(await screen.findByText('暂无日志内容')).toBeInTheDocument();
  });

  it('shows backend validation message when loading rolling log fails', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string, config?: { params?: { fromLineNum?: number } }) => {
      if (url === '/api/logs') {
        return {
          data: {
            data: [{
              id: 12,
              jobGroup: 1,
              jobId: 7,
              executorAddress: 'http://executor',
              executorHandler: 'brokenHandler',
              triggerCode: 200,
              triggerMsg: '',
              handleCode: 0,
              handleMsg: ''
            }]
          }
        };
      }
      if (url === '/api/logs/12/rolling' && config?.params?.fromLineNum === 1) {
        throw {
          response: {
            data: {
              msg: '日志文件不存在'
            }
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const messageErrorSpy = vi.spyOn(message, 'error').mockImplementation(() => undefined as never);
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <LogsPage />
      </QueryClientProvider>
    );

    const row = await screen.findByRole('row', { name: /12 7 http:\/\/executor brokenHandler 成功 运行中/ });
    fireEvent.click(within(row).getByRole('button', { name: '查看日志' }));

    await waitFor(() => expect(messageErrorSpy).toHaveBeenCalledWith('日志文件不存在'));
  });

  it('opens SSE rolling log follow mode and appends streamed chunks', async () => {
    vi.stubGlobal('EventSource', FakeEventSource as unknown as typeof EventSource);
    vi.spyOn(api, 'get').mockImplementation(async (url: string, config?: { params?: Record<string, unknown> }) => {
      if (url === '/api/logs') {
        return {
          data: {
            data: [
              { id: 31, jobId: 1, executorAddress: 'http://executor', executorHandler: 'demo', triggerCode: 200, handleCode: 0, triggerTime: '2026-06-07 10:00:00' }
            ]
          }
        };
      }
      if (url === '/api/logs/31/rolling' && config?.params?.fromLineNum === 1) {
        return { data: { data: { fromLineNum: 1, toLineNum: 1, content: 'first line', end: false } } };
      }
      throw new Error(`unexpected GET ${url}`);
    });

    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <LogsPage />
      </QueryClientProvider>
    );

    fireEvent.click(await screen.findByText('查看日志'));
    await screen.findByText('first line');

    fireEvent.click(screen.getByRole('switch'));
    expect(FakeEventSource.instances).toHaveLength(1);
    expect(FakeEventSource.instances[0].url).toContain('/api/logs/31/stream');
    expect(FakeEventSource.instances[0].url).toContain('fromLineNum=2');

    FakeEventSource.instances[0].emit('chunk', { fromLineNum: 2, toLineNum: 2, content: 'second line', end: false });
    await screen.findByText(/first line\s+second line/);
  });

  it('clears stale rolling log content after closing and reopening another log', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string, config?: { params?: { fromLineNum?: number } }) => {
      if (url === '/api/logs') {
        return {
          data: {
            data: [
              {
                id: 21,
                jobGroup: 1,
                jobId: 21,
                executorAddress: 'http://executor-a',
                executorHandler: 'firstHandler',
                triggerCode: 200,
                triggerMsg: '',
                handleCode: 0,
                handleMsg: ''
              },
              {
                id: 22,
                jobGroup: 1,
                jobId: 22,
                executorAddress: 'http://executor-b',
                executorHandler: 'secondHandler',
                triggerCode: 200,
                triggerMsg: '',
                handleCode: 0,
                handleMsg: ''
              }
            ]
          }
        };
      }
      if (url === '/api/logs/21/rolling' && config?.params?.fromLineNum === 1) {
        return { data: { data: { fromLineNum: 1, toLineNum: 2, content: 'first log lines', end: true } } };
      }
      if (url === '/api/logs/22/rolling' && config?.params?.fromLineNum === 1) {
        return { data: { data: { fromLineNum: 1, toLineNum: 1, content: 'second log line', end: true } } };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <LogsPage />
      </QueryClientProvider>
    );

    const firstRow = await screen.findByRole('row', { name: /21 21 http:\/\/executor-a firstHandler 成功 运行中/ });
    fireEvent.click(within(firstRow).getByRole('button', { name: '查看日志' }));
    const firstDrawer = await screen.findByRole('dialog', { name: 'Rolling Log #21' });
    expect(within(firstDrawer).getByText('first log lines')).toBeInTheDocument();
    expect(within(firstDrawer).getByText('1-2')).toBeInTheDocument();

    fireEvent.click(within(firstDrawer).getByRole('button', { name: 'Close' }));
    await waitFor(() => expect(screen.queryByRole('dialog', { name: 'Rolling Log #21' })).not.toBeInTheDocument());

    const secondRow = await screen.findByRole('row', { name: /22 22 http:\/\/executor-b secondHandler 成功 运行中/ });
    fireEvent.click(within(secondRow).getByRole('button', { name: '查看日志' }));
    const secondDrawer = await screen.findByRole('dialog', { name: 'Rolling Log #22' });
    expect(within(secondDrawer).getByText('second log line')).toBeInTheDocument();
    expect(within(secondDrawer).getByText('1-1')).toBeInTheDocument();
    expect(within(secondDrawer).queryByText('first log lines')).not.toBeInTheDocument();
  });

  it('kills a running log from the log page', async () => {
    const getSpy = vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/logs') {
        return {
          data: {
            data: getSpy.mock.calls.filter(([calledUrl]) => calledUrl === '/api/logs').length > 1
              ? [{
                  id: 9,
                  jobGroup: 1,
                  jobId: 3,
                  executorAddress: 'http://executor',
                  executorHandler: 'demoHandler',
                  triggerCode: 200,
                  triggerMsg: '',
                  handleCode: 200,
                  handleMsg: 'killed'
                }]
              : [{
                  id: 9,
                  jobGroup: 1,
                  jobId: 3,
                  executorAddress: 'http://executor',
                  executorHandler: 'demoHandler',
                  triggerCode: 200,
                  triggerMsg: '',
                  handleCode: 0,
                  handleMsg: ''
                }]
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const postSpy = vi.spyOn(api, 'post').mockResolvedValue({ data: { data: true } });
    const messageSuccessSpy = vi.spyOn(message, 'success').mockImplementation(() => undefined as never);
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <LogsPage />
      </QueryClientProvider>
    );

    const row = await screen.findByRole('row', { name: /9 3 http:\/\/executor demoHandler 成功 运行中/ }, { timeout: 5000 });
    fireEvent.click(within(row).getByRole('button', { name: /终止/ }));
    fireEvent.click(await screen.findByRole('button', { name: '确认终止 9' }));
    await waitFor(() => expect(postSpy).toHaveBeenCalledWith('/joblog/logKill', expect.any(URLSearchParams)));
    expect((postSpy.mock.calls[0][1] as URLSearchParams).get('id')).toBe('9');
    await waitFor(() => expect(messageSuccessSpy).toHaveBeenCalledWith('已终止'));
    await waitFor(() => expect(getSpy.mock.calls.filter(([url]) => url === '/api/logs')).toHaveLength(2));
    const refreshedRow = await screen.findByRole('row', { name: /9 3 http:\/\/executor demoHandler 成功 成功/ }, { timeout: 5000 });
    expect(within(refreshedRow).getAllByText('成功')).toHaveLength(2);
    expect(within(refreshedRow).getByRole('button', { name: /终止/ })).toBeDisabled();
  });

  it('shows a pending submit state while killing a running log', async () => {
    let resolvePost: ((value: { data: { data: boolean } }) => void) | undefined;
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/logs') {
        return {
          data: {
            data: [{
              id: 15,
              jobGroup: 1,
              jobId: 4,
              executorAddress: 'http://executor',
              executorHandler: 'pendingKillHandler',
              triggerCode: 200,
              triggerMsg: '',
              handleCode: 0,
              handleMsg: ''
            }]
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    vi.spyOn(api, 'post').mockImplementation(() => new Promise((resolve) => {
      resolvePost = resolve;
    }));
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <LogsPage />
      </QueryClientProvider>
    );

    const row = await screen.findByRole('row', { name: /15 4 http:\/\/executor pendingKillHandler 成功 运行中/ });
    const killButton = within(row).getByRole('button', { name: /终止/ });
    fireEvent.click(killButton);
    fireEvent.click(await screen.findByRole('button', { name: '确认终止 15' }));

    await waitFor(() => expect(killButton).toHaveClass('ant-btn-loading'));

    resolvePost?.({ data: { data: true } });

    await waitFor(() => expect(killButton).not.toHaveClass('ant-btn-loading'));
  }, 10000);

  it('shows backend validation message when killing a log fails', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/logs') {
        return {
          data: {
            data: [{
              id: 13,
              jobGroup: 1,
              jobId: 8,
              executorAddress: 'http://executor',
              executorHandler: 'killFailHandler',
              triggerCode: 200,
              triggerMsg: '',
              handleCode: 0,
              handleMsg: ''
            }]
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    vi.spyOn(api, 'post').mockRejectedValue({
      response: {
        data: {
          msg: '日志已结束'
        }
      }
    });
    const messageErrorSpy = vi.spyOn(message, 'error').mockImplementation(() => undefined as never);
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <LogsPage />
      </QueryClientProvider>
    );

    const row = await screen.findByRole('row', { name: /13 8 http:\/\/executor killFailHandler 成功 运行中/ });
    fireEvent.click(within(row).getByRole('button', { name: /终止/ }));
    fireEvent.click(await screen.findByRole('button', { name: '确认终止 13' }));

    await waitFor(() => expect(messageErrorSpy).toHaveBeenCalledWith('日志已结束'));
  });

  it('disables kill action for completed logs', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/logs') {
        return {
          data: {
            data: [{
              id: 14,
              jobGroup: 1,
              jobId: 9,
              executorAddress: 'http://executor',
              executorHandler: 'completedHandler',
              triggerCode: 200,
              triggerMsg: '',
              handleCode: 200,
              handleMsg: ''
            }]
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <LogsPage />
      </QueryClientProvider>
    );

    const row = await screen.findByRole('row', { name: /14 9 http:\/\/executor completedHandler 成功 成功/ });
    expect(within(row).getByRole('button', { name: /终止/ })).toBeDisabled();
  });

  it('clears logs from the log page', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/logs') {
        return { data: { data: [] } };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const postSpy = vi.spyOn(api, 'post').mockResolvedValue({ data: { data: true } });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <LogsPage />
      </QueryClientProvider>
    );

    fireEvent.click(await screen.findByRole('button', { name: /清理日志/ }));
    await waitFor(() => expect(postSpy).toHaveBeenCalledWith('/joblog/clearLog', expect.any(URLSearchParams)));
    const clearBody = postSpy.mock.calls.find(([url]) => url === '/joblog/clearLog')?.[1] as URLSearchParams;
    expect(clearBody.get('jobGroup')).toBe('0');
    expect(clearBody.get('jobId')).toBe('0');
    expect(clearBody.get('type')).toBe('9');
  });

  it('shows success message after clearing logs', async () => {
    const getSpy = vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/logs') {
        const logListCallCount = getSpy.mock.calls.filter(([calledUrl]) => calledUrl === '/api/logs').length;
        return logListCallCount >= 2
          ? { data: { data: [] } }
          : {
              data: {
                data: [
                  {
                    id: 31,
                    jobId: 9,
                    jobGroup: 7,
                    executorAddress: 'http://127.0.0.1:9999',
                    executorHandler: 'demoHandler',
                    triggerCode: 200,
                    triggerMsg: 'ok',
                    handleCode: 200,
                    handleMsg: 'done',
                    triggerTime: '2024-01-01 10:00:00'
                  }
                ]
              }
            };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const postSpy = vi.spyOn(api, 'post').mockResolvedValue({ data: { data: true } });
    const messageSuccessSpy = vi.spyOn(message, 'success').mockImplementation(() => undefined as never);
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <LogsPage />
      </QueryClientProvider>
    );

    fireEvent.click(await screen.findByRole('button', { name: /清理日志/ }));

    await waitFor(() => expect(postSpy).toHaveBeenCalledWith('/joblog/clearLog', expect.any(URLSearchParams)));
    await waitFor(() => expect(messageSuccessSpy).toHaveBeenCalledWith('已清理'));
    await waitFor(() => expect(getSpy.mock.calls.filter(([url]) => url === '/api/logs')).toHaveLength(2));
    await waitFor(() => expect(screen.queryByRole('row', { name: /31 9 http:\/\/127.0.0.1:9999 demoHandler/ })).not.toBeInTheDocument());
  });

  it('shows a pending submit state while clearing logs', async () => {
    let resolvePost: ((value: { data: { data: boolean } }) => void) | undefined;
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/logs') {
        return { data: { data: [] } };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    vi.spyOn(api, 'post').mockImplementation(() => new Promise((resolve) => {
      resolvePost = resolve;
    }));
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <LogsPage />
      </QueryClientProvider>
    );

    const clearButton = await screen.findByRole('button', { name: /清理日志/ });
    fireEvent.click(clearButton);

    await waitFor(() => expect(clearButton).toHaveClass('ant-btn-loading'));

    resolvePost?.({ data: { data: true } });

    await waitFor(() => expect(clearButton).not.toHaveClass('ant-btn-loading'));
  });

  it('clears logs with the currently selected executor and job scope', async () => {
    const getSpy = vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/logs') {
        return { data: { data: [] } };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const postSpy = vi.spyOn(api, 'post').mockResolvedValue({ data: { data: true } });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <LogsPage />
      </QueryClientProvider>
    );

    await waitFor(() => expect(getSpy).toHaveBeenCalledWith('/api/logs', { params: {} }));
    fireEvent.change(screen.getByLabelText('筛选执行器'), { target: { value: '7' } });
    fireEvent.change(screen.getByLabelText('筛选任务'), { target: { value: '9' } });
    fireEvent.submit(screen.getByRole('spinbutton', { name: '筛选执行器' }).closest('form') as HTMLFormElement);

    await waitFor(() => expect(getSpy).toHaveBeenLastCalledWith('/api/logs', {
      params: {
        jobGroup: 7,
        jobId: 9
      }
    }));

    fireEvent.click(await screen.findByRole('button', { name: /清理日志/ }));

    await waitFor(() => expect(postSpy).toHaveBeenCalledWith('/joblog/clearLog', expect.any(URLSearchParams)));
    const clearBody = postSpy.mock.calls.find(([url]) => url === '/joblog/clearLog')?.[1] as URLSearchParams;
    expect(clearBody.get('jobGroup')).toBe('7');
    expect(clearBody.get('jobId')).toBe('9');
    expect(clearBody.get('type')).toBe('9');
  });

  it('shows backend validation message when clearing logs fails', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/logs') {
        return { data: { data: [] } };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    vi.spyOn(api, 'post').mockRejectedValue({
      response: {
        data: {
          msg: '清理类型无效'
        }
      }
    });
    const messageErrorSpy = vi.spyOn(message, 'error').mockImplementation(() => undefined as never);
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <LogsPage />
      </QueryClientProvider>
    );

    fireEvent.click(await screen.findByRole('button', { name: /清理日志/ }));

    await waitFor(() => expect(messageErrorSpy).toHaveBeenCalledWith('清理类型无效'));
  });

  it('maps log trigger time range to upstream filterTime', () => {
    const result = toLogListFilters({
      jobGroup: 2,
      triggerStart: '2026-06-06 10:00:00',
      triggerEnd: '2026-06-06 11:00:00'
    });

    expect(result).toEqual({
      jobGroup: 2,
      filterTime: '2026-06-06 10:00:00 - 2026-06-06 11:00:00'
    });
  });

  it('submits log filters from the toolbar with upstream filterTime shape', async () => {
    const getSpy = vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        data: []
      }
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <LogsPage />
      </QueryClientProvider>
    );

    await waitFor(() => expect(getSpy).toHaveBeenCalledWith('/api/logs', { params: {} }));
    fireEvent.change(screen.getByLabelText('筛选执行器'), { target: { value: '3' } });
    fireEvent.change(screen.getByLabelText('筛选任务'), { target: { value: '9' } });
    fireEvent.mouseDown(screen.getByRole('combobox', { name: '日志状态' }));
    fireEvent.click(await screen.findByText('失败'));
    fireEvent.change(screen.getByLabelText('搜索 Handler'), { target: { value: 'demoHandler' } });
    fireEvent.change(screen.getByLabelText('开始时间'), { target: { value: '2026-06-06 10:00:00' } });
    fireEvent.change(screen.getByLabelText('结束时间'), { target: { value: '2026-06-06 11:00:00' } });
    fireEvent.submit(screen.getByRole('spinbutton', { name: '筛选执行器' }).closest('form') as HTMLFormElement);

    await waitFor(() => expect(getSpy).toHaveBeenLastCalledWith('/api/logs', {
      params: {
        jobGroup: 3,
        jobId: 9,
        logStatus: 2,
        executorHandler: 'demoHandler',
        filterTime: '2026-06-06 10:00:00 - 2026-06-06 11:00:00'
      }
    }));
  });

  it('clears log search filters back to an empty request after reset', async () => {
    const getSpy = vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        data: []
      }
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <LogsPage />
      </QueryClientProvider>
    );

    await waitFor(() => expect(getSpy).toHaveBeenCalledWith('/api/logs', { params: {} }));
    fireEvent.change(screen.getByLabelText('筛选执行器'), { target: { value: '3' } });
    fireEvent.change(screen.getByLabelText('筛选任务'), { target: { value: '9' } });
    fireEvent.mouseDown(screen.getByRole('combobox', { name: '日志状态' }));
    fireEvent.click(await screen.findByText('失败'));
    fireEvent.change(screen.getByLabelText('搜索 Handler'), { target: { value: 'demoHandler' } });
    fireEvent.change(screen.getByLabelText('开始时间'), { target: { value: '2026-06-06 10:00:00' } });
    fireEvent.change(screen.getByLabelText('结束时间'), { target: { value: '2026-06-06 11:00:00' } });
    fireEvent.submit(screen.getByRole('spinbutton', { name: '筛选执行器' }).closest('form') as HTMLFormElement);

    await waitFor(() => expect(getSpy).toHaveBeenLastCalledWith('/api/logs', {
      params: {
        jobGroup: 3,
        jobId: 9,
        logStatus: 2,
        executorHandler: 'demoHandler',
        filterTime: '2026-06-06 10:00:00 - 2026-06-06 11:00:00'
      }
    }));

    fireEvent.click(screen.getByRole('button', { name: /重\s*置/ }));

    await waitFor(() => expect(getSpy).toHaveBeenLastCalledWith('/api/logs', { params: {} }));
  });
});

describe('JobsPage', () => {
  it('submits job list filters from the toolbar', async () => {
    const getSpy = vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        data: []
      }
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobsPage />
      </QueryClientProvider>
    );

    await waitFor(() => expect(getSpy).toHaveBeenCalledWith('/api/jobs', { params: {} }));
    fireEvent.change(screen.getByLabelText('执行器'), { target: { value: '7' } });
    fireEvent.mouseDown(screen.getByRole('combobox', { name: '筛选状态' }));
    fireEvent.click(await screen.findByText('运行中'));
    fireEvent.change(screen.getByLabelText('搜索任务'), { target: { value: 'nightly import' } });
    fireEvent.change(screen.getByLabelText('搜索 Handler'), { target: { value: 'demoHandler' } });
    fireEvent.change(screen.getByLabelText('搜索负责人'), { target: { value: 'ops' } });
    fireEvent.submit(screen.getByRole('spinbutton', { name: '执行器' }).closest('form') as HTMLFormElement);

    await waitFor(() => expect(getSpy).toHaveBeenLastCalledWith('/api/jobs', {
      params: {
        jobGroup: 7,
        triggerStatus: 1,
        jobDesc: 'nightly import',
        executorHandler: 'demoHandler',
        author: 'ops'
      }
    }));
  });

  it('clears job list filters back to an empty request after reset', async () => {
    const getSpy = vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        data: []
      }
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobsPage />
      </QueryClientProvider>
    );

    await waitFor(() => expect(getSpy).toHaveBeenCalledWith('/api/jobs', { params: {} }));
    fireEvent.change(screen.getByLabelText('执行器'), { target: { value: '7' } });
    fireEvent.mouseDown(screen.getByRole('combobox', { name: '筛选状态' }));
    fireEvent.click(await screen.findByText('运行中'));
    fireEvent.change(screen.getByLabelText('搜索任务'), { target: { value: 'nightly import' } });
    fireEvent.change(screen.getByLabelText('搜索 Handler'), { target: { value: 'demoHandler' } });
    fireEvent.change(screen.getByLabelText('搜索负责人'), { target: { value: 'ops' } });
    fireEvent.submit(screen.getByRole('spinbutton', { name: '执行器' }).closest('form') as HTMLFormElement);

    await waitFor(() => expect(getSpy).toHaveBeenLastCalledWith('/api/jobs', {
      params: {
        jobGroup: 7,
        triggerStatus: 1,
        jobDesc: 'nightly import',
        executorHandler: 'demoHandler',
        author: 'ops'
      }
    }));

    fireEvent.click(screen.getByRole('button', { name: /重\s*置/ }));

    await waitFor(() => expect(getSpy).toHaveBeenLastCalledWith('/api/jobs', { params: {} }));
  });

  it('previews next trigger times from the job editor', async () => {
    const getSpy = vi.spyOn(api, 'get').mockImplementation(async (url: string, config?: { params?: Record<string, string> }) => {
      if (url === '/api/jobs') {
        return { data: { data: [] } };
      }
      if (url === '/jobinfo/nextTriggerTime') {
        expect(config?.params).toEqual({
          scheduleType: 'CRON',
          scheduleConf: '0/5 * * * * ?'
        });
        return {
          data: {
            content: ['2026-06-06 10:00:00', '2026-06-06 10:05:00']
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });

    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobsPage />
      </QueryClientProvider>
    );

    fireEvent.click(screen.getByRole('button', { name: /新增任务/ }));
    fireEvent.change(screen.getByLabelText('任务描述'), { target: { value: 'preview job' } });
    fireEvent.change(screen.getByLabelText('执行器 ID'), { target: { value: '1' } });
    fireEvent.change(screen.getByLabelText('负责人'), { target: { value: 'tester' } });
    fireEvent.change(screen.getByLabelText('Cron / 间隔配置'), { target: { value: '0/5 * * * * ?' } });
    fireEvent.change(screen.getByLabelText('JobHandler'), { target: { value: 'previewHandler' } });

    fireEvent.click(screen.getByRole('button', { name: '预览未来 5 次触发时间' }));

    expect(await screen.findByText('2026-06-06 10:00:00')).toBeInTheDocument();
    expect(screen.getByText('2026-06-06 10:05:00')).toBeInTheDocument();
    expect(getSpy).toHaveBeenCalledWith('/jobinfo/nextTriggerTime', {
      params: {
        scheduleType: 'CRON',
        scheduleConf: '0/5 * * * * ?'
      }
    });
  });

  it('shows backend validation message when previewing next trigger times fails', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/jobs') {
        return { data: { data: [] } };
      }
      if (url === '/jobinfo/nextTriggerTime') {
        throw {
          response: {
            data: {
              msg: 'Cron 表达式无效'
            }
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const messageErrorSpy = vi.spyOn(message, 'error').mockImplementation(() => undefined as never);
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobsPage />
      </QueryClientProvider>
    );

    fireEvent.click(screen.getByRole('button', { name: /新增任务/ }));
    fireEvent.change(screen.getByLabelText('任务描述'), { target: { value: 'preview error job' } });
    fireEvent.change(screen.getByLabelText('执行器 ID'), { target: { value: '1' } });
    fireEvent.change(screen.getByLabelText('负责人'), { target: { value: 'tester' } });
    fireEvent.change(screen.getByLabelText('Cron / 间隔配置'), { target: { value: 'invalid cron' } });
    fireEvent.change(screen.getByLabelText('JobHandler'), { target: { value: 'previewHandler' } });

    fireEvent.click(screen.getByRole('button', { name: '预览未来 5 次触发时间' }));

    await waitFor(() => expect(messageErrorSpy).toHaveBeenCalledWith('Cron 表达式无效'));
  });

  it('clears previous preview results after a later preview request fails', async () => {
    let previewCalls = 0;
    vi.spyOn(api, 'get').mockImplementation(async (url: string, config?: { params?: Record<string, string> }) => {
      if (url === '/api/jobs') {
        return { data: { data: [] } };
      }
      if (url === '/jobinfo/nextTriggerTime') {
        previewCalls += 1;
        if (previewCalls === 1) {
          expect(config?.params).toEqual({
            scheduleType: 'CRON',
            scheduleConf: '0/5 * * * * ?'
          });
          return {
            data: {
              content: ['2026-06-07 10:00:00', '2026-06-07 10:05:00']
            }
          };
        }
        expect(config?.params).toEqual({
          scheduleType: 'CRON',
          scheduleConf: 'bad cron'
        });
        throw {
          response: {
            data: {
              msg: 'Cron 表达式无效'
            }
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const messageErrorSpy = vi.spyOn(message, 'error').mockImplementation(() => undefined as never);
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobsPage />
      </QueryClientProvider>
    );

    fireEvent.click(screen.getByRole('button', { name: /新增任务/ }));
    fireEvent.change(screen.getByLabelText('任务描述'), { target: { value: 'preview retry job' } });
    fireEvent.change(screen.getByLabelText('执行器 ID'), { target: { value: '1' } });
    fireEvent.change(screen.getByLabelText('负责人'), { target: { value: 'tester' } });
    fireEvent.change(screen.getByLabelText('Cron / 间隔配置'), { target: { value: '0/5 * * * * ?' } });
    fireEvent.change(screen.getByLabelText('JobHandler'), { target: { value: 'previewRetryHandler' } });

    fireEvent.click(screen.getByRole('button', { name: '预览未来 5 次触发时间' }));

    expect(await screen.findByText('2026-06-07 10:00:00')).toBeInTheDocument();
    expect(screen.getByText('2026-06-07 10:05:00')).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText('Cron / 间隔配置'), { target: { value: 'bad cron' } });
    fireEvent.click(screen.getByRole('button', { name: '预览未来 5 次触发时间' }));

    await waitFor(() => expect(messageErrorSpy).toHaveBeenCalledWith('Cron 表达式无效'));
    await waitFor(() => expect(screen.queryByText('2026-06-07 10:00:00')).not.toBeInTheDocument());
    expect(screen.queryByText('2026-06-07 10:05:00')).not.toBeInTheDocument();
    expect(screen.getByText('填写调度类型和配置后可预览未来 5 次触发时间')).toBeInTheDocument();
  });

  it('resets stale job editor fields and preview results after canceling and reopening a new dialog', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string, config?: { params?: Record<string, string> }) => {
      if (url === '/api/jobs') {
        return { data: { data: [] } };
      }
      if (url === '/jobinfo/nextTriggerTime') {
        expect(config?.params).toEqual({
          scheduleType: 'CRON',
          scheduleConf: '0 0 10 * * ?'
        });
        return {
          data: {
            content: ['2026-06-07 10:00:00']
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobsPage />
      </QueryClientProvider>
    );

    fireEvent.click(screen.getByRole('button', { name: /新增任务/ }));
    fireEvent.change(screen.getByLabelText('任务描述'), { target: { value: 'Stale Job' } });
    fireEvent.change(screen.getByLabelText('执行器 ID'), { target: { value: '1' } });
    fireEvent.change(screen.getByLabelText('负责人'), { target: { value: 'stale-owner' } });
    fireEvent.change(screen.getByLabelText('Cron / 间隔配置'), { target: { value: '0 0 10 * * ?' } });
    fireEvent.change(screen.getByLabelText('JobHandler'), { target: { value: 'staleHandler' } });
    fireEvent.click(screen.getByRole('button', { name: '预览未来 5 次触发时间' }));

    expect(await screen.findByText('2026-06-07 10:00:00')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    fireEvent.click(screen.getByRole('button', { name: /新增任务/ }));

    await waitFor(() => {
      expect(screen.getByLabelText('任务描述')).toHaveValue('');
      expect(screen.getByLabelText('负责人')).toHaveValue('');
      expect(screen.getByLabelText('Cron / 间隔配置')).toHaveValue('');
      expect(screen.queryByText('2026-06-07 10:00:00')).not.toBeInTheDocument();
      expect(screen.getByText('填写调度类型和配置后可预览未来 5 次触发时间')).toBeInTheDocument();
    });
  });

  it('submits a new job and closes the editor after refreshing the list', async () => {
    const getSpy = vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/jobs') {
        const jobListCallCount = getSpy.mock.calls.filter(([calledUrl]) => calledUrl === '/api/jobs').length;
        return jobListCallCount >= 2
          ? {
              data: {
                data: [{
                  id: 18,
                  jobGroup: 3,
                  scheduleType: 'CRON',
                  scheduleConf: '0 0 6 * * ?',
                  misfireStrategy: 'DO_NOTHING',
                  executorRouteStrategy: 'FIRST',
                  executorBlockStrategy: 'SERIAL_EXECUTION',
                  executorTimeout: 0,
                  executorFailRetryCount: 0,
                  glueType: 'BEAN',
                  jobDesc: 'created job',
                  author: 'ops',
                  executorHandler: 'createdHandler',
                  executorParam: '',
                  alarmEmail: '',
                  childJobId: '',
                  triggerStatus: 0
                }]
              }
            }
          : { data: { data: [] } };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const postSpy = vi.spyOn(api, 'post').mockResolvedValue({ data: { data: true } });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobsPage />
      </QueryClientProvider>
    );

    fireEvent.click(screen.getByRole('button', { name: /新增任务/ }));
    fireEvent.change(screen.getByLabelText('任务描述'), { target: { value: 'created job' } });
    fireEvent.change(screen.getByLabelText('执行器 ID'), { target: { value: '3' } });
    fireEvent.change(screen.getByLabelText('负责人'), { target: { value: 'ops' } });
    fireEvent.change(screen.getByLabelText('Cron / 间隔配置'), { target: { value: '0 0 6 * * ?' } });
    fireEvent.change(screen.getByLabelText('JobHandler'), { target: { value: 'createdHandler' } });

    fireEvent.click(screen.getByRole('button', { name: 'OK' }));

    await waitFor(() => expect(postSpy).toHaveBeenCalledWith('/api/jobs', {
      jobGroup: 3,
      scheduleType: 'CRON',
      scheduleConf: '0 0 6 * * ?',
      misfireStrategy: 'DO_NOTHING',
      executorRouteStrategy: 'FIRST',
      executorBlockStrategy: 'SERIAL_EXECUTION',
      executorTimeout: 0,
      executorFailRetryCount: 0,
      glueType: 'BEAN',
      jobDesc: 'created job',
      author: 'ops',
      executorHandler: 'createdHandler',
      executorParam: '',
      alarmEmail: '',
      childJobId: ''
    }));
    await waitFor(() => expect(getSpy.mock.calls.filter(([url]) => url === '/api/jobs')).toHaveLength(2));
    await waitFor(() => expect(screen.queryByRole('dialog', { name: '新增 / 编辑任务' })).not.toBeInTheDocument());
    const newRow = await screen.findByRole('row', { name: /created job ops CRON 0 0 6 \* \* \? FIRST \/ SERIAL_EXECUTION DO_NOTHING \/ 重试 0 createdHandler 已停止/ });
    expect(within(newRow).getByText('created job')).toBeInTheDocument();
    expect(within(newRow).getByText('ops')).toBeInTheDocument();
    expect(within(newRow).getByText('createdHandler')).toBeInTheDocument();
  });

  it('shows a pending submit state while saving a new job', async () => {
    let resolvePost: ((value: { data: { data: boolean } }) => void) | undefined;
    vi.spyOn(api, 'get').mockResolvedValue({ data: { data: [] } });
    vi.spyOn(api, 'post').mockImplementation(() => new Promise((resolve) => {
      resolvePost = resolve;
    }));
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobsPage />
      </QueryClientProvider>
    );

    fireEvent.click(screen.getByRole('button', { name: /新增任务/ }));
    fireEvent.change(screen.getByLabelText('任务描述'), { target: { value: 'pending job' } });
    fireEvent.change(screen.getByLabelText('执行器 ID'), { target: { value: '3' } });
    fireEvent.change(screen.getByLabelText('负责人'), { target: { value: 'ops' } });
    fireEvent.change(screen.getByLabelText('Cron / 间隔配置'), { target: { value: '0 0 6 * * ?' } });
    fireEvent.change(screen.getByLabelText('JobHandler'), { target: { value: 'pendingHandler' } });

    await screen.findByRole('dialog', { name: '新增 / 编辑任务' });
    const confirmButton = () => document.body.querySelector('.ant-modal-footer .ant-btn-primary') as HTMLButtonElement | null;
    expect(confirmButton()).not.toBeNull();
    fireEvent.click(confirmButton()!);

    await waitFor(() => expect(confirmButton()).toHaveClass('ant-btn-loading'));

    resolvePost?.({ data: { data: true } });

    await waitFor(() => expect(screen.queryByRole('dialog', { name: '新增 / 编辑任务' })).not.toBeInTheDocument());
  });

  it('starts a stopped job from the list', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/jobs') {
        return {
          data: {
            data: [{
              id: 8,
              jobGroup: 1,
              jobDesc: 'nightly import',
              author: 'ops',
              scheduleType: 'CRON',
              scheduleConf: '0 0 1 * * ?',
              executorRouteStrategy: 'FIRST',
              executorHandler: 'importHandler',
              triggerStatus: 0
            }]
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const postSpy = vi.spyOn(api, 'post').mockResolvedValue({ data: { data: true } });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobsPage />
      </QueryClientProvider>
    );

    const row = await screen.findByRole('row', { name: /nightly import ops CRON 0 0 1 \* \* \? FIRST \/ SERIAL_EXECUTION DO_NOTHING \/ 重试 0 importHandler 已停止/ });
    fireEvent.click(within(row).getByRole('button', { name: '启动' }));
    const confirm = document.body.querySelector('.ant-popconfirm-buttons .ant-btn-primary') as HTMLButtonElement | null;
    expect(confirm).not.toBeNull();
    fireEvent.click(confirm!);

    await waitFor(() => expect(postSpy).toHaveBeenCalledWith('/api/jobs/8/start'));
  });

  it('shows success message after starting a stopped job', async () => {
    let jobStatus = 0;
    const getSpy = vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/jobs') {
        return {
          data: {
            data: [{
              id: 28,
              jobGroup: 1,
              jobDesc: 'start success job',
              author: 'ops',
              scheduleType: 'CRON',
              scheduleConf: '0 0 1 * * ?',
              executorRouteStrategy: 'FIRST',
              executorHandler: 'startSuccessHandler',
              triggerStatus: jobStatus
            }]
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const postSpy = vi.spyOn(api, 'post').mockImplementation(async () => {
      jobStatus = 1;
      return { data: { data: true } };
    });
    const messageSuccessSpy = vi.spyOn(message, 'success').mockImplementation(() => undefined as never);
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobsPage />
      </QueryClientProvider>
    );

    const startRow = await screen.findByRole('row', { name: /start success job ops CRON 0 0 1 \* \* \? FIRST \/ SERIAL_EXECUTION DO_NOTHING \/ 重试 0 startSuccessHandler 已停止/ });
    fireEvent.click(within(startRow).getByRole('button', { name: '启动' }));
    let confirm = document.body.querySelector('.ant-popconfirm-buttons .ant-btn-primary') as HTMLButtonElement | null;
    expect(confirm).not.toBeNull();
    fireEvent.click(confirm!);
    await waitFor(() => expect(messageSuccessSpy).toHaveBeenCalledWith('已启动'));
    expect(postSpy).toHaveBeenCalledWith('/api/jobs/28/start');
    await waitFor(() => expect(getSpy.mock.calls.filter(([url]) => url === '/api/jobs')).toHaveLength(2));
    const refreshedRow = await screen.findByRole('row', { name: /start success job ops CRON 0 0 1 \* \* \? FIRST \/ SERIAL_EXECUTION DO_NOTHING \/ 重试 0 startSuccessHandler 运行中/ });
    expect(within(refreshedRow).queryByRole('button', { name: '启动' })).not.toBeInTheDocument();
    expect(within(refreshedRow).getByRole('button', { name: '停止' })).toBeInTheDocument();
  }, 10000);

  it('shows backend validation message when starting a job fails', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/jobs') {
        return {
          data: {
            data: [{
              id: 18,
              jobGroup: 1,
              jobDesc: 'blocked start',
              author: 'ops',
              scheduleType: 'CRON',
              scheduleConf: '0 0 1 * * ?',
              executorRouteStrategy: 'FIRST',
              executorHandler: 'blockedStartHandler',
              triggerStatus: 0
            }]
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    vi.spyOn(api, 'post').mockRejectedValue({
      response: {
        data: {
          msg: '任务配置不完整'
        }
      }
    });
    const messageErrorSpy = vi.spyOn(message, 'error').mockImplementation(() => undefined as never);
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobsPage />
      </QueryClientProvider>
    );

    const row = await screen.findByRole('row', { name: /blocked start ops CRON 0 0 1 \* \* \? FIRST \/ SERIAL_EXECUTION DO_NOTHING \/ 重试 0 blockedStartHandler 已停止/ });
    fireEvent.click(within(row).getByRole('button', { name: '启动' }));
    const confirm = document.body.querySelector('.ant-popconfirm-buttons .ant-btn-primary') as HTMLButtonElement | null;
    expect(confirm).not.toBeNull();
    fireEvent.click(confirm!);

    await waitFor(() => expect(messageErrorSpy).toHaveBeenCalledWith('任务配置不完整'));
  });

  it('stops a running job from the list', async () => {
    const getSpy = vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/jobs') {
        return {
          data: {
            data: getSpy.mock.calls.filter(([calledUrl]) => calledUrl === '/api/jobs').length > 1
              ? [{
                  id: 9,
                  jobGroup: 1,
                  jobDesc: 'running import',
                  author: 'ops',
                  scheduleType: 'CRON',
                  scheduleConf: '0 0 2 * * ?',
                  executorRouteStrategy: 'FIRST',
                  executorHandler: 'runningHandler',
                  triggerStatus: 0
                }]
              : [{
                  id: 9,
                  jobGroup: 1,
                  jobDesc: 'running import',
                  author: 'ops',
                  scheduleType: 'CRON',
                  scheduleConf: '0 0 2 * * ?',
                  executorRouteStrategy: 'FIRST',
                  executorHandler: 'runningHandler',
                  triggerStatus: 1
                }]
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const postSpy = vi.spyOn(api, 'post').mockResolvedValue({ data: { data: true } });
    const messageSuccessSpy = vi.spyOn(message, 'success').mockImplementation(() => undefined as never);
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobsPage />
      </QueryClientProvider>
    );

    const row = await screen.findByRole('row', { name: /running import ops CRON 0 0 2 \* \* \? FIRST \/ SERIAL_EXECUTION DO_NOTHING \/ 重试 0 runningHandler 运行中/ });
    fireEvent.click(within(row).getByRole('button', { name: '停止' }));
    const confirm = document.body.querySelector('.ant-popconfirm-buttons .ant-btn-primary') as HTMLButtonElement | null;
    expect(confirm).not.toBeNull();
    fireEvent.click(confirm!);

    await waitFor(() => expect(postSpy).toHaveBeenCalledWith('/api/jobs/9/stop'));
    await waitFor(() => expect(messageSuccessSpy).toHaveBeenCalledWith('已停止'));
    await waitFor(() => expect(getSpy.mock.calls.filter(([url]) => url === '/api/jobs')).toHaveLength(2));
    const refreshedRow = await screen.findByRole('row', { name: /running import ops CRON 0 0 2 \* \* \? FIRST \/ SERIAL_EXECUTION DO_NOTHING \/ 重试 0 runningHandler 已停止/ });
    expect(within(refreshedRow).queryByRole('button', { name: '停止' })).not.toBeInTheDocument();
    expect(within(refreshedRow).getByRole('button', { name: '启动' })).toBeInTheDocument();
  });

  it('shows backend validation message when stopping a job fails', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/jobs') {
        return {
          data: {
            data: [{
              id: 19,
              jobGroup: 1,
              jobDesc: 'blocked stop',
              author: 'ops',
              scheduleType: 'CRON',
              scheduleConf: '0 0 2 * * ?',
              executorRouteStrategy: 'FIRST',
              executorHandler: 'blockedStopHandler',
              triggerStatus: 1
            }]
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    vi.spyOn(api, 'post').mockRejectedValue({
      response: {
        data: {
          msg: '任务当前不可停止'
        }
      }
    });
    const messageErrorSpy = vi.spyOn(message, 'error').mockImplementation(() => undefined as never);
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobsPage />
      </QueryClientProvider>
    );

    const row = await screen.findByRole('row', { name: /blocked stop ops CRON 0 0 2 \* \* \? FIRST \/ SERIAL_EXECUTION DO_NOTHING \/ 重试 0 blockedStopHandler 运行中/ });
    fireEvent.click(within(row).getByRole('button', { name: '停止' }));
    const confirm = document.body.querySelector('.ant-popconfirm-buttons .ant-btn-primary') as HTMLButtonElement | null;
    expect(confirm).not.toBeNull();
    fireEvent.click(confirm!);

    await waitFor(() => expect(messageErrorSpy).toHaveBeenCalledWith('任务当前不可停止'));
  });

  it('triggers a job from the list', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/jobs') {
        return {
          data: {
            data: [{
              id: 10,
              jobGroup: 1,
              jobDesc: 'adhoc import',
              author: 'ops',
              scheduleType: 'CRON',
              scheduleConf: '0 0 3 * * ?',
              executorRouteStrategy: 'FIRST',
              executorHandler: 'adhocHandler',
              triggerStatus: 1
            }]
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const postSpy = vi.spyOn(api, 'post').mockResolvedValue({ data: { data: true } });
    const messageSuccessSpy = vi.spyOn(message, 'success').mockImplementation(() => undefined as never);
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobsPage />
      </QueryClientProvider>
    );

    const row = await screen.findByRole('row', { name: /adhoc import ops CRON 0 0 3 \* \* \? FIRST \/ SERIAL_EXECUTION DO_NOTHING \/ 重试 0 adhocHandler 运行中/ });
    fireEvent.click(within(row).getByRole('button', { name: '触发' }));

    await waitFor(() => expect(postSpy).toHaveBeenCalledWith('/api/jobs/10/trigger'));
    await waitFor(() => expect(messageSuccessSpy).toHaveBeenCalledWith('已触发'));
  });

  it('shows backend validation message when triggering a job fails', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/jobs') {
        return {
          data: {
            data: [{
              id: 20,
              jobGroup: 1,
              jobDesc: 'blocked trigger',
              author: 'ops',
              scheduleType: 'CRON',
              scheduleConf: '0 0 3 * * ?',
              executorRouteStrategy: 'FIRST',
              executorHandler: 'blockedTriggerHandler',
              triggerStatus: 1
            }]
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    vi.spyOn(api, 'post').mockRejectedValue({
      response: {
        data: {
          msg: '执行器离线'
        }
      }
    });
    const messageErrorSpy = vi.spyOn(message, 'error').mockImplementation(() => undefined as never);
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobsPage />
      </QueryClientProvider>
    );

    const row = await screen.findByRole('row', { name: /blocked trigger ops CRON 0 0 3 \* \* \? FIRST \/ SERIAL_EXECUTION DO_NOTHING \/ 重试 0 blockedTriggerHandler 运行中/ });
    fireEvent.click(within(row).getByRole('button', { name: '触发' }));

    await waitFor(() => expect(messageErrorSpy).toHaveBeenCalledWith('执行器离线'));
  });

  it('deletes a job from the list', async () => {
    const getSpy = vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/jobs') {
        return {
          data: {
            data: getSpy.mock.calls.filter(([calledUrl]) => calledUrl === '/api/jobs').length > 1
              ? []
              : [{
                  id: 11,
                  jobGroup: 1,
                  jobDesc: 'cleanup import',
                  author: 'ops',
                  scheduleType: 'CRON',
                  scheduleConf: '0 0 4 * * ?',
                  executorRouteStrategy: 'FIRST',
                  executorHandler: 'cleanupHandler',
                  triggerStatus: 0
                }]
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const deleteSpy = vi.spyOn(api, 'delete').mockResolvedValue({ data: { data: true } });
    const messageSuccessSpy = vi.spyOn(message, 'success').mockImplementation(() => undefined as never);
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobsPage />
      </QueryClientProvider>
    );

    const row = await screen.findByRole('row', { name: /cleanup import ops CRON 0 0 4 \* \* \? FIRST \/ SERIAL_EXECUTION DO_NOTHING \/ 重试 0 cleanupHandler 已停止/ });
    fireEvent.click(within(row).getByRole('button', { name: '删除' }));
    const confirm = document.body.querySelector('.ant-popconfirm-buttons .ant-btn-primary') as HTMLButtonElement | null;
    expect(confirm).not.toBeNull();
    fireEvent.click(confirm!);

    await waitFor(() => expect(deleteSpy).toHaveBeenCalledWith('/api/jobs/11'));
    await waitFor(() => expect(messageSuccessSpy).toHaveBeenCalledWith('已删除'));
    await waitFor(() => expect(getSpy.mock.calls.filter(([url]) => url === '/api/jobs')).toHaveLength(2));
    await waitFor(() => expect(screen.queryByRole('row', { name: /cleanup import ops CRON 0 0 4 \* \* \? FIRST \/ SERIAL_EXECUTION DO_NOTHING \/ 重试 0 cleanupHandler 已停止/ })).not.toBeInTheDocument());
  });

  it('backfills advanced job fields when opening the editor for an existing job', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/jobs') {
        return {
          data: {
            data: [{
              id: 12,
              jobGroup: 3,
              jobDesc: 'advanced import',
              author: 'ops',
              scheduleType: 'CRON',
              scheduleConf: '0 15 4 * * ?',
              misfireStrategy: 'FIRE_ONCE_NOW',
              executorRouteStrategy: 'ROUND',
              executorBlockStrategy: 'DISCARD_LATER',
              executorTimeout: 120,
              executorFailRetryCount: 3,
              glueType: 'GLUE_SHELL',
              executorHandler: 'advancedHandler',
              executorParam: 'region=cn',
              childJobId: '9,10',
              alarmEmail: 'ops@example.com',
              triggerStatus: 1
            }]
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobsPage />
      </QueryClientProvider>
    );

    const row = await screen.findByRole('row', { name: /advanced import ops CRON 0 15 4 \* \* \? ROUND \/ DISCARD_LATER FIRE_ONCE_NOW \/ 重试 3 advancedHandler 运行中/ });
    fireEvent.click(within(row).getByRole('button', { name: '编辑' }));

    expect(await screen.findByDisplayValue('advanced import')).toBeInTheDocument();
    expect(screen.getByLabelText('执行器 ID')).toHaveValue('3');
    expect(screen.getByDisplayValue('ops')).toBeInTheDocument();
    expect(screen.getByDisplayValue('0 15 4 * * ?')).toBeInTheDocument();
    expect(screen.getByDisplayValue('advancedHandler')).toBeInTheDocument();

    fireEvent.click(screen.getByText('高级配置'));

    expect(await screen.findByDisplayValue('region=cn')).toBeInTheDocument();
    expect(screen.getByLabelText('任务超时时间（秒）')).toHaveValue('120');
    expect(screen.getByLabelText('失败重试次数')).toHaveValue('3');
    expect(screen.getByDisplayValue('9,10')).toBeInTheDocument();
    expect(screen.getByDisplayValue('ops@example.com')).toBeInTheDocument();
  });

  it('submits an edited job and closes the editor after refreshing the list', async () => {
    const getSpy = vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/jobs') {
        return {
          data: {
            data: getSpy.mock.calls.filter(([calledUrl]) => calledUrl === '/api/jobs').length > 1
              ? [{
                  id: 12,
                  jobGroup: 3,
                  jobDesc: 'advanced import v2',
                  author: 'platform',
                  scheduleType: 'CRON',
                  scheduleConf: '0 30 4 * * ?',
                  misfireStrategy: 'FIRE_ONCE_NOW',
                  executorRouteStrategy: 'ROUND',
                  executorBlockStrategy: 'DISCARD_LATER',
                  executorTimeout: 120,
                  executorFailRetryCount: 3,
                  glueType: 'GLUE_SHELL',
                  executorHandler: 'advancedHandlerV2',
                  executorParam: 'region=cn',
                  childJobId: '9,10',
                  alarmEmail: 'ops@example.com',
                  triggerStatus: 1
                }]
              : [{
                  id: 12,
                  jobGroup: 3,
                  jobDesc: 'advanced import',
                  author: 'ops',
                  scheduleType: 'CRON',
                  scheduleConf: '0 15 4 * * ?',
                  misfireStrategy: 'FIRE_ONCE_NOW',
                  executorRouteStrategy: 'ROUND',
                  executorBlockStrategy: 'DISCARD_LATER',
                  executorTimeout: 120,
                  executorFailRetryCount: 3,
                  glueType: 'GLUE_SHELL',
                  executorHandler: 'advancedHandler',
                  executorParam: 'region=cn',
                  childJobId: '9,10',
                  alarmEmail: 'ops@example.com',
                  triggerStatus: 1
                }]
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const postSpy = vi.spyOn(api, 'post').mockResolvedValue({ data: { data: true } });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobsPage />
      </QueryClientProvider>
    );

    const row = await screen.findByRole('row', { name: /advanced import ops CRON 0 15 4 \* \* \? ROUND \/ DISCARD_LATER FIRE_ONCE_NOW \/ 重试 3 advancedHandler 运行中/ });
    fireEvent.click(within(row).getByRole('button', { name: '编辑' }));

    fireEvent.change(await screen.findByLabelText('任务描述'), { target: { value: 'advanced import v2' } });
    fireEvent.change(screen.getByLabelText('负责人'), { target: { value: 'platform' } });
    fireEvent.change(screen.getByLabelText('Cron / 间隔配置'), { target: { value: '0 30 4 * * ?' } });
    fireEvent.change(screen.getByLabelText('JobHandler'), { target: { value: 'advancedHandlerV2' } });
    fireEvent.click(screen.getByRole('button', { name: 'OK' }));

    await waitFor(() => expect(postSpy).toHaveBeenCalledWith('/api/jobs', {
      jobGroup: 3,
      scheduleType: 'CRON',
      scheduleConf: '0 30 4 * * ?',
      misfireStrategy: 'FIRE_ONCE_NOW',
      executorRouteStrategy: 'ROUND',
      executorBlockStrategy: 'DISCARD_LATER',
      executorTimeout: 120,
      executorFailRetryCount: 3,
      glueType: 'GLUE_SHELL',
      jobDesc: 'advanced import v2',
      author: 'platform',
      executorHandler: 'advancedHandlerV2',
      executorParam: 'region=cn',
      alarmEmail: 'ops@example.com',
      childJobId: '9,10',
      id: 12,
      triggerStatus: 1
    }));
    await waitFor(() => expect(getSpy.mock.calls.filter(([url]) => url === '/api/jobs')).toHaveLength(2));
    await waitFor(() => expect(screen.queryByRole('dialog', { name: '新增 / 编辑任务' })).not.toBeInTheDocument());
    await screen.findByRole('row', { name: /advanced import v2 platform CRON 0 30 4 \* \* \? ROUND \/ DISCARD_LATER FIRE_ONCE_NOW \/ 重试 3 advancedHandlerV2 运行中/ });
    expect(screen.queryByRole('row', { name: /advanced import ops CRON 0 15 4 \* \* \? ROUND \/ DISCARD_LATER FIRE_ONCE_NOW \/ 重试 3 advancedHandler 运行中/ })).not.toBeInTheDocument();
  });

  it('opens GLUE editor, backfills history, and saves a new version', async () => {
    const getSpy = vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/jobs') {
        return {
          data: {
            data: [{
              id: 1,
              jobGroup: 1,
              jobDesc: 'script job',
              author: 'tester',
              scheduleType: 'CRON',
              scheduleConf: '0/5 * * * * ?',
              executorRouteStrategy: 'FIRST',
              executorHandler: 'demoHandler',
              glueType: 'GLUE_SHELL',
              triggerStatus: 0
            }]
          }
        };
      }
      if (url === '/api/jobs/1/glue') {
        return { data: { data: { id: 2, jobId: 1, glueType: 'GLUE_SHELL', glueSource: 'echo latest', glueRemark: 'latest' } } };
      }
      if (url === '/api/jobs/1/glue/history') {
        return {
          data: {
            data: [
              { id: 2, jobId: 1, glueType: 'GLUE_SHELL', glueSource: 'echo latest', glueRemark: 'latest', updateTime: '2026-06-06T10:00:00Z' },
              { id: 1, jobId: 1, glueType: 'GLUE_SHELL', glueSource: 'echo old', glueRemark: 'old', updateTime: '2026-06-06T09:00:00Z' }
            ]
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const postSpy = vi.spyOn(api, 'post').mockResolvedValue({ data: { data: true } });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobsPage />
      </QueryClientProvider>
    );

    const glueRow = await screen.findByRole('row', { name: /script job.*demoHandler.*已停止/ });
    fireEvent.click(within(glueRow).getByRole('button', { name: /GLUE/ }));
    expect(await screen.findByDisplayValue('echo latest')).toBeInTheDocument();
    const backfillButtons = await screen.findAllByRole('button', { name: '回填' });
    fireEvent.click(backfillButtons[1]);
    expect(screen.getByDisplayValue('echo old')).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText('备注'), { target: { value: 'rollback save' } });
    fireEvent.click(screen.getByRole('button', { name: '保存版本' }));

    await waitFor(() => expect(postSpy).toHaveBeenCalledWith('/api/jobs/1/glue', {
      glueType: 'GLUE_SHELL',
      glueSource: 'echo old',
      glueRemark: 'rollback save'
    }));
    expect(getSpy).toHaveBeenCalledWith('/api/jobs/1/glue/history');
  }, 10000);

  it('shows success message after saving GLUE source', async () => {
    const getSpy = vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/jobs') {
        return {
          data: {
            data: [{
              id: 23,
              jobGroup: 1,
              jobDesc: 'glue success job',
              author: 'tester',
              scheduleType: 'CRON',
              scheduleConf: '0/5 * * * * ?',
              executorRouteStrategy: 'FIRST',
              executorHandler: 'glueSuccessHandler',
              glueType: 'GLUE_SHELL',
              triggerStatus: 0
            }]
          }
        };
      }
      if (url === '/api/jobs/23/glue') {
        const glueCallCount = getSpy.mock.calls.filter(([calledUrl]) => calledUrl === '/api/jobs/23/glue').length;
        return glueCallCount >= 2
          ? { data: { data: { id: 6, jobId: 23, glueType: 'GLUE_SHELL', glueSource: 'echo latest saved', glueRemark: 'success save' } } }
          : { data: { data: { id: 5, jobId: 23, glueType: 'GLUE_SHELL', glueSource: 'echo latest', glueRemark: 'latest' } } };
      }
      if (url === '/api/jobs/23/glue/history') {
        return { data: { data: [] } };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const postSpy = vi.spyOn(api, 'post').mockResolvedValue({ data: { data: true } });
    const messageSuccessSpy = vi.spyOn(message, 'success').mockImplementation(() => undefined as never);
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobsPage />
      </QueryClientProvider>
    );

    const row = await screen.findByRole('row', { name: /glue success job.*glueSuccessHandler.*已停止/ });
    fireEvent.click(within(row).getByRole('button', { name: /GLUE/ }));
    expect(await screen.findByDisplayValue('echo latest')).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText('备注'), { target: { value: 'success save' } });
    fireEvent.click(screen.getByRole('button', { name: '保存版本' }));

    await waitFor(() => expect(postSpy).toHaveBeenCalledWith('/api/jobs/23/glue', {
      glueType: 'GLUE_SHELL',
      glueSource: 'echo latest',
      glueRemark: 'success save'
    }));
    await waitFor(() => expect(messageSuccessSpy).toHaveBeenCalledWith('GLUE 源码已保存'));
    await waitFor(() => expect(getSpy.mock.calls.filter(([url]) => url === '/api/jobs/23/glue')).toHaveLength(2));
    await waitFor(() => expect(getSpy.mock.calls.filter(([url]) => url === '/api/jobs/23/glue/history')).toHaveLength(2));
    await waitFor(() => expect(screen.getByDisplayValue('echo latest saved')).toBeInTheDocument());
    expect(screen.getByLabelText('备注')).toHaveValue('success save');
  }, 10000);

  it('shows a pending submit state while saving GLUE source', async () => {
    let resolvePost: ((value: { data: { data: boolean } }) => void) | undefined;
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/jobs') {
        return {
          data: {
            data: [{
              id: 24,
              jobGroup: 1,
              jobDesc: 'glue pending job',
              author: 'tester',
              scheduleType: 'CRON',
              scheduleConf: '0/5 * * * * ?',
              executorRouteStrategy: 'FIRST',
              executorHandler: 'gluePendingHandler',
              glueType: 'GLUE_SHELL',
              triggerStatus: 0
            }]
          }
        };
      }
      if (url === '/api/jobs/24/glue') {
        return { data: { data: { id: 7, jobId: 24, glueType: 'GLUE_SHELL', glueSource: 'echo latest', glueRemark: 'latest' } } };
      }
      if (url === '/api/jobs/24/glue/history') {
        return { data: { data: [] } };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    vi.spyOn(api, 'post').mockImplementation(() => new Promise((resolve) => {
      resolvePost = resolve;
    }));
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobsPage />
      </QueryClientProvider>
    );

    const row = await screen.findByRole('row', { name: /glue pending job.*gluePendingHandler.*已停止/ });
    fireEvent.click(within(row).getByRole('button', { name: /GLUE/ }));
    expect(await screen.findByDisplayValue('echo latest')).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText('备注'), { target: { value: 'pending save' } });

    const confirmButton = () => document.body.querySelector('.ant-modal-footer .ant-btn-primary') as HTMLButtonElement | null;
    expect(confirmButton()).not.toBeNull();
    fireEvent.click(confirmButton()!);

    await waitFor(() => expect(confirmButton()).toHaveClass('ant-btn-loading'));

    resolvePost?.({ data: { data: true } });

    await waitFor(() => expect(confirmButton()).not.toHaveClass('ant-btn-loading'));
  }, 10000);

  it('shows backend validation message when saving GLUE fails', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/jobs') {
        return {
          data: {
            data: [{
              id: 21,
              jobGroup: 1,
              jobDesc: 'broken glue job',
              author: 'tester',
              scheduleType: 'CRON',
              scheduleConf: '0/5 * * * * ?',
              executorRouteStrategy: 'FIRST',
              executorHandler: 'glueHandler',
              glueType: 'GLUE_SHELL',
              triggerStatus: 0
            }]
          }
        };
      }
      if (url === '/api/jobs/21/glue') {
        return { data: { data: { id: 3, jobId: 21, glueType: 'GLUE_SHELL', glueSource: 'echo latest', glueRemark: 'latest' } } };
      }
      if (url === '/api/jobs/21/glue/history') {
        return { data: { data: [] } };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    vi.spyOn(api, 'post').mockRejectedValue({
      response: {
        data: {
          msg: 'GLUE 备注不能为空'
        }
      }
    });
    const messageErrorSpy = vi.spyOn(message, 'error').mockImplementation(() => undefined as never);
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobsPage />
      </QueryClientProvider>
    );

    const row = await screen.findByRole('row', { name: /broken glue job.*glueHandler.*已停止/ });
    fireEvent.click(within(row).getByRole('button', { name: /GLUE/ }));
    expect(await screen.findByDisplayValue('echo latest')).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText('备注'), { target: { value: 'new remark' } });
    fireEvent.click(screen.getByRole('button', { name: '保存版本' }));

    await waitFor(() => expect(messageErrorSpy).toHaveBeenCalledWith('GLUE 备注不能为空'));
  }, 10000);

  it('keeps edited GLUE source and remark after a failed save', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/jobs') {
        return {
          data: {
            data: [{
              id: 22,
              jobGroup: 1,
              jobDesc: 'glue retry job',
              author: 'tester',
              scheduleType: 'CRON',
              scheduleConf: '0/5 * * * * ?',
              executorRouteStrategy: 'FIRST',
              executorHandler: 'retryGlueHandler',
              glueType: 'GLUE_SHELL',
              triggerStatus: 0
            }]
          }
        };
      }
      if (url === '/api/jobs/22/glue') {
        return { data: { data: { id: 4, jobId: 22, glueType: 'GLUE_SHELL', glueSource: 'echo latest', glueRemark: 'latest' } } };
      }
      if (url === '/api/jobs/22/glue/history') {
        return { data: { data: [] } };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    vi.spyOn(api, 'post').mockRejectedValue({
      response: {
        data: {
          msg: 'GLUE 备注不能为空'
        }
      }
    });
    const messageErrorSpy = vi.spyOn(message, 'error').mockImplementation(() => undefined as never);
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobsPage />
      </QueryClientProvider>
    );

    const row = await screen.findByRole('row', { name: /glue retry job.*retryGlueHandler.*已停止/ });
    fireEvent.click(within(row).getByRole('button', { name: /GLUE/ }));
    expect(await screen.findByDisplayValue('echo latest')).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText('源码'), { target: { value: 'echo modified' } });
    fireEvent.change(screen.getByLabelText('备注'), { target: { value: 'retry remark' } });
    fireEvent.click(screen.getByRole('button', { name: '保存版本' }));

    await waitFor(() => expect(messageErrorSpy).toHaveBeenCalledWith('GLUE 备注不能为空'));
    expect(screen.getByDisplayValue('echo modified')).toBeInTheDocument();
    expect(screen.getByDisplayValue('retry remark')).toBeInTheDocument();
  }, 10000);

  it('opens GLUE editor from legacy content envelopes', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/jobs') {
        return {
          data: {
            data: [{
              id: 1,
              jobGroup: 1,
              jobDesc: 'legacy script job',
              author: 'tester',
              scheduleType: 'CRON',
              scheduleConf: '0/5 * * * * ?',
              executorRouteStrategy: 'FIRST',
              executorHandler: 'demoHandler',
              glueType: 'GLUE_SHELL',
              triggerStatus: 0
            }]
          }
        };
      }
      if (url === '/api/jobs/1/glue') {
        return { data: { content: { id: 2, jobId: 1, glueType: 'GLUE_SHELL', glueSource: 'echo legacy latest', glueRemark: 'legacy latest' } } };
      }
      if (url === '/api/jobs/1/glue/history') {
        return {
          data: {
            content: [
              { id: 2, jobId: 1, glueType: 'GLUE_SHELL', glueSource: 'echo legacy latest', glueRemark: 'legacy latest', updateTime: '2026-06-06T10:00:00Z' },
              { id: 1, jobId: 1, glueType: 'GLUE_SHELL', glueSource: 'echo legacy old', glueRemark: 'legacy old', updateTime: '2026-06-06T09:00:00Z' }
            ]
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobsPage />
      </QueryClientProvider>
    );

    const glueRow = await screen.findByRole('row', { name: /legacy script job.*demoHandler.*已停止/ });
    fireEvent.click(within(glueRow).getByRole('button', { name: /GLUE/ }));
    expect(await screen.findByDisplayValue('echo legacy latest')).toBeInTheDocument();
    expect(screen.getByText('legacy old')).toBeInTheDocument();
  }, 10000);
});

describe('admin api compatibility helpers', () => {
  it('reads current user from legacy content field', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        code: 200,
        content: { username: 'admin', role: 1, permission: '1,2', csrfToken: 'legacy-csrf' }
      }
    });

    await expect(currentUser()).resolves.toEqual({
      username: 'admin',
      role: 1,
      permission: '1,2',
      csrfToken: 'legacy-csrf'
    });
  });

  it('reads legacy DataTables group list envelope', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        recordsTotal: 1,
        recordsFiltered: 1,
        data: [{ id: 3, appName: 'demo-app', title: 'Demo Group', addressType: 0 }]
      }
    });

    await expect(listGroups({ appName: 'demo' })).resolves.toEqual([
      { id: 3, appName: 'demo-app', title: 'Demo Group', addressType: 0 }
    ]);
  });

  it('reads legacy DataTables job list envelope', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        recordsTotal: 1,
        recordsFiltered: 1,
        data: [{
          id: 9,
          jobGroup: 3,
          jobDesc: 'legacy job',
          author: 'tester',
          scheduleType: 'CRON',
          scheduleConf: '0/5 * * * * ?',
          executorRouteStrategy: 'FIRST',
          executorHandler: 'demoHandler'
        }]
      }
    });

    await expect(listJobs({ jobGroup: 3 })).resolves.toEqual([{
      id: 9,
      jobGroup: 3,
      jobDesc: 'legacy job',
      author: 'tester',
      scheduleType: 'CRON',
      scheduleConf: '0/5 * * * * ?',
      executorRouteStrategy: 'FIRST',
      executorHandler: 'demoHandler'
    }]);
  });

  it('reads legacy DataTables user list envelope', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        recordsTotal: 1,
        recordsFiltered: 1,
        data: [{ id: 5, username: 'auditor', role: 0, permission: '2,3' }]
      }
    });

    await expect(listUsers({ username: 'auditor' })).resolves.toEqual([
      { id: 5, username: 'auditor', role: 0, permission: '2,3' }
    ]);
  });

  it('reads legacy DataTables log list envelope', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        recordsTotal: 1,
        recordsFiltered: 1,
        data: [{
          id: 12,
          jobId: 7,
          jobGroup: 3,
          executorAddress: 'http://executor',
          executorHandler: 'legacyHandler',
          triggerCode: 200,
          triggerMsg: 'ok',
          handleCode: 200,
          handleMsg: 'done'
        }]
      }
    });

    await expect(listLogs({ jobGroup: 3 })).resolves.toEqual([{
      id: 12,
      jobId: 7,
      jobGroup: 3,
      executorAddress: 'http://executor',
      executorHandler: 'legacyHandler',
      triggerCode: 200,
      triggerMsg: 'ok',
      handleCode: 200,
      handleMsg: 'done'
    }]);
  });

  it('reads legacy report list envelope from content field', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        code: 200,
        content: [
          { id: 1, triggerDay: '2026-06-06', runningCount: 2, sucCount: 8, failCount: 1 }
        ]
      }
    });

    await expect(listReports()).resolves.toEqual([
      { id: 1, triggerDay: '2026-06-06', runningCount: 2, sucCount: 8, failCount: 1 }
    ]);
  });

  it('reads job glue from legacy content field', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        code: 200,
        content: { id: 3, jobId: 8, glueType: 'GLUE_SHELL', glueSource: 'echo latest', glueRemark: 'legacy save' }
      }
    });

    await expect(getJobGlue(8)).resolves.toEqual({
      id: 3,
      jobId: 8,
      glueType: 'GLUE_SHELL',
      glueSource: 'echo latest',
      glueRemark: 'legacy save'
    });
  });

  it('reads glue history from legacy content list', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        code: 200,
        content: [
          { id: 3, jobId: 8, glueType: 'GLUE_SHELL', glueSource: 'echo latest', glueRemark: 'latest' },
          { id: 2, jobId: 8, glueType: 'GLUE_SHELL', glueSource: 'echo old', glueRemark: 'old' }
        ]
      }
    });

    await expect(listJobGlueHistory(8)).resolves.toEqual([
      { id: 3, jobId: 8, glueType: 'GLUE_SHELL', glueSource: 'echo latest', glueRemark: 'latest' },
      { id: 2, jobId: 8, glueType: 'GLUE_SHELL', glueSource: 'echo old', glueRemark: 'old' }
    ]);
  });

  it('reads next trigger preview from legacy content field', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        code: 200,
        content: ['2026-06-06 10:00:00', '2026-06-06 10:05:00']
      }
    });

    await expect(previewNextTriggerTimes('CRON', '0/5 * * * * ?')).resolves.toEqual([
      '2026-06-06 10:00:00',
      '2026-06-06 10:05:00'
    ]);
  });

  it('reads rolling log from legacy root fields', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        code: 200,
        fromLineNum: 1,
        toLineNum: 2,
        content: 'legacy remote log',
        end: true
      }
    });

    await expect(getRollingLog(7, 1)).resolves.toEqual({
      fromLineNum: 1,
      toLineNum: 2,
      content: 'legacy remote log',
      end: true
    });
  });

  it('reads rolling log from legacy content envelope', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        code: 200,
        content: {
          fromLineNum: 3,
          toLineNum: 4,
          content: 'legacy content log',
          end: false
        }
      }
    });

    await expect(getRollingLog(8, 3)).resolves.toEqual({
      fromLineNum: 3,
      toLineNum: 4,
      content: 'legacy content log',
      end: false
    });
  });
});

describe('UsersPage', () => {
  it('normalizes executor permission selections for backend payloads', () => {
    expect(normalizePermission(['2', '1', '2', ''])).toBe('2,1');
    expect(normalizePermission([])).toBe('');
    expect(normalizePermission(undefined)).toBe('');
  });

  it('maps user form selections to backend payload fields', () => {
    expect(toUserPayload({
      id: 9,
      username: 'payload-user',
      password: 'new-pass-123',
      role: 0,
      permissionIds: ['2', '5', '2']
    })).toEqual({
      id: 9,
      username: 'payload-user',
      password: 'new-pass-123',
      role: 0,
      permission: '2,5'
    });
  });

  it('renders executor permission labels from legacy list envelopes', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/users') {
        return {
          data: {
            code: 200,
            recordsTotal: 1,
            recordsFiltered: 1,
            data: [
              {
                id: 1,
                username: 'legacy-user',
                role: 0,
                permission: '2'
              }
            ]
          }
        };
      }
      if (url === '/api/job-groups') {
        return {
          data: {
            code: 200,
            recordsTotal: 1,
            recordsFiltered: 1,
            data: [
              {
                id: 2,
                appName: 'demo-executor',
                title: 'Legacy Executor'
              }
            ]
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });

    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <UsersPage />
      </QueryClientProvider>
    );

    expect(await screen.findByText('legacy-user')).toBeInTheDocument();
    expect(await screen.findByText('Legacy Executor (#2)')).toBeInTheDocument();
    expect(screen.queryByText('执行器 #2')).not.toBeInTheDocument();
  });

  it('renders unrestricted and unknown executor permissions with explicit fallback labels', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/users') {
        return {
          data: {
            data: [
              { id: 1, username: 'all-groups-user', role: 0, permission: '' },
              { id: 2, username: 'legacy-missing-group', role: 0, permission: '9' }
            ]
          }
        };
      }
      if (url === '/api/job-groups') {
        return {
          data: {
            data: [
              { id: 2, appName: 'executor-a', title: '执行器 A' }
            ]
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });

    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <UsersPage />
      </QueryClientProvider>
    );

    expect(await screen.findByText('all-groups-user')).toBeInTheDocument();
    expect(screen.getByText('全部执行器')).toBeInTheDocument();
    expect(screen.getByText('legacy-missing-group')).toBeInTheDocument();
    expect(screen.getByText('执行器 #9')).toBeInTheDocument();
  });

  it('deletes a listed user after confirm', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/users') {
        return {
          data: {
            data: [
              { id: 11, username: 'target-user', role: 0, permission: '' }
            ]
          }
        };
      }
      if (url === '/api/job-groups') {
        return { data: { data: [] } };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const deleteSpy = vi.spyOn(api, 'delete').mockResolvedValue({ data: { data: true } });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <UsersPage />
      </QueryClientProvider>
    );

    const row = await screen.findByRole('row', { name: /target-user/ });
    fireEvent.click(within(row).getByRole('button', { name: '删除' }));
    const confirm = document.body.querySelector('.ant-popconfirm-buttons .ant-btn-primary');
    expect(confirm).not.toBeNull();
    fireEvent.click(confirm!);

    await waitFor(() => expect(deleteSpy).toHaveBeenCalledWith('/api/users/11'));
  });

  it('shows success message after deleting a listed user', async () => {
    const getSpy = vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/users') {
        return {
          data: {
            data: getSpy.mock.calls.filter(([calledUrl]) => calledUrl === '/api/users').length > 1
              ? []
              : [
                  { id: 12, username: 'delete-success-user', role: 0, permission: '' }
                ]
          }
        };
      }
      if (url === '/api/job-groups') {
        return { data: { data: [] } };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const deleteSpy = vi.spyOn(api, 'delete').mockResolvedValue({ data: { data: true } });
    const messageSuccessSpy = vi.spyOn(message, 'success').mockImplementation(() => undefined as never);
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <UsersPage />
      </QueryClientProvider>
    );

    const row = await screen.findByRole('row', { name: /delete-success-user/ });
    fireEvent.click(within(row).getByRole('button', { name: '删除' }));
    const confirm = document.body.querySelector('.ant-popconfirm-buttons .ant-btn-primary');
    expect(confirm).not.toBeNull();
    fireEvent.click(confirm!);

    await waitFor(() => expect(deleteSpy).toHaveBeenCalledWith('/api/users/12'));
    await waitFor(() => expect(messageSuccessSpy).toHaveBeenCalledWith('已删除'));
    await waitFor(() => expect(getSpy.mock.calls.filter(([url]) => url === '/api/users')).toHaveLength(2));
    await waitFor(() => expect(screen.queryByRole('row', { name: /delete-success-user/ })).not.toBeInTheDocument());
  });

  it('submits a new user with selected executor permissions', async () => {
    const getSpy = vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/users') {
        const userListCallCount = getSpy.mock.calls.filter(([calledUrl]) => calledUrl === '/api/users').length;
        return userListCallCount >= 2
          ? {
              data: {
                data: [
                  { id: 1, username: 'admin', role: 1, permission: '' },
                  { id: 11, username: 'new-user', role: 0, permission: '2,5' }
                ]
              }
            }
          : {
              data: {
                data: [{ id: 1, username: 'admin', role: 1, permission: '' }]
              }
            };
      }
      if (url === '/api/job-groups') {
        return {
          data: {
            data: [
              { id: 2, appName: 'executor-a', title: '执行器 A' },
              { id: 5, appName: 'executor-b', title: '执行器 B' }
            ]
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const postSpy = vi.spyOn(api, 'post').mockResolvedValue({ data: { data: true } });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <UsersPage />
      </QueryClientProvider>
    );

    await screen.findByText('admin');
    fireEvent.click(screen.getByRole('button', { name: /新增用户/ }));

    fireEvent.change(screen.getByTestId('user-editor-username'), { target: { value: 'new-user' } });
    fireEvent.change(screen.getByLabelText('初始密码'), { target: { value: 'new-pass-123' } });

    const permissionCombobox = screen.getByRole('combobox', { name: '执行器权限' });
    fireEvent.mouseDown(permissionCombobox);
    fireEvent.click(await screen.findByText('执行器 A (#2)'));
    fireEvent.mouseDown(screen.getByRole('combobox', { name: '执行器权限' }));
    fireEvent.click(await screen.findByText('执行器 B (#5)'));

    fireEvent.click(screen.getByTestId('user-editor-submit'));

    await waitFor(() => expect(postSpy).toHaveBeenCalled());
    expect(postSpy).toHaveBeenLastCalledWith('/api/users', {
      id: undefined,
      username: 'new-user',
      password: 'new-pass-123',
      role: 0,
      permission: '2,5'
    });
    await waitFor(() => expect(getSpy.mock.calls.filter(([url]) => url === '/api/users')).toHaveLength(2));
    await waitFor(() => expect(screen.queryByRole('dialog', { name: '新增用户' })).not.toBeInTheDocument());
    const newRow = await screen.findByRole('row', { name: /new-user/ });
    expect(within(newRow).getByText('普通用户')).toBeInTheDocument();
    expect(within(newRow).getByText('执行器 A (#2)')).toBeInTheDocument();
    expect(within(newRow).getByText('执行器 B (#5)')).toBeInTheDocument();
  });

  it('shows a pending submit state while saving a new user', async () => {
    let resolvePost: ((value: { data: { data: boolean } }) => void) | undefined;
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/users') {
        return { data: { data: [] } };
      }
      if (url === '/api/job-groups') {
        return { data: { data: [] } };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    vi.spyOn(api, 'post').mockImplementation(() => new Promise((resolve) => {
      resolvePost = resolve;
    }));
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <UsersPage />
      </QueryClientProvider>
    );

    fireEvent.click(screen.getByRole('button', { name: /新增用户/ }));
    fireEvent.change(screen.getByTestId('user-editor-username'), { target: { value: 'pending-user' } });
    fireEvent.change(screen.getByLabelText('初始密码'), { target: { value: 'pending-pass-123' } });
    await screen.findByRole('dialog', { name: '新增用户' });

    const confirmButton = () => document.body.querySelector('.ant-modal-footer .ant-btn-primary') as HTMLButtonElement | null;
    expect(confirmButton()).not.toBeNull();
    fireEvent.click(confirmButton()!);

    await waitFor(() => expect(confirmButton()).toHaveClass('ant-btn-loading'));

    resolvePost?.({ data: { data: true } });

    await waitFor(() => expect(screen.queryByRole('dialog', { name: '新增用户' })).not.toBeInTheDocument());
  });

  it('shows backend validation message when saving a user fails', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/users') {
        return { data: { data: [] } };
      }
      if (url === '/api/job-groups') {
        return { data: { data: [] } };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    vi.spyOn(api, 'post').mockRejectedValue({
      response: {
        data: {
          msg: '用户名已存在'
        }
      }
    });
    const messageErrorSpy = vi.spyOn(message, 'error').mockImplementation(() => undefined as never);
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <UsersPage />
      </QueryClientProvider>
    );

    fireEvent.click(screen.getByRole('button', { name: /新增用户/ }));
    fireEvent.change(screen.getByTestId('user-editor-username'), { target: { value: 'duplicated-user' } });
    fireEvent.change(screen.getByLabelText('初始密码'), { target: { value: 'new-pass-123' } });
    fireEvent.click(screen.getByTestId('user-editor-submit'));

    await waitFor(() => expect(messageErrorSpy).toHaveBeenCalledWith('用户名已存在'));
  });

  it('resets stale user editor fields after canceling edit mode and reopening a new dialog', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/users') {
        return {
          data: {
            data: [
              { id: 7, username: 'legacy-user', role: 1, permission: '2' }
            ]
          }
        };
      }
      if (url === '/api/job-groups') {
        return {
          data: {
            data: [
              { id: 2, appName: 'executor-a', title: '执行器 A' },
              { id: 5, appName: 'executor-b', title: '执行器 B' }
            ]
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });

    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <UsersPage />
      </QueryClientProvider>
    );

    const row = await screen.findByRole('row', { name: /legacy-user/ });
    fireEvent.click(within(row).getByRole('button', { name: '编辑' }));

    const editDialog = await screen.findByRole('dialog', { name: '编辑用户' });
    expect(within(editDialog).getByDisplayValue('legacy-user')).toBeInTheDocument();
    expect(within(editDialog).getByText('管理员')).toBeInTheDocument();
    expect(within(editDialog).getByText('执行器 A (#2)')).toBeInTheDocument();

    fireEvent.click(within(editDialog).getByRole('button', { name: 'Cancel' }));
    await waitFor(() => expect(screen.queryByDisplayValue('legacy-user')).not.toBeInTheDocument());

    fireEvent.click(screen.getByRole('button', { name: /新增用户/ }));

    const createDialog = await screen.findByRole('dialog', { name: '新增用户' });
    const usernameInput = screen.getByTestId('user-editor-username');
    expect(usernameInput).toHaveValue('');
    expect(usernameInput).not.toBeDisabled();
    expect(screen.getByLabelText('初始密码')).toHaveValue('');
    expect(within(createDialog).getByText('普通用户')).toBeInTheDocument();
    expect(within(createDialog).queryByText('执行器 A (#2)')).not.toBeInTheDocument();
  });

  it('backfills role and executor permission selections when editing an existing user', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/users') {
        return {
          data: {
            data: [
              { id: 8, username: 'ops-admin', role: 1, permission: '2,5' }
            ]
          }
        };
      }
      if (url === '/api/job-groups') {
        return {
          data: {
            data: [
              { id: 2, appName: 'executor-a', title: '执行器 A' },
              { id: 5, appName: 'executor-b', title: '执行器 B' }
            ]
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });

    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <UsersPage />
      </QueryClientProvider>
    );

    const row = await screen.findByRole('row', { name: /ops-admin/ });
    fireEvent.click(within(row).getByRole('button', { name: '编辑' }));

    const dialog = await screen.findByRole('dialog', { name: '编辑用户' });
    expect(within(dialog).getByDisplayValue('ops-admin')).toBeDisabled();
    expect(within(dialog).getByText('管理员')).toBeInTheDocument();
    expect(within(dialog).getByText('执行器 A (#2)')).toBeInTheDocument();
    expect(within(dialog).getByText('执行器 B (#5)')).toBeInTheDocument();
    expect(within(dialog).getByLabelText('重置密码')).toHaveValue('');
  });

  it('submits password reset for an existing user while preserving role and executor permissions', async () => {
    const getSpy = vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/users') {
        const userListCallCount = getSpy.mock.calls.filter(([calledUrl]) => calledUrl === '/api/users').length;
        return userListCallCount >= 2
          ? {
              data: {
                data: [
                  { id: 10, username: 'ops-admin', role: 1, permission: '2,5' }
                ]
              }
            }
          : {
              data: {
                data: [
                  { id: 10, username: 'ops-admin', role: 1, permission: '2,5' }
                ]
              }
            };
      }
      if (url === '/api/job-groups') {
        return {
          data: {
            data: [
              { id: 2, appName: 'executor-a', title: '执行器 A' },
              { id: 5, appName: 'executor-b', title: '执行器 B' }
            ]
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const postSpy = vi.spyOn(api, 'post').mockResolvedValue({ data: { data: true } });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <UsersPage />
      </QueryClientProvider>
    );

    const row = await screen.findByRole('row', { name: /ops-admin/ });
    fireEvent.click(within(row).getByRole('button', { name: '编辑' }));

    const dialog = await screen.findByRole('dialog', { name: '编辑用户' });
    fireEvent.change(within(dialog).getByLabelText('重置密码'), { target: { value: 'reset-pass-123' } });
    fireEvent.click(within(dialog).getByTestId('user-editor-submit'));

    await waitFor(() => expect(postSpy).toHaveBeenCalledWith('/api/users', {
      id: 10,
      username: 'ops-admin',
      password: 'reset-pass-123',
      role: 1,
      permission: '2,5'
    }));
    await waitFor(() => expect(getSpy.mock.calls.filter(([url]) => url === '/api/users')).toHaveLength(2));
    await waitFor(() => expect(screen.queryByRole('dialog', { name: '编辑用户' })).not.toBeInTheDocument());
    const refreshedRow = await screen.findByRole('row', { name: /ops-admin/ });
    expect(within(refreshedRow).getByText('管理员')).toBeInTheDocument();
    expect(within(refreshedRow).getByText('执行器 A (#2)')).toBeInTheDocument();
    expect(within(refreshedRow).getByText('执行器 B (#5)')).toBeInTheDocument();
  });

  it('submits trimmed username and role filters from the user list toolbar', async () => {
    const getSpy = vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        data: []
      }
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <UsersPage />
      </QueryClientProvider>
    );

    await waitFor(() => expect(getSpy).toHaveBeenCalledWith('/api/users', { params: {} }));
    fireEvent.change(screen.getByLabelText('搜索用户'), { target: { value: '  filter-user  ' } });
    fireEvent.mouseDown(screen.getByRole('combobox', { name: '筛选用户角色' }));
    fireEvent.click(await screen.findByText('管理员'));
    fireEvent.click(screen.getByRole('button', { name: /搜索/ }));

    await waitFor(() => expect(getSpy).toHaveBeenLastCalledWith('/api/users', {
      params: {
        username: 'filter-user',
        role: 1
      }
    }));
  });

  it('clears user list filters back to an empty request after reset', async () => {
    const getSpy = vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/users') {
        return {
          data: {
            data: []
          }
        };
      }
      if (url === '/api/job-groups') {
        return {
          data: {
            data: []
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <UsersPage />
      </QueryClientProvider>
    );

    await waitFor(() => expect(getSpy).toHaveBeenCalledWith('/api/users', { params: {} }));
    fireEvent.change(screen.getByLabelText('搜索用户'), { target: { value: '  filter-user  ' } });
    fireEvent.mouseDown(screen.getByRole('combobox', { name: '筛选用户角色' }));
    fireEvent.click(await screen.findByText('管理员'));
    fireEvent.click(screen.getByRole('button', { name: /搜索/ }));

    await waitFor(() => expect(getSpy).toHaveBeenLastCalledWith('/api/users', {
      params: {
        username: 'filter-user',
        role: 1
      }
    }));

    fireEvent.click(screen.getByRole('button', { name: /重\s*置/ }));

    await waitFor(() => expect(getSpy).toHaveBeenLastCalledWith('/api/users', { params: {} }));
  });
});

describe('JobGroupsPage', () => {
  it('renders legacy executor rows with address type and registry details', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/job-groups') {
        return {
          data: {
            code: 200,
            recordsTotal: 2,
            recordsFiltered: 2,
            data: [
              {
                id: 1,
                appName: 'legacy-auto',
                title: 'Legacy Auto',
                addressType: 0,
                registryList: 'http://127.0.0.1:9999,http://127.0.0.1:9998',
                addressList: ''
              },
              {
                id: 2,
                appName: 'legacy-manual',
                title: 'Legacy Manual',
                addressType: 1,
                registryList: '',
                addressList: 'http://10.0.0.1:9999'
              }
            ]
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });

    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobGroupsPage />
      </QueryClientProvider>
    );

    expect(await screen.findByText('Legacy Auto')).toBeInTheDocument();
    expect(screen.getByText('自动注册')).toBeInTheDocument();
    expect(screen.getByText('2 节点在线')).toBeInTheDocument();
    expect(screen.getByText('http://127.0.0.1:9999')).toBeInTheDocument();
    expect(screen.getByText('http://127.0.0.1:9998')).toBeInTheDocument();
    expect(screen.getByText('Legacy Manual')).toBeInTheDocument();
    expect(screen.getByText('手动录入')).toBeInTheDocument();
    expect(screen.getAllByText('http://10.0.0.1:9999').length).toBeGreaterThan(0);
    expect(screen.getByText('1 节点在线')).toBeInTheDocument();
  });

  it('shows manual addresses in the online node summary when no registry nodes are present', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        data: [
          {
            id: 9,
            appName: 'manual-online',
            title: 'Manual Online',
            addressType: 1,
            registryList: '',
            addressList: 'http://10.0.0.1:9999,http://10.0.0.2:9999'
          }
        ]
      }
    });

    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobGroupsPage />
      </QueryClientProvider>
    );

    expect(await screen.findByText('Manual Online')).toBeInTheDocument();
    expect(screen.getByText('2 节点在线')).toBeInTheDocument();
    expect(screen.getByText('http://10.0.0.1:9999')).toBeInTheDocument();
    expect(screen.getByText('http://10.0.0.2:9999')).toBeInTheDocument();
    expect(screen.queryByText('离线')).not.toBeInTheDocument();
  });

  it('maps executor editor fields to backend payload fields', () => {
    expect(toJobGroupPayload({
      id: 3,
      appName: 'demo-executor',
      title: 'Demo Executor',
      addressType: 1,
      addressList: 'http://10.0.0.1:9999',
      registryList: 'http://127.0.0.1:9999'
    })).toEqual({
      id: 3,
      appName: 'demo-executor',
      title: 'Demo Executor',
      addressType: 1,
      addressList: 'http://10.0.0.1:9999'
    });
  });

  it('deletes a listed executor after confirm', async () => {
    const getSpy = vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/job-groups') {
        return {
          data: {
            data: getSpy.mock.calls.filter(([calledUrl]) => calledUrl === '/api/job-groups').length > 1
              ? []
              : [
                  { id: 21, appName: 'demo-executor', title: 'Demo Executor', addressType: 0, registryList: '', addressList: '' }
                ]
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const deleteSpy = vi.spyOn(api, 'delete').mockResolvedValue({ data: { data: true } });
    const messageSuccessSpy = vi.spyOn(message, 'success').mockImplementation(() => undefined as never);
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobGroupsPage />
      </QueryClientProvider>
    );

    const row = await screen.findByRole('row', { name: /demo-executor Demo Executor/ });
    fireEvent.click(within(row).getByRole('button', { name: '删除' }));
    const confirm = document.body.querySelector('.ant-popconfirm-buttons .ant-btn-primary');
    expect(confirm).not.toBeNull();
    fireEvent.click(confirm!);

    await waitFor(() => expect(deleteSpy).toHaveBeenCalledWith('/api/job-groups/21'));
    await waitFor(() => expect(messageSuccessSpy).toHaveBeenCalledWith('已删除'));
    await waitFor(() => expect(getSpy.mock.calls.filter(([url]) => url === '/api/job-groups')).toHaveLength(2));
    await waitFor(() => expect(screen.queryByRole('row', { name: /demo-executor Demo Executor/ })).not.toBeInTheDocument());
  });

  it('submits a new manual executor with manual address type', async () => {
    const getSpy = vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url !== '/api/job-groups') {
        throw new Error(`unexpected GET ${url}`);
      }
      const groupListCallCount = getSpy.mock.calls.filter(([calledUrl]) => calledUrl === '/api/job-groups').length;
      return groupListCallCount >= 2
        ? {
            data: {
              data: [
                {
                  id: 21,
                  appName: 'demo-executor',
                  title: 'Demo Executor',
                  addressType: 1,
                  addressList: 'http://10.0.0.1:9999'
                }
              ]
            }
          }
        : {
            data: {
              data: []
            }
          };
    });
    const postSpy = vi.spyOn(api, 'post').mockResolvedValue({ data: { data: true } });
    const messageSuccessSpy = vi.spyOn(message, 'success').mockImplementation(() => undefined as never);
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobGroupsPage />
      </QueryClientProvider>
    );

    fireEvent.click(screen.getByRole('button', { name: /新增执行器/ }));

    fireEvent.change(screen.getByTestId('group-editor-appname'), { target: { value: 'demo-executor' } });
    fireEvent.change(screen.getByTestId('group-editor-title'), { target: { value: 'Demo Executor' } });
    fireEvent.mouseDown(screen.getByRole('combobox', { name: '地址类型' }));
    fireEvent.click(await screen.findByText('手动录入'));
    fireEvent.change(screen.getByTestId('group-editor-address-list'), { target: { value: 'http://10.0.0.1:9999' } });

    fireEvent.click(screen.getByTestId('group-editor-submit'));

    await waitFor(() => expect(postSpy).toHaveBeenCalled());
    expect(postSpy).toHaveBeenLastCalledWith('/api/job-groups', {
      id: undefined,
      appName: 'demo-executor',
      title: 'Demo Executor',
      addressType: 1,
      addressList: 'http://10.0.0.1:9999'
    });
    await waitFor(() => expect(messageSuccessSpy).toHaveBeenCalledWith('已保存'));
    await waitFor(() => expect(getSpy.mock.calls.filter(([url]) => url === '/api/job-groups')).toHaveLength(2));
    await waitFor(() => expect(screen.queryByRole('dialog', { name: '新增 / 编辑执行器' })).not.toBeInTheDocument());
    const newRow = await screen.findByRole('row', { name: /demo-executor Demo Executor/ });
    expect(within(newRow).getByText('手动录入')).toBeInTheDocument();
    expect(within(newRow).getAllByText('http://10.0.0.1:9999')).toHaveLength(2);
  });

  it('shows a pending submit state while saving a new executor', async () => {
    let resolvePost: ((value: { data: { data: boolean } }) => void) | undefined;
    vi.spyOn(api, 'get').mockResolvedValue({ data: { data: [] } });
    vi.spyOn(api, 'post').mockImplementation(() => new Promise((resolve) => {
      resolvePost = resolve;
    }));
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobGroupsPage />
      </QueryClientProvider>
    );

    fireEvent.click(screen.getByRole('button', { name: /新增执行器/ }));
    fireEvent.change(screen.getByTestId('group-editor-appname'), { target: { value: 'pending-executor' } });
    fireEvent.change(screen.getByTestId('group-editor-title'), { target: { value: 'Pending Executor' } });
    await screen.findByRole('dialog', { name: '新增 / 编辑执行器' });

    const confirmButton = () => document.body.querySelector('.ant-modal-footer .ant-btn-primary') as HTMLButtonElement | null;
    expect(confirmButton()).not.toBeNull();
    fireEvent.click(confirmButton()!);

    await waitFor(() => expect(confirmButton()).toHaveClass('ant-btn-loading'));

    resolvePost?.({ data: { data: true } });

    await waitFor(() => expect(screen.queryByRole('dialog', { name: '新增 / 编辑执行器' })).not.toBeInTheDocument());
  });

  it('shows backend validation message when saving an executor fails', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        data: []
      }
    });
    vi.spyOn(api, 'post').mockRejectedValue({
      response: {
        data: {
          msg: 'AppName 已存在'
        }
      }
    });
    const messageErrorSpy = vi.spyOn(message, 'error').mockImplementation(() => undefined as never);
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobGroupsPage />
      </QueryClientProvider>
    );

    fireEvent.click(screen.getByRole('button', { name: /新增执行器/ }));
    fireEvent.change(screen.getByTestId('group-editor-appname'), { target: { value: 'duplicated-app' } });
    fireEvent.change(screen.getByTestId('group-editor-title'), { target: { value: 'Duplicated App' } });
    fireEvent.click(screen.getByTestId('group-editor-submit'));

    await waitFor(() => expect(messageErrorSpy).toHaveBeenCalledWith('AppName 已存在'));
  });

  it('resets stale executor editor fields after canceling and reopening a new dialog', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        data: []
      }
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobGroupsPage />
      </QueryClientProvider>
    );

    fireEvent.click(screen.getByRole('button', { name: /新增执行器/ }));
    fireEvent.change(screen.getByTestId('group-editor-appname'), { target: { value: 'stale-app' } });
    fireEvent.change(screen.getByTestId('group-editor-title'), { target: { value: 'Stale Title' } });
    fireEvent.change(screen.getByTestId('group-editor-address-list'), { target: { value: 'http://10.0.0.1:9999' } });
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));

    fireEvent.click(screen.getByRole('button', { name: /新增执行器/ }));

    await waitFor(() => {
      expect(screen.getByTestId('group-editor-appname')).toHaveValue('');
      expect(screen.getByTestId('group-editor-title')).toHaveValue('');
      expect(screen.getByTestId('group-editor-address-list')).toHaveValue('');
    });
  });

  it('backfills address type and manual address fields when editing an existing executor', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        data: [
          {
            id: 22,
            appName: 'manual-app',
            title: 'Manual Executor',
            addressType: 1,
            registryList: '',
            addressList: 'http://10.0.0.1:9999,http://10.0.0.2:9999'
          }
        ]
      }
    });

    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobGroupsPage />
      </QueryClientProvider>
    );

    const row = await screen.findByRole('row', { name: /manual-app Manual Executor/ });
    fireEvent.click(within(row).getByRole('button', { name: '编辑' }));

    const dialog = await screen.findByRole('dialog', { name: '新增 / 编辑执行器' });
    expect(within(dialog).getByTestId('group-editor-appname')).toHaveValue('manual-app');
    expect(within(dialog).getByTestId('group-editor-title')).toHaveValue('Manual Executor');
    expect(within(dialog).getByText('手动录入')).toBeInTheDocument();
    expect(within(dialog).getByTestId('group-editor-address-list')).toHaveValue('http://10.0.0.1:9999,http://10.0.0.2:9999');
  });

  it('submits an edited executor and shows a success message', async () => {
    const getSpy = vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/job-groups') {
        return {
          data: {
            data: getSpy.mock.calls.filter(([calledUrl]) => calledUrl === '/api/job-groups').length > 1
              ? [
                  {
                    id: 24,
                    appName: 'edited-app',
                    title: 'Edited Executor v2',
                    addressType: 1,
                    registryList: '',
                    addressList: 'http://10.0.0.2:9999'
                  }
                ]
              : [
                  {
                    id: 24,
                    appName: 'edited-app',
                    title: 'Edited Executor',
                    addressType: 1,
                    registryList: '',
                    addressList: 'http://10.0.0.1:9999'
                  }
                ]
          }
        };
      }
      throw new Error(`unexpected GET ${url}`);
    });
    const postSpy = vi.spyOn(api, 'post').mockResolvedValue({ data: { data: true } });
    const messageSuccessSpy = vi.spyOn(message, 'success').mockImplementation(() => undefined as never);
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobGroupsPage />
      </QueryClientProvider>
    );

    const row = await screen.findByRole('row', { name: /edited-app Edited Executor/ });
    fireEvent.click(within(row).getByRole('button', { name: '编辑' }));

    const dialog = await screen.findByRole('dialog', { name: '新增 / 编辑执行器' });
    fireEvent.change(within(dialog).getByTestId('group-editor-title'), { target: { value: 'Edited Executor v2' } });
    fireEvent.change(within(dialog).getByTestId('group-editor-address-list'), { target: { value: 'http://10.0.0.2:9999' } });
    fireEvent.click(screen.getByTestId('group-editor-submit'));

    await waitFor(() => expect(postSpy).toHaveBeenCalledWith('/api/job-groups', {
      id: 24,
      appName: 'edited-app',
      title: 'Edited Executor v2',
      addressType: 1,
      addressList: 'http://10.0.0.2:9999'
    }));
    await waitFor(() => expect(messageSuccessSpy).toHaveBeenCalledWith('已保存'));
    await waitFor(() => expect(getSpy.mock.calls.filter(([url]) => url === '/api/job-groups')).toHaveLength(2));
    await waitFor(() => expect(screen.queryByRole('dialog', { name: '新增 / 编辑执行器' })).not.toBeInTheDocument());
    const refreshedRow = await screen.findByRole('row', { name: /edited-app Edited Executor v2/ });
    expect(within(refreshedRow).getByText('Edited Executor v2')).toBeInTheDocument();
    expect(within(refreshedRow).getAllByText('http://10.0.0.2:9999')).toHaveLength(2);
    expect(screen.queryByRole('row', { name: /edited-app Edited Executor 手动录入/ })).not.toBeInTheDocument();
  });

  it('backfills auto registration mode without stale manual addresses when editing an automatic executor', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        data: [
          {
            id: 23,
            appName: 'auto-app',
            title: 'Auto Executor',
            addressType: 0,
            registryList: 'http://127.0.0.1:9999',
            addressList: ''
          }
        ]
      }
    });

    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobGroupsPage />
      </QueryClientProvider>
    );

    const row = await screen.findByRole('row', { name: /auto-app Auto Executor/ });
    fireEvent.click(within(row).getByRole('button', { name: '编辑' }));

    const dialog = await screen.findByRole('dialog', { name: '新增 / 编辑执行器' });
    expect(within(dialog).getByTestId('group-editor-appname')).toHaveValue('auto-app');
    expect(within(dialog).getByTestId('group-editor-title')).toHaveValue('Auto Executor');
    expect(within(dialog).getByText('自动注册')).toBeInTheDocument();
    expect(within(dialog).getByTestId('group-editor-address-list')).toHaveValue('');
  });

  it('submits trimmed appName and title filters from the executor list toolbar', async () => {
    const getSpy = vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        data: []
      }
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobGroupsPage />
      </QueryClientProvider>
    );

    await waitFor(() => expect(getSpy).toHaveBeenCalledWith('/api/job-groups', { params: {} }));
    fireEvent.change(screen.getByLabelText('搜索 AppName'), { target: { value: '  demo-executor  ' } });
    fireEvent.change(screen.getByLabelText('搜索执行器名称'), { target: { value: '  Demo Title  ' } });
    fireEvent.click(screen.getByRole('button', { name: /搜索/ }));

    await waitFor(() => expect(getSpy).toHaveBeenLastCalledWith('/api/job-groups', {
      params: {
        appName: 'demo-executor',
        title: 'Demo Title'
      }
    }));
  });

  it('clears executor list filters back to an empty request after reset', async () => {
    const getSpy = vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        data: []
      }
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <JobGroupsPage />
      </QueryClientProvider>
    );

    await waitFor(() => expect(getSpy).toHaveBeenCalledWith('/api/job-groups', { params: {} }));
    fireEvent.change(screen.getByLabelText('搜索 AppName'), { target: { value: '  demo-executor  ' } });
    fireEvent.change(screen.getByLabelText('搜索执行器名称'), { target: { value: '  Demo Title  ' } });
    fireEvent.click(screen.getByRole('button', { name: /搜索/ }));

    await waitFor(() => expect(getSpy).toHaveBeenLastCalledWith('/api/job-groups', {
      params: {
        appName: 'demo-executor',
        title: 'Demo Title'
      }
    }));

    fireEvent.click(screen.getByRole('button', { name: /重\s*置/ }));

    await waitFor(() => expect(getSpy).toHaveBeenLastCalledWith('/api/job-groups', { params: {} }));
  });
});

describe('ProfilePage', () => {
  it('submits password change and resets the form on success', async () => {
    const postSpy = vi.spyOn(api, 'post').mockResolvedValue({ data: { data: true } });
    const messageSuccessSpy = vi.spyOn(message, 'success').mockImplementation(() => undefined as never);
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <ProfilePage />
      </QueryClientProvider>
    );

    const passwordInput = screen.getByLabelText('新密码');
    fireEvent.change(passwordInput, { target: { value: 'new-pass-123' } });
    fireEvent.click(screen.getByRole('button', { name: /保\s*存/ }));

    await waitFor(() => expect(postSpy).toHaveBeenCalledWith('/api/profile/password', { password: 'new-pass-123' }));
    await waitFor(() => expect(messageSuccessSpy).toHaveBeenCalledWith('密码已更新'));
    await waitFor(() => expect(screen.getByLabelText('新密码')).toHaveValue(''));
  });

  it('shows backend validation message when password change fails', async () => {
    vi.spyOn(api, 'post').mockRejectedValue({
      response: {
        data: {
          msg: '新密码不能与旧密码相同'
        }
      }
    });
    const messageErrorSpy = vi.spyOn(message, 'error').mockImplementation(() => undefined as never);
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <ProfilePage />
      </QueryClientProvider>
    );

    fireEvent.change(screen.getByLabelText('新密码'), { target: { value: 'same-pass-123' } });
    fireEvent.click(screen.getByRole('button', { name: /保\s*存/ }));

    await waitFor(() => expect(messageErrorSpy).toHaveBeenCalledWith('新密码不能与旧密码相同'));
  });

  it('keeps the typed password after a failed password change', async () => {
    vi.spyOn(api, 'post').mockRejectedValue({
      response: {
        data: {
          msg: '后端校验失败'
        }
      }
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <ProfilePage />
      </QueryClientProvider>
    );

    fireEvent.change(screen.getByLabelText('新密码'), { target: { value: 'keep-me-123' } });
    fireEvent.click(screen.getByRole('button', { name: /保\s*存/ }));

    await waitFor(() => expect(screen.getByLabelText('新密码')).toHaveValue('keep-me-123'));
  });

  it('clears the retained password after a later successful password change', async () => {
    const postSpy = vi.spyOn(api, 'post')
      .mockRejectedValueOnce({
        response: {
          data: {
            msg: '后端校验失败'
          }
        }
      })
      .mockResolvedValueOnce({ data: { data: true } });
    const messageSuccessSpy = vi.spyOn(message, 'success').mockImplementation(() => undefined as never);
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <ProfilePage />
      </QueryClientProvider>
    );

    const passwordInput = screen.getByLabelText('新密码');
    fireEvent.change(passwordInput, { target: { value: 'keep-me-123' } });
    fireEvent.click(screen.getByRole('button', { name: /保\s*存/ }));

    await waitFor(() => expect(screen.getByLabelText('新密码')).toHaveValue('keep-me-123'));

    fireEvent.change(passwordInput, { target: { value: 'fixed-pass-123' } });
    fireEvent.click(screen.getByRole('button', { name: /保\s*存/ }));

    await waitFor(() => expect(postSpy).toHaveBeenLastCalledWith('/api/profile/password', { password: 'fixed-pass-123' }));
    await waitFor(() => expect(messageSuccessSpy).toHaveBeenCalledWith('密码已更新'));
    await waitFor(() => expect(screen.getByLabelText('新密码')).toHaveValue(''));
  });

  it('shows a pending submit state while saving a password change', async () => {
    let resolvePost: ((value: { data: { data: boolean } }) => void) | undefined;
    vi.spyOn(api, 'post').mockImplementation(() => new Promise((resolve) => {
      resolvePost = resolve;
    }));
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <ProfilePage />
      </QueryClientProvider>
    );

    fireEvent.change(screen.getByLabelText('新密码'), { target: { value: 'pending-pass-123' } });
    fireEvent.click(screen.getByRole('button', { name: /保\s*存/ }));

    await waitFor(() => expect(screen.getByRole('button', { name: /保\s*存/ })).toHaveClass('ant-btn-loading'));

    resolvePost?.({ data: { data: true } });

    await waitFor(() => expect(screen.getByRole('button', { name: /保\s*存/ })).not.toHaveClass('ant-btn-loading'));
  });
});

describe('AppLayout permissions', () => {
  it('hides user management for normal users', () => {
    useAuthStore.setState({ token: 'token', user: { username: 'demo', role: 0 } });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <MemoryRouter><AppLayout /></MemoryRouter>
      </QueryClientProvider>
    );
    expect(screen.queryByText('用户权限')).not.toBeInTheDocument();
    expect(screen.getByText('个人信息')).toBeInTheDocument();
  });

  it('logs out from the shell header and clears the local session', async () => {
    useAuthStore.setState({ token: 'token', csrfToken: 'csrf', user: { username: 'admin', role: 1 } });
    const postSpy = vi.spyOn(api, 'post').mockResolvedValue({ data: { data: true } });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <MemoryRouter><AppLayout /></MemoryRouter>
      </QueryClientProvider>
    );

    fireEvent.click(screen.getByRole('button', { name: /退出/ }));

    await waitFor(() => expect(postSpy).toHaveBeenCalledWith('/api/auth/logout'));
    expect(useAuthStore.getState().token).toBe('');
    expect(useAuthStore.getState().csrfToken).toBe('');
    expect(useAuthStore.getState().user).toBeUndefined();
  });
});

describe('RequireAuth', () => {
  it('hydrates user session from legacy me content envelope', async () => {
    useAuthStore.setState({ token: 'token', csrfToken: 'stale', user: undefined });
    vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        code: 200,
        content: { username: 'operator', role: 0, permission: '1', csrfToken: 'fresh-csrf' }
      }
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <MemoryRouter>
          <RequireAuth />
        </MemoryRouter>
      </QueryClientProvider>
    );

    await waitFor(() => expect(useAuthStore.getState().user).toEqual({ username: 'operator', role: 0, permission: '1', csrfToken: 'fresh-csrf' }));
    expect(useAuthStore.getState().csrfToken).toBe('fresh-csrf');
  });

  it('renders protected route after hydrating session from legacy me content envelope', async () => {
    useAuthStore.setState({ token: 'token', csrfToken: 'stale', user: undefined });
    vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        code: 200,
        content: { username: 'operator', role: 0, permission: '1', csrfToken: 'fresh-csrf' }
      }
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <MemoryRouter initialEntries={['/']}>
          <Routes>
            <Route element={<RequireAuth />}>
              <Route path="/" element={<div>protected dashboard</div>} />
            </Route>
            <Route path="/login" element={<div>login page</div>} />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>
    );

    expect(await screen.findByText('protected dashboard')).toBeInTheDocument();
    expect(screen.queryByText('login page')).not.toBeInTheDocument();
    expect(useAuthStore.getState().csrfToken).toBe('fresh-csrf');
  });
});

describe('RequireAdmin', () => {
  it('redirects restored normal user away from admin route', async () => {
    useAuthStore.setState({
      token: 'token',
      csrfToken: 'stale',
      user: { username: 'operator', role: 0 }
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <MemoryRouter initialEntries={['/users']}>
          <Routes>
            <Route path="/" element={<div>dashboard page</div>} />
            <Route element={<RequireAdmin />}>
              <Route path="/users" element={<div>users page</div>} />
            </Route>
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>
    );

    expect(await screen.findByText('dashboard page')).toBeInTheDocument();
    expect(screen.queryByText('users page')).not.toBeInTheDocument();
  });
});
