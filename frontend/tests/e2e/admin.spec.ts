import { test, expect, type Page } from '@playwright/test';

async function loginAsAdmin(page: Page) {
  await page.goto('/login');
  await expect(page.getByRole('button', { name: /登\s*录/ })).toBeVisible();

  await page.getByLabel('用户名').fill('admin');
  await page.getByLabel('密码').fill('admin123');
  await page.getByRole('button', { name: /登\s*录/ }).click();
  await expect(page.getByRole('heading', { name: '运行概览' })).toBeVisible();
}

async function login(page: Page, username: string, password: string) {
  await page.goto('/login');
  await expect(page.getByRole('button', { name: /登\s*录/ })).toBeVisible();

  await page.getByLabel('用户名').fill(username);
  await page.getByLabel('密码').fill(password);
  await page.getByRole('button', { name: /登\s*录/ }).click();
  await expect(page.getByRole('heading', { name: '运行概览' })).toBeVisible();
}

test('admin can login and create executor and job through UI', async ({ page }) => {
  await loginAsAdmin(page);

  await page.getByRole('link', { name: '执行器管理' }).click();
  await expect(page.getByRole('heading', { name: '执行器管理' })).toBeVisible();
  await page.getByRole('button', { name: /新增执行器/ }).click();
  const groupDialog = page.getByRole('dialog', { name: '新增 / 编辑执行器' });
  await groupDialog.getByRole('textbox').nth(0).fill('e2e-executor');
  await groupDialog.getByRole('textbox').nth(1).fill('E2E Executor');
  await groupDialog.getByLabel('地址类型').click();
  await page.locator('.ant-select-dropdown').getByText('手动录入', { exact: true }).click();
  await groupDialog.getByRole('textbox', { name: '手动地址' }).fill('http://127.0.0.1:9999');

  const groupRequest = page.waitForRequest((request) =>
    request.method() === 'POST' &&
    request.url().includes('/api/job-groups') &&
    Boolean(request.headers()['x-csrf-token'])
  );
  await groupDialog.getByRole('button', { name: /确\s*定|OK/ }).click();
  const groupPayload = (await groupRequest).postDataJSON();
  expect(groupPayload).toMatchObject({
    appName: 'e2e-executor',
    title: 'E2E Executor',
    addressType: 1,
    addressList: 'http://127.0.0.1:9999'
  });
  await expect(page.getByText('e2e-executor')).toBeVisible();
  await groupDialog.getByRole('button', { name: 'Close' }).click();
  await expect(groupDialog).not.toBeVisible();

  await page.getByRole('link', { name: '任务管理' }).click();
  await expect(page.getByRole('heading', { name: '任务管理' })).toBeVisible();
  await page.getByRole('button', { name: /新增任务/ }).click();
  const jobDialog = page.getByRole('dialog', { name: '新增 / 编辑任务' });
  await jobDialog.getByLabel('任务描述').fill('e2e job');
  await jobDialog.getByLabel('执行器 ID').fill('1');
  await jobDialog.getByLabel('负责人').fill('tester');
  await jobDialog.getByLabel('Cron / 间隔配置').fill('0/5 * * * * ?');
  await jobDialog.getByLabel('JobHandler').fill('demoHandler');
  await page.getByText('高级配置').click();
  await jobDialog.getByLabel('任务超时时间（秒）').fill('12');
  await jobDialog.getByLabel('失败重试次数').fill('2');
  await jobDialog.getByLabel('任务参数').fill('hello=world');
  await jobDialog.getByLabel('子任务 ID').fill('2,3');
  await jobDialog.getByLabel('告警邮箱').fill('ops@example.com');

  const jobRequest = page.waitForRequest((request) =>
    request.method() === 'POST' &&
    request.url().includes('/api/jobs') &&
    Boolean(request.headers()['x-csrf-token'])
  );
  await page.getByRole('button', { name: /确\s*定|OK/ }).click();
  const request = await jobRequest;
  const payload = request.postDataJSON();
  expect(payload).toMatchObject({
    jobDesc: 'e2e job',
    author: 'tester',
    jobGroup: 1,
    executorHandler: 'demoHandler',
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

test('normal user only sees permitted groups, jobs and logs through UI', async ({ page }) => {
  await page.route('**/api/auth/login', async (route) => {
    await route.fulfill({
      json: {
        code: 200,
        msg: null,
        data: { token: 'operator-token', csrfToken: 'operator-csrf' }
      }
    });
  });
  await page.route('**/api/me', async (route) => {
    await route.fulfill({
      json: {
        code: 200,
        msg: null,
        data: { username: 'operator', role: 0, permission: '1', csrfToken: 'operator-csrf' }
      }
    });
  });
  await page.route('**/api/job-groups**', async (route) => {
    await route.fulfill({
      json: {
        code: 200,
        msg: null,
        data: [
          { id: 1, appName: 'allowed-group', title: 'Allowed Group', addressType: 0, registryList: 'http://127.0.0.1:9999', addressList: '' }
        ]
      }
    });
  });
  await page.route('**/api/jobs**', async (route) => {
    const request = route.request();
    if (request.method() === 'GET') {
      await route.fulfill({
        json: {
          code: 200,
          msg: null,
          data: [
            {
              id: 8,
              jobGroup: 1,
              jobDesc: 'allowed job',
              author: 'operator',
              scheduleType: 'CRON',
              scheduleConf: '0 0 1 * * ?',
              executorRouteStrategy: 'FIRST',
              executorBlockStrategy: 'SERIAL_EXECUTION',
              executorFailRetryCount: 0,
              executorHandler: 'allowedHandler',
              triggerStatus: 1
            }
          ]
        }
      });
      return;
    }
    await route.continue();
  });
  await page.route('**/api/logs**', async (route) => {
    await route.fulfill({
      json: {
        code: 200,
        msg: null,
        data: [
          {
            id: 31,
            jobGroup: 1,
            jobId: 8,
            executorAddress: 'http://127.0.0.1:9999',
            executorHandler: 'allowedHandler',
            triggerCode: 200,
            triggerMsg: '',
            handleCode: 200,
            handleMsg: 'ok',
            triggerTime: '2026-06-06 12:00:00'
          }
        ]
      }
    });
  });
  await page.route('**/api/reports', async (route) => {
    await route.fulfill({
      json: {
        code: 200,
        msg: null,
        data: [{ id: 1, triggerDay: '2026-06-06', runningCount: 1, sucCount: 1, failCount: 0 }]
      }
    });
  });
  await page.route('**/api/users**', async (route) => {
    await route.fulfill({ status: 403, json: { code: 403, msg: '无权限' } });
  });

  await login(page, 'operator', 'operator123');

  await expect(page.getByRole('link', { name: '用户权限' })).not.toBeVisible();
  await expect(page.locator('.ant-statistic').filter({ hasText: '运行中任务' }).getByText('1')).toBeVisible();
  await expect(page.locator('.ant-statistic').filter({ hasText: '在线执行器' }).getByText('1')).toBeVisible();
  await expect(page.getByRole('row', { name: /8 allowedHandler 成功 2026-06-06 12:00:00/ })).toBeVisible();

  await page.goto('/users');
  await expect(page).toHaveURL(/\/$/);
  await expect(page.getByRole('heading', { name: '运行概览' })).toBeVisible();

  await page.getByRole('link', { name: '执行器管理' }).click();
  await expect(page.getByRole('heading', { name: '执行器管理' })).toBeVisible();
  await expect(page.getByText('allowed-group')).toBeVisible();
  await expect(page.getByText('Allowed Group')).toBeVisible();
  await expect(page.getByText('2 节点在线')).not.toBeVisible();

  await page.getByRole('link', { name: '任务管理' }).click();
  await expect(page.getByRole('heading', { name: '任务管理' })).toBeVisible();
  await expect(page.getByText('allowed job')).toBeVisible();
  await expect(page.getByText('allowedHandler')).toBeVisible();

  await page.getByRole('link', { name: '调度日志' }).click();
  await expect(page.getByRole('heading', { name: '调度日志' })).toBeVisible();
  await expect(page.getByRole('row', { name: /31 8 http:\/\/127.0.0.1:9999 allowedHandler 成功 成功 2026-06-06 12:00:00/ })).toBeVisible();
});

test('normal user sees forbidden message when triggering unauthorized job', async ({ page }) => {
  await page.route('**/api/auth/login', async (route) => {
    await route.fulfill({
      json: {
        code: 200,
        msg: null,
        data: { token: 'operator-token', csrfToken: 'operator-csrf' }
      }
    });
  });
  await page.route('**/api/me', async (route) => {
    await route.fulfill({
      json: {
        code: 200,
        msg: null,
        data: { username: 'operator', role: 0, permission: '1', csrfToken: 'operator-csrf' }
      }
    });
  });
  await page.route('**/api/job-groups**', async (route) => {
    await route.fulfill({ json: { code: 200, msg: null, data: [{ id: 1, appName: 'allowed-group', title: 'Allowed Group', addressType: 0, registryList: '', addressList: '' }] } });
  });
  await page.route('**/api/jobs**', async (route) => {
    const request = route.request();
    if (request.method() === 'GET') {
      await route.fulfill({
        json: {
          code: 200,
          msg: null,
          data: [
            {
              id: 9,
              jobGroup: 2,
              jobDesc: 'blocked job',
              author: 'admin',
              scheduleType: 'CRON',
              scheduleConf: '0 0 2 * * ?',
              executorRouteStrategy: 'FIRST',
              executorBlockStrategy: 'SERIAL_EXECUTION',
              executorFailRetryCount: 0,
              executorHandler: 'blockedHandler',
              triggerStatus: 1
            }
          ]
        }
      });
      return;
    }
    await route.fulfill({ status: 403, json: { code: 403, msg: '无任务权限' } });
  });
  await page.route('**/api/logs**', async (route) => {
    await route.fulfill({ json: { code: 200, msg: null, data: [] } });
  });
  await page.route('**/api/reports', async (route) => {
    await route.fulfill({ json: { code: 200, msg: null, data: [] } });
  });

  await login(page, 'operator', 'operator123');

  await page.getByRole('link', { name: '任务管理' }).click();
  await expect(page.getByRole('heading', { name: '任务管理' })).toBeVisible();
  await expect(page.getByText('blocked job')).toBeVisible();

  await page.getByRole('row', { name: /blocked job/ }).getByRole('button', { name: '触发' }).click();
  await expect(page.getByText('无任务权限')).toBeVisible();
});

test('normal user sees forbidden message when clearing unauthorized logs', async ({ page }) => {
  await page.route('**/api/auth/login', async (route) => {
    await route.fulfill({
      json: {
        code: 200,
        msg: null,
        data: { token: 'operator-token', csrfToken: 'operator-csrf' }
      }
    });
  });
  await page.route('**/api/me', async (route) => {
    await route.fulfill({
      json: {
        code: 200,
        msg: null,
        data: { username: 'operator', role: 0, permission: '1', csrfToken: 'operator-csrf' }
      }
    });
  });
  await page.route('**/api/job-groups**', async (route) => {
    await route.fulfill({
      json: {
        code: 200,
        msg: null,
        data: [{ id: 1, appName: 'allowed-group', title: 'Allowed Group', addressType: 0, registryList: '', addressList: '' }]
      }
    });
  });
  await page.route('**/api/jobs**', async (route) => {
    await route.fulfill({ json: { code: 200, msg: null, data: [] } });
  });
  await page.route('**/api/logs**', async (route) => {
    await route.fulfill({
      json: {
        code: 200,
        msg: null,
        data: [
          {
            id: 31,
            jobGroup: 2,
            jobId: 9,
            executorAddress: 'http://127.0.0.1:9999',
            executorHandler: 'blockedHandler',
            triggerCode: 200,
            triggerMsg: '',
            handleCode: 200,
            handleMsg: 'ok',
            triggerTime: '2026-06-06 12:00:00'
          }
        ]
      }
    });
  });
  await page.route('**/api/reports', async (route) => {
    await route.fulfill({ json: { code: 200, msg: null, data: [] } });
  });
  await page.route('**/joblog/clearLog', async (route) => {
    await route.fulfill({ status: 403, json: { code: 403, msg: '无执行器权限' } });
  });

  await login(page, 'operator', 'operator123');

  await page.getByRole('link', { name: '调度日志' }).click();
  await expect(page.getByRole('heading', { name: '调度日志' })).toBeVisible();
  await page.getByLabel('执行器 ID').fill('2');
  await page.getByRole('button', { name: '清理日志' }).click();
  await expect(page.getByText('无执行器权限')).toBeVisible();
});

test('normal user sees forbidden message when deleting an executor', async ({ page }) => {
  await page.route('**/api/auth/login', async (route) => {
    await route.fulfill({
      json: {
        code: 200,
        msg: null,
        data: { token: 'operator-token', csrfToken: 'operator-csrf' }
      }
    });
  });
  await page.route('**/api/me', async (route) => {
    await route.fulfill({
      json: {
        code: 200,
        msg: null,
        data: { username: 'operator', role: 0, permission: '1', csrfToken: 'operator-csrf' }
      }
    });
  });
  await page.route('**/api/job-groups', async (route) => {
    if (route.request().method() === 'GET') {
      await route.fulfill({
        json: {
          code: 200,
          msg: null,
          data: [{ id: 1, appName: 'allowed-group', title: 'Allowed Group', addressType: 0, registryList: '', addressList: '' }]
        }
      });
      return;
    }
    await route.fulfill({ status: 403, json: { code: 403, msg: '无执行器权限' } });
  });
  await page.route('**/api/job-groups/1', async (route) => {
    await route.fulfill({ status: 403, json: { code: 403, msg: '无执行器权限' } });
  });
  await page.route('**/api/jobs**', async (route) => {
    await route.fulfill({ json: { code: 200, msg: null, data: [] } });
  });
  await page.route('**/api/logs**', async (route) => {
    await route.fulfill({ json: { code: 200, msg: null, data: [] } });
  });
  await page.route('**/api/reports', async (route) => {
    await route.fulfill({ json: { code: 200, msg: null, data: [] } });
  });

  await login(page, 'operator', 'operator123');

  await page.getByRole('link', { name: '执行器管理' }).click();
  await expect(page.getByRole('heading', { name: '执行器管理' })).toBeVisible();
  const groupRow = page.getByRole('row', { name: /allowed-group.*Allowed Group/ });
  await expect(groupRow).toBeVisible();
  await groupRow.getByRole('button', { name: '删除' }).click();
  await page.locator('.ant-popover').filter({ hasText: '删除执行器' }).getByRole('button', { name: /确\s*定/ }).click();
  await expect(page.getByText('无执行器权限')).toBeVisible();
});

test('admin can view live dashboard summaries and recent logs', async ({ page }) => {
  await page.route('**/api/jobs', async (route) => {
    await route.fulfill({
      json: {
        code: 200,
        msg: null,
        data: [
          { id: 1, jobGroup: 1, jobDesc: 'running job', author: 'ops', scheduleType: 'CRON', scheduleConf: '0/5 * * * * ?', executorRouteStrategy: 'FIRST', executorHandler: 'runningHandler', triggerStatus: 1 },
          { id: 2, jobGroup: 1, jobDesc: 'stopped job', author: 'ops', scheduleType: 'CRON', scheduleConf: '0/10 * * * * ?', executorRouteStrategy: 'FIRST', executorHandler: 'stoppedHandler', triggerStatus: 0 }
        ]
      }
    });
  });
  await page.route('**/api/job-groups', async (route) => {
    await route.fulfill({
      json: {
        code: 200,
        msg: null,
        data: [
          { id: 1, appName: 'executor-a', title: 'Executor A', registryList: 'http://127.0.0.1:9999', addressList: '' },
          { id: 2, appName: 'executor-b', title: 'Executor B', registryList: '', addressList: '' }
        ]
      }
    });
  });
  await page.route('**/api/reports', async (route) => {
    await route.fulfill({
      json: {
        code: 200,
        msg: null,
        data: [{ id: 1, triggerDay: '2026-06-06', runningCount: 1, sucCount: 7, failCount: 2 }]
      }
    });
  });
  await page.route('**/api/logs', async (route) => {
    await route.fulfill({
      json: {
        code: 200,
        msg: null,
        data: [{
          id: 31,
          jobGroup: 1,
          jobId: 1,
          executorAddress: 'http://127.0.0.1:9999',
          executorHandler: 'runningHandler',
          triggerCode: 200,
          triggerMsg: '',
          handleCode: 200,
          handleMsg: 'ok',
          triggerTime: '2026-06-06 12:00:00'
        }]
      }
    });
  });

  await loginAsAdmin(page);

  await expect(page.locator('.ant-statistic').filter({ hasText: '运行中任务' }).getByText('1')).toBeVisible();
  await expect(page.locator('.ant-statistic').filter({ hasText: '今日成功' }).getByText('7')).toBeVisible();
  await expect(page.locator('.ant-statistic').filter({ hasText: '今日失败' }).getByText('2')).toBeVisible();
  await expect(page.locator('.ant-statistic').filter({ hasText: '在线执行器' }).getByText('1')).toBeVisible();
  await expect(page.getByRole('row', { name: /1 runningHandler 成功 2026-06-06 12:00:00/ })).toBeVisible();
});

test('dashboard recent logs show failed status for failed executions', async ({ page }) => {
  await page.route('**/api/jobs', async (route) => {
    await route.fulfill({ json: { code: 200, msg: null, data: [] } });
  });
  await page.route('**/api/job-groups', async (route) => {
    await route.fulfill({ json: { code: 200, msg: null, data: [] } });
  });
  await page.route('**/api/reports', async (route) => {
    await route.fulfill({ json: { code: 200, msg: null, data: [{ id: 1, triggerDay: '2026-06-06', runningCount: 0, sucCount: 0, failCount: 1 }] } });
  });
  await page.route('**/api/logs', async (route) => {
    await route.fulfill({
      json: {
        code: 200,
        msg: null,
        data: [{
          id: 32,
          jobGroup: 1,
          jobId: 8,
          executorAddress: 'http://127.0.0.1:9999',
          executorHandler: 'failedHandler',
          triggerCode: 200,
          triggerMsg: '',
          handleCode: 500,
          handleMsg: 'failed',
          triggerTime: '2026-06-06 12:30:00'
        }]
      }
    });
  });

  await loginAsAdmin(page);

  const row = page.getByRole('row', { name: /8 failedHandler 失败 2026-06-06 12:30:00/ });
  await expect(row).toBeVisible();
  await expect(row.getByText('失败')).toBeVisible();
  await expect(row.getByText('运行中')).toHaveCount(0);
});

test('admin can edit and delete an executor through UI', async ({ page }) => {
  await loginAsAdmin(page);

  let groups = [{
    id: 5,
    appName: 'billing-worker',
    title: 'Billing Worker',
    addressType: 0,
    registryList: 'http://127.0.0.1:9999',
    addressList: ''
  }];

  await page.route('**/api/job-groups', async (route) => {
    const request = route.request();
    if (request.method() === 'GET') {
      await route.fulfill({ json: { code: 200, msg: null, data: groups } });
      return;
    }
    const payload = request.postDataJSON();
    groups = [{ ...groups[0], ...payload }];
    await route.fulfill({ json: { code: 200, msg: null, data: true } });
  });
  await page.route('**/api/job-groups/5', async (route) => {
    if (route.request().method() === 'DELETE') {
      groups = [];
      await route.fulfill({ json: { code: 200, msg: null, data: true } });
      return;
    }
    await route.continue();
  });

  await page.getByRole('link', { name: '执行器管理' }).click();
  await expect(page.getByRole('heading', { name: '执行器管理' })).toBeVisible();
  const groupRow = page.getByRole('row', { name: /billing-worker.*Billing Worker/ });
  await expect(groupRow).toBeVisible();

  await groupRow.getByRole('button', { name: '编辑' }).click();
  const groupDialog = page.getByRole('dialog', { name: '新增 / 编辑执行器' });
  await groupDialog.getByRole('textbox').nth(1).fill('Billing Worker Edited');
  await groupDialog.getByLabel('地址类型').click();
  await page.locator('.ant-select-dropdown').getByText('手动录入', { exact: true }).click();
  await groupDialog.getByRole('textbox', { name: '手动地址' }).fill('http://127.0.0.1:9998');

  const editRequest = page.waitForRequest((request) =>
    request.method() === 'POST' &&
    request.url().includes('/api/job-groups') &&
    Boolean(request.headers()['x-csrf-token'])
  );
  await groupDialog.getByRole('button', { name: /确\s*定|OK/ }).click();
  const editPayload = (await editRequest).postDataJSON();
  expect(editPayload).toMatchObject({
    id: 5,
    appName: 'billing-worker',
    title: 'Billing Worker Edited',
    addressType: 1,
    addressList: 'http://127.0.0.1:9998'
  });
  await expect(page.getByText('Billing Worker Edited')).toBeVisible();
  await expect(page.getByRole('row', { name: /billing-worker.*Billing Worker Edited.*手动录入/ })).toBeVisible();

  const deleteRequest = page.waitForRequest((request) =>
    request.method() === 'DELETE' &&
    request.url().includes('/api/job-groups/5') &&
    Boolean(request.headers()['x-csrf-token'])
  );
  await page.getByRole('row', { name: /billing-worker.*Billing Worker Edited/ }).getByRole('button', { name: '删除' }).click();
  await page.locator('.ant-popover').filter({ hasText: '删除执行器' }).getByRole('button', { name: /确\s*定/ }).click();
  await deleteRequest;
  await expect(page.getByText('billing-worker')).not.toBeVisible();
});

test('admin can search executors through UI', async ({ page }) => {
  await loginAsAdmin(page);
  const groups = [
    { id: 5, appName: 'billing-worker', title: 'Billing Worker', addressType: 0, registryList: '', addressList: '' },
    { id: 6, appName: 'report-worker', title: 'Report Worker', addressType: 0, registryList: '', addressList: '' }
  ];
  await page.route('**/api/job-groups**', async (route) => {
    const request = route.request();
    if (request.method() !== 'GET') {
      await route.continue();
      return;
    }
    const url = new URL(request.url());
    const appName = url.searchParams.get('appName')?.toLowerCase() ?? '';
    const title = url.searchParams.get('title')?.toLowerCase() ?? '';
    const filtered = groups.filter((group) =>
      (!appName || group.appName.toLowerCase().includes(appName)) &&
      (!title || group.title.toLowerCase().includes(title))
    );
    await route.fulfill({ json: { code: 200, msg: null, data: filtered } });
  });

  await page.getByRole('link', { name: '执行器管理' }).click();
  await expect(page.getByText('billing-worker')).toBeVisible();
  await expect(page.getByText('report-worker')).toBeVisible();

  const searchRequest = page.waitForRequest((request) => {
    const url = new URL(request.url());
    return request.method() === 'GET' &&
      url.pathname === '/api/job-groups' &&
      url.searchParams.get('appName') === 'billing' &&
      url.searchParams.get('title') === 'Worker';
  });
  await page.getByLabel('搜索 AppName').fill('billing');
  await page.getByLabel('搜索执行器名称').fill('Worker');
  await page.getByRole('button', { name: /搜\s*索/ }).click();
  await searchRequest;
  await expect(page.getByText('billing-worker')).toBeVisible();
  await expect(page.getByText('report-worker')).not.toBeVisible();
});

test('admin can inspect aggregated online executor nodes through UI', async ({ page }) => {
  await loginAsAdmin(page);
  await page.route('**/api/job-groups**', async (route) => {
    await route.fulfill({
      json: {
        code: 200,
        msg: null,
        data: [
          {
            id: 5,
            appName: 'billing-worker',
            title: 'Billing Worker',
            addressType: 0,
            registryList: 'http://127.0.0.1:9999,http://127.0.0.1:9998',
            addressList: ''
          },
          {
            id: 6,
            appName: 'report-worker',
            title: 'Report Worker',
            addressType: 0,
            registryList: '',
            addressList: ''
          }
        ]
      }
    });
  });

  await page.getByRole('link', { name: '执行器管理' }).click();
  await expect(page.getByRole('heading', { name: '执行器管理' })).toBeVisible();
  await expect(page.getByRole('row', { name: /billing-worker.*自动注册/ })).toBeVisible();
  await expect(page.getByRole('row', { name: /billing-worker.*2 节点在线.*127.0.0.1:9999.*127.0.0.1:9998/ })).toBeVisible();
  await expect(page.getByRole('row', { name: /report-worker.*离线/ })).toBeVisible();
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

test('admin sees password validation errors from profile UI', async ({ page }) => {
  await loginAsAdmin(page);
  await page.route('**/api/profile/password', async (route) => {
    await route.fulfill({ status: 400, json: { code: 400, msg: '密码长度至少 8 位' } });
  });

  await page.getByRole('link', { name: '个人信息' }).click();
  await expect(page.getByRole('heading', { name: '个人信息' })).toBeVisible();
  await page.getByLabel('新密码').fill('new-pass-123');
  await page.getByRole('button', { name: /保\s*存/ }).click();
  await expect(page.getByText('密码长度至少 8 位')).toBeVisible();
});

test('admin can create a user through UI', async ({ page }) => {
  await loginAsAdmin(page);
  await page.route('**/api/job-groups', async (route) => {
    await route.fulfill({
      json: {
        code: 200,
        msg: null,
        data: [
          { id: 1, appName: 'executor-a', title: '执行器 A' },
          { id: 2, appName: 'executor-b', title: '执行器 B' }
        ]
      }
    });
  });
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
  const userDialog = page.getByRole('dialog', { name: '新增用户' });
  await userDialog.getByRole('textbox').first().fill('ops-user');
  await userDialog.getByLabel('初始密码').fill('ops-pass-123');
  await userDialog.getByRole('combobox', { name: '执行器权限' }).click();
  await page.locator('.ant-select-dropdown').getByText('执行器 A (#1)', { exact: true }).click();
  await userDialog.getByRole('combobox', { name: '执行器权限' }).click();
  await page.locator('.ant-select-dropdown').getByText('执行器 B (#2)', { exact: true }).click();
  await page.keyboard.press('Escape');

  const userRequest = page.waitForRequest((request) =>
    request.method() === 'POST' &&
    request.url().includes('/api/users') &&
    Boolean(request.headers()['x-csrf-token'])
  );
  await userDialog.getByRole('button', { name: /确\s*定|OK/ }).click();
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
  await page.route('**/api/job-groups', async (route) => {
    await route.fulfill({
      json: {
        code: 200,
        msg: null,
        data: [
          { id: 1, appName: 'executor-a', title: '执行器 A' },
          { id: 2, appName: 'executor-b', title: '执行器 B' },
          { id: 3, appName: 'executor-c', title: '执行器 C' }
        ]
      }
    });
  });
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
  const userDialog = page.getByRole('dialog', { name: '编辑用户' });
  await expect(userDialog).toBeVisible();
  await expect(userDialog.getByRole('textbox').first()).toBeDisabled();
  await userDialog.getByRole('combobox').nth(0).click();
  await page.keyboard.press('ArrowUp');
  await page.keyboard.press('Enter');
  await expect(userDialog.getByText('执行器 A (#1)')).toBeVisible();

  const userRequest = page.waitForRequest((request) =>
    request.method() === 'POST' &&
    request.url().includes('/api/users') &&
    Boolean(request.headers()['x-csrf-token'])
  );
  await userDialog.getByRole('button', { name: /确\s*定|OK/ }).click();
  const payload = (await userRequest).postDataJSON();
  expect(payload).toMatchObject({
    id: 2,
    username: 'operator',
    role: 1,
    permission: '1'
  });
});

test('admin can delete a user through UI', async ({ page }) => {
  await loginAsAdmin(page);
  let users = [
    { id: 1, username: 'admin', role: 1, permission: '' },
    { id: 3, username: 'temp-user', role: 0, permission: '1' }
  ];
  await page.route('**/api/job-groups', async (route) => {
    await route.fulfill({ json: { code: 200, msg: null, data: [{ id: 1, appName: 'executor-a', title: '执行器 A' }] } });
  });
  await page.route('**/api/users', async (route) => {
    if (route.request().method() === 'GET') {
      await route.fulfill({ json: { code: 200, msg: null, data: users } });
      return;
    }
    await route.fulfill({ json: { code: 200, msg: null, data: true } });
  });
  await page.route('**/api/users/3', async (route) => {
    if (route.request().method() === 'DELETE') {
      users = users.filter((user) => user.id !== 3);
      await route.fulfill({ json: { code: 200, msg: null, data: true } });
      return;
    }
    await route.continue();
  });

  await page.getByRole('link', { name: '用户权限' }).click();
  await expect(page.getByRole('heading', { name: '用户权限' })).toBeVisible();
  const userRow = page.getByRole('row', { name: /temp-user .*普通用户/ });
  await expect(userRow).toBeVisible();

  const deleteRequest = page.waitForRequest((request) =>
    request.method() === 'DELETE' &&
    request.url().includes('/api/users/3') &&
    Boolean(request.headers()['x-csrf-token'])
  );
  await userRow.getByRole('button', { name: '删除' }).click();
  await page.locator('.ant-popover').filter({ hasText: '删除用户' }).getByRole('button', { name: /确\s*定/ }).click();
  await deleteRequest;
  await expect(page.getByText('temp-user')).not.toBeVisible();
});

test('admin can search users through UI', async ({ page }) => {
  await loginAsAdmin(page);
  const users = [
    { id: 1, username: 'admin', role: 1, permission: '' },
    { id: 2, username: 'operator', role: 0, permission: '1' },
    { id: 3, username: 'auditor', role: 0, permission: '2' }
  ];
  await page.route('**/api/job-groups', async (route) => {
    await route.fulfill({
      json: {
        code: 200,
        msg: null,
        data: [
          { id: 1, appName: 'executor-a', title: '执行器 A' },
          { id: 2, appName: 'executor-b', title: '执行器 B' }
        ]
      }
    });
  });
  await page.route('**/api/users**', async (route) => {
    const request = route.request();
    if (request.method() !== 'GET') {
      await route.continue();
      return;
    }
    const url = new URL(request.url());
    const username = url.searchParams.get('username')?.toLowerCase() ?? '';
    const role = url.searchParams.get('role');
    const filtered = users.filter((user) =>
      (!username || user.username.toLowerCase().includes(username)) &&
      (!role || String(user.role) === role)
    );
    await route.fulfill({ json: { code: 200, msg: null, data: filtered } });
  });

  await page.getByRole('link', { name: '用户权限' }).click();
  await expect(page.getByText('operator')).toBeVisible();
  await expect(page.getByText('auditor')).toBeVisible();
  await expect(page.getByText('执行器 A (#1)')).toBeVisible();
  await expect(page.getByText('执行器 B (#2)')).toBeVisible();

  const searchRequest = page.waitForRequest((request) => {
    const url = new URL(request.url());
    return request.method() === 'GET' &&
      url.pathname === '/api/users' &&
      url.searchParams.get('username') === 'auditor' &&
      url.searchParams.get('role') === '0';
  });
  await page.getByLabel('搜索用户').fill('auditor');
  await page.getByLabel('筛选用户角色').click();
  await page.getByTitle('普通用户').click();
  await page.getByRole('button', { name: /搜\s*索/ }).click();
  await searchRequest;
  await expect(page.getByText('auditor')).toBeVisible();
  await expect(page.getByText('operator')).not.toBeVisible();
});

test('admin can search jobs through UI', async ({ page }) => {
  await loginAsAdmin(page);
  const jobs = [
    {
      id: 8,
      jobGroup: 1,
      jobDesc: 'nightly import',
      author: 'ops',
      scheduleType: 'CRON',
      scheduleConf: '0 0 1 * * ?',
      executorRouteStrategy: 'FIRST',
      executorBlockStrategy: 'SERIAL_EXECUTION',
      executorFailRetryCount: 0,
      executorHandler: 'importHandler',
      triggerStatus: 0
    },
    {
      id: 9,
      jobGroup: 2,
      jobDesc: 'billing cleanup',
      author: 'finance',
      scheduleType: 'CRON',
      scheduleConf: '0 0 2 * * ?',
      executorRouteStrategy: 'FIRST',
      executorBlockStrategy: 'SERIAL_EXECUTION',
      executorFailRetryCount: 0,
      executorHandler: 'billingHandler',
      triggerStatus: 1
    }
  ];
  await page.route('**/api/jobs**', async (route) => {
    const url = new URL(route.request().url());
    const jobGroup = url.searchParams.get('jobGroup');
    const jobDesc = url.searchParams.get('jobDesc')?.toLowerCase() ?? '';
    const executorHandler = url.searchParams.get('executorHandler')?.toLowerCase() ?? '';
    const author = url.searchParams.get('author')?.toLowerCase() ?? '';
    const triggerStatus = url.searchParams.get('triggerStatus');
    const filtered = jobs.filter((job) =>
      (!jobGroup || String(job.jobGroup) === jobGroup) &&
      (!jobDesc || job.jobDesc.toLowerCase().includes(jobDesc)) &&
      (!executorHandler || job.executorHandler.toLowerCase().includes(executorHandler)) &&
      (!author || job.author.toLowerCase().includes(author)) &&
      (!triggerStatus || String(job.triggerStatus) === triggerStatus)
    );
    await route.fulfill({ json: { code: 200, msg: null, data: filtered } });
  });

  await page.getByRole('link', { name: '任务管理' }).click();
  await expect(page.getByText('nightly import')).toBeVisible();
  await expect(page.getByText('billing cleanup')).toBeVisible();

  const searchRequest = page.waitForRequest((request) => {
    const url = new URL(request.url());
    return request.method() === 'GET' &&
      url.pathname === '/api/jobs' &&
      url.searchParams.get('jobGroup') === '2' &&
      url.searchParams.get('jobDesc') === 'billing' &&
      url.searchParams.get('executorHandler') === 'billingHandler' &&
      url.searchParams.get('author') === 'finance' &&
      url.searchParams.get('triggerStatus') === '1';
  });
  await page.getByLabel('执行器').fill('2');
  await page.getByLabel('筛选状态').click();
  await page.getByTitle('运行中').click();
  await page.getByLabel('搜索任务').fill('billing');
  await page.getByLabel('搜索 Handler').fill('billingHandler');
  await page.getByLabel('搜索负责人').fill('finance');
  await page.getByRole('button', { name: /搜\s*索/ }).click();
  await searchRequest;
  await expect(page.getByText('billing cleanup')).toBeVisible();
  await expect(page.getByText('nightly import')).not.toBeVisible();
});

test('admin can edit, start, stop, trigger, and delete a job through UI', async ({ page }) => {
  await loginAsAdmin(page);

  let jobs = [{
    id: 8,
    jobGroup: 1,
    jobDesc: 'nightly import',
    author: 'ops',
    scheduleType: 'CRON',
    scheduleConf: '0 0 1 * * ?',
    misfireStrategy: 'DO_NOTHING',
    executorRouteStrategy: 'FIRST',
    executorBlockStrategy: 'SERIAL_EXECUTION',
    executorTimeout: 0,
    executorFailRetryCount: 0,
    glueType: 'BEAN',
    executorHandler: 'importHandler',
    executorParam: '',
    childJobId: '',
    alarmEmail: '',
    triggerStatus: 0
  }];

  await page.route('**/api/jobs', async (route) => {
    const request = route.request();
    if (request.method() === 'GET') {
      await route.fulfill({ json: { code: 200, msg: null, data: jobs } });
      return;
    }
    const payload = request.postDataJSON();
    jobs = [{ ...jobs[0], ...payload }];
    await route.fulfill({ json: { code: 200, msg: null, data: true } });
  });
  await page.route('**/api/jobs/8/start', async (route) => {
    jobs = [{ ...jobs[0], triggerStatus: 1 }];
    await route.fulfill({ json: { code: 200, msg: null, data: { id: 8, status: 'started' } } });
  });
  await page.route('**/api/jobs/8/stop', async (route) => {
    jobs = [{ ...jobs[0], triggerStatus: 0 }];
    await route.fulfill({ json: { code: 200, msg: null, data: { id: 8, status: 'stopped' } } });
  });
  await page.route('**/api/jobs/8/trigger', async (route) => {
    await route.fulfill({ json: { code: 200, msg: null, data: { id: 8, status: 'triggered' } } });
  });
  await page.route('**/api/jobs/8', async (route) => {
    if (route.request().method() === 'DELETE') {
      jobs = [];
      await route.fulfill({ json: { code: 200, msg: null, data: true } });
      return;
    }
    await route.continue();
  });
  await page.route('**/jobinfo/nextTriggerTime**', async (route) => {
    const url = new URL(route.request().url());
    await route.fulfill({
      json: {
        code: 200,
        msg: null,
        data: [
          `${url.searchParams.get('scheduleType')}-1`,
          `${url.searchParams.get('scheduleConf')}-2`
        ]
      }
    });
  });

  await page.getByRole('link', { name: '任务管理' }).click();
  await expect(page.getByRole('heading', { name: '任务管理' })).toBeVisible();
  const jobRow = page.getByRole('row', { name: /nightly import .* importHandler/ });
  await expect(jobRow).toBeVisible();

  await jobRow.getByRole('button', { name: '编辑' }).click();
  const jobDialog = page.getByRole('dialog', { name: '新增 / 编辑任务' });
  await jobDialog.getByLabel('任务描述').fill('nightly import edited');
  await jobDialog.getByLabel('负责人').fill('release');
  const previewRequest = page.waitForRequest((request) => {
    const url = new URL(request.url());
    return request.method() === 'GET' &&
      url.pathname === '/jobinfo/nextTriggerTime' &&
      url.searchParams.get('scheduleType') === 'CRON' &&
      url.searchParams.get('scheduleConf') === '0 0 1 * * ?';
  });
  await jobDialog.getByRole('button', { name: '预览未来 5 次触发时间' }).click();
  await previewRequest;
  await expect(jobDialog.getByText('CRON-1')).toBeVisible();
  await expect(jobDialog.getByText('0 0 1 * * ?-2')).toBeVisible();
  await page.getByText('高级配置').click();
  await jobDialog.getByLabel('失败重试次数').fill('3');

  const editRequest = page.waitForRequest((request) =>
    request.method() === 'POST' &&
    request.url().includes('/api/jobs') &&
    Boolean(request.headers()['x-csrf-token'])
  );
  await page.getByRole('button', { name: /确\s*定|OK/ }).click();
  const editPayload = (await editRequest).postDataJSON();
  expect(editPayload).toMatchObject({
    id: 8,
    jobDesc: 'nightly import edited',
    author: 'release',
    executorFailRetryCount: 3,
    executorHandler: 'importHandler'
  });
  await expect(page.getByText('nightly import edited')).toBeVisible();

  const startRequest = page.waitForRequest((request) =>
    request.method() === 'POST' &&
    request.url().includes('/api/jobs/8/start') &&
    Boolean(request.headers()['x-csrf-token'])
  );
  await page.getByRole('row', { name: /nightly import edited/ }).getByRole('button', { name: '启动' }).click();
  await page.locator('.ant-popover').filter({ hasText: '启动任务' }).getByRole('button', { name: /确\s*定/ }).click();
  await startRequest;
  await expect(page.getByRole('row', { name: /nightly import edited .*运行中/ })).toBeVisible();

  const stopRequest = page.waitForRequest((request) =>
    request.method() === 'POST' &&
    request.url().includes('/api/jobs/8/stop') &&
    Boolean(request.headers()['x-csrf-token'])
  );
  await page.getByRole('row', { name: /nightly import edited/ }).getByRole('button', { name: '停止' }).click();
  await page.locator('.ant-popover').filter({ hasText: '停止任务' }).getByRole('button', { name: /确\s*定/ }).click();
  await stopRequest;
  await expect(page.getByRole('row', { name: /nightly import edited .*已停止/ })).toBeVisible();

  const triggerRequest = page.waitForRequest((request) =>
    request.method() === 'POST' &&
    request.url().includes('/api/jobs/8/trigger') &&
    Boolean(request.headers()['x-csrf-token'])
  );
  await page.getByRole('row', { name: /nightly import edited/ }).getByRole('button', { name: '触发' }).click();
  await triggerRequest;

  const deleteRequest = page.waitForRequest((request) =>
    request.method() === 'DELETE' &&
    request.url().includes('/api/jobs/8') &&
    Boolean(request.headers()['x-csrf-token'])
  );
  await page.getByRole('row', { name: /nightly import edited/ }).getByRole('button', { name: '删除' }).click();
  await page.locator('.ant-popover').filter({ hasText: '删除任务' }).getByRole('button', { name: /确\s*定/ }).click();
  await deleteRequest;
  await expect(page.getByText('nightly import edited')).not.toBeVisible();
});

test('admin sees schedule preview errors before saving a job', async ({ page }) => {
  await loginAsAdmin(page);
  await page.route('**/api/jobs', async (route) => {
    if (route.request().method() === 'GET') {
      await route.fulfill({ json: { code: 200, msg: null, data: [] } });
      return;
    }
    await route.fulfill({ json: { code: 200, msg: null, data: true } });
  });
  await page.route('**/jobinfo/nextTriggerTime**', async (route) => {
    await route.fulfill({ status: 400, json: { code: 400, msg: '调度配置无效: invalid interval' } });
  });

  await page.getByRole('link', { name: '任务管理' }).click();
  await page.getByRole('button', { name: /新增任务/ }).click();
  const jobDialog = page.getByRole('dialog', { name: '新增 / 编辑任务' });
  await jobDialog.getByLabel('任务描述').fill('preview check');
  await jobDialog.getByLabel('执行器 ID').fill('1');
  await jobDialog.getByLabel('负责人').fill('tester');
  await jobDialog.getByLabel('调度类型').click();
  await page.locator('.ant-select-dropdown').getByText('FIX_DELAY', { exact: true }).click();
  await jobDialog.getByLabel('Cron / 间隔配置').fill('bad-value');

  await jobDialog.getByRole('button', { name: '预览未来 5 次触发时间' }).click();
  await expect(page.getByText('调度配置无效: invalid interval')).toBeVisible();
  await expect(jobDialog.getByText('bad-value-2')).not.toBeVisible();
});

test('admin can backfill and save GLUE source through UI', async ({ page }) => {
  await loginAsAdmin(page);

  const jobs = [{
    id: 8,
    jobGroup: 1,
    jobDesc: 'glue import',
    author: 'ops',
    scheduleType: 'CRON',
    scheduleConf: '0 0 1 * * ?',
    misfireStrategy: 'DO_NOTHING',
    executorRouteStrategy: 'FIRST',
    executorBlockStrategy: 'SERIAL_EXECUTION',
    executorTimeout: 0,
    executorFailRetryCount: 0,
    glueType: 'GLUE_SHELL',
    executorHandler: 'glueHandler',
    executorParam: '',
    childJobId: '',
    alarmEmail: '',
    triggerStatus: 0
  }];

  await page.route('**/api/jobs', async (route) => {
    await route.fulfill({ json: { code: 200, msg: null, data: jobs } });
  });
  await page.route('**/api/jobs/8/glue', async (route) => {
    if (route.request().method() === 'GET') {
      await route.fulfill({
        json: {
          code: 200,
          msg: null,
          data: { id: 3, jobId: 8, glueType: 'GLUE_SHELL', glueSource: 'echo latest', glueRemark: 'latest save' }
        }
      });
      return;
    }
    await route.fulfill({ json: { code: 200, msg: null, data: true } });
  });
  await page.route('**/api/jobs/8/glue/history', async (route) => {
    await route.fulfill({
      json: {
        code: 200,
        msg: null,
        data: [
          { id: 3, jobId: 8, glueType: 'GLUE_SHELL', glueSource: 'echo latest', glueRemark: 'latest save', updateTime: '2026-06-06 11:00:00' },
          { id: 2, jobId: 8, glueType: 'GLUE_SHELL', glueSource: 'echo rollback', glueRemark: 'rollback save', updateTime: '2026-06-06 10:00:00' }
        ]
      }
    });
  });

  await page.getByRole('link', { name: '任务管理' }).click();
  await expect(page.getByRole('heading', { name: '任务管理' })).toBeVisible();
  await page.getByRole('row', { name: /glue import.*glueHandler/ }).getByRole('button', { name: /GLUE/ }).click();
  const glueDialog = page.getByRole('dialog', { name: /GLUE 源码 - glue import/ });
  await expect(glueDialog).toBeVisible();
  await expect(glueDialog.getByRole('textbox', { name: '源码' })).toHaveValue('echo latest');

  await page.getByRole('row', { name: /rollback save/ }).getByRole('button', { name: '回填' }).click();
  await expect(glueDialog.getByRole('textbox', { name: '源码' })).toHaveValue('echo rollback');
  await glueDialog.getByRole('textbox', { name: '备注' }).fill('rollback replay');

  const saveRequest = page.waitForRequest((request) =>
    request.method() === 'POST' &&
    request.url().includes('/api/jobs/8/glue') &&
    Boolean(request.headers()['x-csrf-token'])
  );
  await page.getByRole('button', { name: '保存版本' }).click();
  const savePayload = (await saveRequest).postDataJSON();
  expect(savePayload).toMatchObject({
    glueType: 'GLUE_SHELL',
    glueSource: 'echo rollback',
    glueRemark: 'rollback replay'
  });
});

test('admin can view report totals and details through UI', async ({ page }) => {
  await loginAsAdmin(page);
  await page.route('**/api/reports', async (route) => {
    await route.fulfill({
      json: {
        code: 200,
        msg: null,
        data: [
          { id: 1, triggerDay: '2026-06-06', runningCount: 2, sucCount: 8, failCount: 1 },
          { id: 2, triggerDay: '2026-06-05', runningCount: 1, sucCount: 4, failCount: 3 }
        ]
      }
    });
  });

  await page.getByRole('link', { name: '运行报表' }).click();
  await expect(page.getByRole('heading', { name: '运行报表' })).toBeVisible();
  await expect(page.locator('.ant-statistic').filter({ hasText: '运行中' }).getByText('3')).toBeVisible();
  await expect(page.locator('.ant-statistic').filter({ hasText: '成功' }).getByText('12')).toBeVisible();
  await expect(page.locator('.ant-statistic').filter({ hasText: '失败' }).getByText('4')).toBeVisible();
  await expect(page.getByLabel('调度趋势图')).toContainText('2026-06-06');
  await expect(page.getByRole('row', { name: /2026-06-06 2 8 1/ })).toBeVisible();
  await expect(page.getByRole('row', { name: /2026-06-05 1 4 3/ })).toBeVisible();
});

test('report page accepts legacy content envelope', async ({ page }) => {
  await loginAsAdmin(page);
  await page.route('**/api/reports', async (route) => {
    await route.fulfill({
      json: {
        code: 200,
        content: [
          { id: 1, triggerDay: '2026-06-06', runningCount: 2, sucCount: 8, failCount: 1 },
          { id: 2, triggerDay: '2026-06-05', runningCount: 1, sucCount: 4, failCount: 3 }
        ]
      }
    });
  });

  await page.getByRole('link', { name: '运行报表' }).click();
  await expect(page.getByRole('heading', { name: '运行报表' })).toBeVisible();
  await expect(page.locator('.ant-statistic').filter({ hasText: '运行中' }).getByText('3')).toBeVisible();
  await expect(page.locator('.ant-statistic').filter({ hasText: '成功' }).getByText('12')).toBeVisible();
  await expect(page.locator('.ant-statistic').filter({ hasText: '失败' }).getByText('4')).toBeVisible();
});

test('admin can inspect, kill, and clear logs through UI', async ({ page }) => {
  await loginAsAdmin(page);

  const logRows = [
    {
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
    },
    {
      id: 43,
      jobGroup: 2,
      jobId: 8,
      executorAddress: 'http://127.0.0.1:9998',
      executorHandler: 'failedHandler',
      triggerCode: 200,
      triggerMsg: '',
      handleCode: 500,
      handleMsg: 'failed',
      triggerTime: '2026-06-06 10:01:00'
    }
  ];

  await page.route(/\/api\/logs(?:\?.*)?$/, async (route) => {
    const url = new URL(route.request().url());
    const jobGroup = url.searchParams.get('jobGroup');
    const jobId = url.searchParams.get('jobId');
    const logStatus = url.searchParams.get('logStatus');
    const executorHandler = url.searchParams.get('executorHandler')?.toLowerCase() ?? '';
    const filterTime = url.searchParams.get('filterTime');
    const [triggerStart, triggerEnd] = filterTime?.split(' - ') ?? [];
    const filtered = logRows.filter((log) =>
      (!jobGroup || String(log.jobGroup) === jobGroup) &&
      (!jobId || String(log.jobId) === jobId) &&
      (!executorHandler || log.executorHandler.toLowerCase().includes(executorHandler)) &&
      (!logStatus || (logStatus === '1' ? log.handleCode === 200 : logStatus === '2' ? log.handleCode !== 0 && log.handleCode !== 200 : log.handleCode === 0)) &&
      (!triggerStart || log.triggerTime >= triggerStart) &&
      (!triggerEnd || log.triggerTime <= triggerEnd)
    );
    await route.fulfill({ json: { code: 200, msg: null, data: filtered } });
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
  await expect(page.getByText('failedHandler')).toBeVisible();
  await expect(page.getByRole('row', { name: /42 7 .* demoHandler/ }).getByText('运行中')).toBeVisible();
  await expect(page.getByRole('row', { name: /43 8 .* failedHandler/ }).getByText('失败')).toBeVisible();

  const searchRequest = page.waitForRequest((request) => {
    const url = new URL(request.url());
    return request.method() === 'GET' &&
      url.pathname === '/api/logs' &&
      url.searchParams.get('jobGroup') === '2' &&
      url.searchParams.get('jobId') === '8' &&
      url.searchParams.get('logStatus') === '2' &&
      url.searchParams.get('executorHandler') === 'failed' &&
      url.searchParams.get('filterTime') === '2026-06-06 10:00:30 - 2026-06-06 10:01:30';
  });
  await page.getByLabel('筛选执行器').fill('2');
  await page.getByLabel('筛选任务').fill('8');
  await page.getByLabel('日志状态').click();
  await page.getByTitle('失败').click();
  await page.getByLabel('搜索 Handler').fill('failed');
  await page.getByLabel('开始时间').fill('2026-06-06 10:00:30');
  await page.getByLabel('结束时间').fill('2026-06-06 10:01:30');
  await page.getByRole('button', { name: /搜\s*索/ }).click();
  await searchRequest;
  await expect(page.getByText('failedHandler')).toBeVisible();
  await expect(page.getByText('demoHandler')).not.toBeVisible();

  await page.getByRole('button', { name: /重\s*置/ }).click();
  await expect(page.getByText('demoHandler')).toBeVisible();

  const runningLogRow = page.getByRole('row', { name: /42 7 .* demoHandler/ });
  await runningLogRow.getByRole('button', { name: '查看日志' }).click();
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
  await runningLogRow.getByRole('button', { name: /终止/ }).click();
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

test('admin can clear logs with scoped retention strategy through UI', async ({ page }) => {
  await loginAsAdmin(page);
  await page.route(/\/api\/logs(?:\?.*)?$/, async (route) => {
    await route.fulfill({ json: { code: 200, msg: null, data: [] } });
  });
  await page.route('**/joblog/clearLog', async (route) => {
    await route.fulfill({ json: { code: 200, msg: null, data: true } });
  });

  await page.getByRole('link', { name: '调度日志' }).click();
  await expect(page.getByRole('heading', { name: '调度日志' })).toBeVisible();
  await page.getByRole('spinbutton', { name: '执行器 ID' }).fill('2');
  await page.getByRole('spinbutton', { name: '任务 ID' }).fill('8');
  await page.getByLabel('清理类型').click();
  await page.locator('.ant-select-dropdown').getByText('保留最近 1000 条', { exact: true }).click();

  const clearRequest = page.waitForRequest((request) =>
    request.method() === 'POST' &&
    request.url().includes('/joblog/clearLog') &&
    Boolean(request.headers()['x-csrf-token'])
  );
  await page.getByRole('button', { name: /清理日志/ }).click();
  const clearPayload = new URLSearchParams((await clearRequest).postData() ?? '');
  expect(clearPayload.get('jobGroup')).toBe('2');
  expect(clearPayload.get('jobId')).toBe('8');
  expect(clearPayload.get('type')).toBe('5');
});
