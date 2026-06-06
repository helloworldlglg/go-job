import { test, expect, type Page } from '@playwright/test';

async function loginAsAdmin(page: Page) {
  await page.goto('/login');
  await expect(page.getByRole('button', { name: /登\s*录/ })).toBeVisible();

  await page.getByLabel('用户名').fill('admin');
  await page.getByLabel('密码').fill('admin123');
  await page.getByRole('button', { name: /登\s*录/ }).click();
  await expect(page.getByRole('heading', { name: '运行概览' })).toBeVisible();
}

test('admin can login and create executor and job through UI', async ({ page }) => {
  await loginAsAdmin(page);

  await page.getByRole('link', { name: '执行器管理' }).click();
  await expect(page.getByRole('heading', { name: '执行器管理' })).toBeVisible();
  await page.getByRole('button', { name: /新增执行器/ }).click();
  await page.getByLabel('AppName').fill('e2e-executor');
  await page.getByLabel('执行器名称').fill('E2E Executor');

  const groupRequest = page.waitForRequest((request) =>
    request.method() === 'POST' &&
    request.url().includes('/api/job-groups') &&
    Boolean(request.headers()['x-csrf-token'])
  );
  await page.getByRole('button', { name: /确\s*定|OK/ }).click();
  await groupRequest;
  await expect(page.getByText('e2e-executor')).toBeVisible();

  await page.getByRole('link', { name: '任务管理' }).click();
  await expect(page.getByRole('heading', { name: '任务管理' })).toBeVisible();
  await page.getByRole('button', { name: /新增任务/ }).click();
  await page.getByLabel('任务描述').fill('e2e job');
  await page.getByLabel('执行器 ID').fill('1');
  await page.getByLabel('负责人').fill('tester');
  await page.getByLabel('Cron / 间隔配置').fill('0/5 * * * * ?');
  await page.getByLabel('JobHandler').fill('demoHandler');
  await page.getByText('高级配置').click();
  await page.getByLabel('任务超时时间（秒）').fill('12');
  await page.getByLabel('失败重试次数').fill('2');
  await page.getByLabel('任务参数').fill('hello=world');
  await page.getByLabel('子任务 ID').fill('2,3');
  await page.getByLabel('告警邮箱').fill('ops@example.com');

  const jobRequest = page.waitForRequest((request) =>
    request.method() === 'POST' &&
    request.url().includes('/api/jobs') &&
    Boolean(request.headers()['x-csrf-token'])
  );
  await page.getByRole('button', { name: /确\s*定|OK/ }).click();
  const request = await jobRequest;
  const payload = request.postDataJSON();
  expect(payload).toMatchObject({
    misfireStrategy: 'DO_NOTHING',
    executorRouteStrategy: 'FIRST',
    executorBlockStrategy: 'SERIAL_EXECUTION',
    executorTimeout: 12,
    executorFailRetryCount: 2,
    glueType: 'BEAN',
    executorParam: 'hello=world',
    childJobId: '2,3',
    alarmEmail: 'ops@example.com'
  });
  await expect(page.getByText('e2e job')).toBeVisible();
  await expect(page.getByText('FIRST / SERIAL_EXECUTION')).toBeVisible();

  const logoutRequest = page.waitForRequest((request) =>
    request.method() === 'POST' &&
    request.url().includes('/api/auth/logout') &&
    Boolean(request.headers()['x-csrf-token'])
  );
  await page.getByRole('button', { name: /退出/ }).click();
  await logoutRequest;
  await expect(page.getByRole('button', { name: /登\s*录/ })).toBeVisible();
});

test('expired admin session is cleared and redirected to login', async ({ page }) => {
  await page.addInitScript(() => {
    window.localStorage.setItem('go_job_token', 'expired-token');
    window.localStorage.setItem('go_job_csrf_token', 'expired-csrf');
  });
  await page.route('**/api/me', async (route) => {
    await route.fulfill({ status: 401, json: { code: 401, msg: '未登录' } });
  });

  await page.goto('/');

  await expect(page.getByRole('button', { name: /登\s*录/ })).toBeVisible();
  await expect.poll(() => page.evaluate(() => window.localStorage.getItem('go_job_token'))).toBeNull();
  await expect.poll(() => page.evaluate(() => window.localStorage.getItem('go_job_csrf_token'))).toBeNull();
});

test('admin can change profile password through UI', async ({ page }) => {
  await loginAsAdmin(page);
  await page.route('**/api/profile/password', async (route) => {
    await route.fulfill({ json: { code: 200, msg: null, data: true } });
  });

  await page.getByRole('link', { name: '个人信息' }).click();
  await expect(page.getByRole('heading', { name: '个人信息' })).toBeVisible();
  await page.getByLabel('新密码').fill('new-pass-123');

  const passwordRequest = page.waitForRequest((request) =>
    request.method() === 'POST' &&
    request.url().includes('/api/profile/password') &&
    Boolean(request.headers()['x-csrf-token'])
  );
  await page.getByRole('button', { name: /保\s*存/ }).click();
  const payload = (await passwordRequest).postDataJSON();
  expect(payload).toMatchObject({ password: 'new-pass-123' });
});

test('admin can create a user through UI', async ({ page }) => {
  await loginAsAdmin(page);
  await page.route('**/api/users', async (route) => {
    if (route.request().method() === 'GET') {
      await route.fulfill({
        json: {
          code: 200,
          msg: null,
          data: [{ id: 1, username: 'admin', role: 1, permission: '' }]
        }
      });
      return;
    }
    await route.fulfill({ json: { code: 200, msg: null, data: true } });
  });

  await page.getByRole('link', { name: '用户权限' }).click();
  await expect(page.getByRole('heading', { name: '用户权限' })).toBeVisible();
  await expect(page.getByRole('row', { name: /admin .*管理员/ })).toBeVisible();
  await page.getByRole('button', { name: /新增用户/ }).click();
  await page.getByLabel('用户名').fill('ops-user');
  await page.getByLabel('初始密码').fill('ops-pass-123');
  await page.getByLabel('角色').fill('0');
  await page.getByLabel('执行器权限').fill('1,2');

  const userRequest = page.waitForRequest((request) =>
    request.method() === 'POST' &&
    request.url().includes('/api/users') &&
    Boolean(request.headers()['x-csrf-token'])
  );
  await page.getByRole('button', { name: /确\s*定|OK/ }).click();
  const payload = (await userRequest).postDataJSON();
  expect(payload).toMatchObject({
    username: 'ops-user',
    password: 'ops-pass-123',
    role: 0,
    permission: '1,2'
  });
});

test('admin can edit a user through UI', async ({ page }) => {
  await loginAsAdmin(page);
  await page.route('**/api/users', async (route) => {
    if (route.request().method() === 'GET') {
      await route.fulfill({
        json: {
          code: 200,
          msg: null,
          data: [{ id: 2, username: 'operator', role: 0, permission: '1' }]
        }
      });
      return;
    }
    await route.fulfill({ json: { code: 200, msg: null, data: true } });
  });

  await page.getByRole('link', { name: '用户权限' }).click();
  await expect(page.getByRole('heading', { name: '用户权限' })).toBeVisible();
  const operatorRow = page.getByRole('row', { name: /operator .*普通用户/ });
  await expect(operatorRow).toBeVisible();
  await operatorRow.getByRole('button', { name: '编辑' }).click();
  await expect(page.getByRole('dialog', { name: '编辑用户' })).toBeVisible();
  await expect(page.getByLabel('用户名')).toBeDisabled();
  await page.getByLabel('角色').fill('1');
  await page.getByLabel('执行器权限').fill('2,3');

  const userRequest = page.waitForRequest((request) =>
    request.method() === 'POST' &&
    request.url().includes('/api/users') &&
    Boolean(request.headers()['x-csrf-token'])
  );
  await page.getByRole('button', { name: /确\s*定|OK/ }).click();
  const payload = (await userRequest).postDataJSON();
  expect(payload).toMatchObject({
    id: 2,
    username: 'operator',
    role: 1,
    permission: '2,3'
  });
});

test('admin can inspect, kill, and clear logs through UI', async ({ page }) => {
  await loginAsAdmin(page);

  const logRows = [{
    id: 42,
    jobGroup: 1,
    jobId: 7,
    executorAddress: 'http://127.0.0.1:9999',
    executorHandler: 'demoHandler',
    triggerCode: 200,
    triggerMsg: '',
    handleCode: 0,
    handleMsg: '',
    triggerTime: '2026-06-06 10:00:00'
  }];

  await page.route('**/api/logs', async (route) => {
    await route.fulfill({ json: { code: 200, msg: null, data: logRows } });
  });
  await page.route('**/api/logs/42/rolling?*', async (route) => {
    const fromLineNum = new URL(route.request().url()).searchParams.get('fromLineNum');
    await route.fulfill({
      json: {
        code: 200,
        msg: null,
        data: fromLineNum === '2'
          ? { fromLineNum: 2, toLineNum: 2, content: 'second e2e line', end: true }
          : { fromLineNum: 1, toLineNum: 1, content: 'first e2e line', end: false }
      }
    });
  });
  await page.route('**/joblog/logKill', async (route) => {
    await route.fulfill({ json: { code: 200, msg: null, data: true } });
  });
  await page.route('**/joblog/clearLog', async (route) => {
    await route.fulfill({ json: { code: 200, msg: null, data: true } });
  });

  await page.getByRole('link', { name: '调度日志' }).click();
  await expect(page.getByRole('heading', { name: '调度日志' })).toBeVisible();
  await expect(page.getByText('demoHandler')).toBeVisible();

  await page.getByRole('button', { name: '查看日志' }).click();
  await expect(page.getByText('first e2e line')).toBeVisible();
  await page.getByRole('button', { name: '加载更多' }).click();
  await expect(page.getByText(/first e2e line\s+second e2e line/)).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page.getByText('first e2e line')).not.toBeVisible();

  const killRequest = page.waitForRequest((request) =>
    request.method() === 'POST' &&
    request.url().includes('/joblog/logKill') &&
    Boolean(request.headers()['x-csrf-token'])
  );
  const logRow = page.getByRole('row', { name: /42 7 .* demoHandler/ });
  await logRow.getByRole('button', { name: /终止/ }).click();
  await page.locator('.ant-popover').getByRole('button', { name: '终止' }).click();
  const killPayload = (await killRequest).postData() ?? '';
  expect(new URLSearchParams(killPayload).get('id')).toBe('42');

  const clearRequest = page.waitForRequest((request) =>
    request.method() === 'POST' &&
    request.url().includes('/joblog/clearLog') &&
    Boolean(request.headers()['x-csrf-token'])
  );
  await page.getByRole('button', { name: /清理日志/ }).click();
  const clearPayload = new URLSearchParams((await clearRequest).postData() ?? '');
  expect(clearPayload.get('jobGroup')).toBe('0');
  expect(clearPayload.get('jobId')).toBe('0');
  expect(clearPayload.get('type')).toBe('9');
});
