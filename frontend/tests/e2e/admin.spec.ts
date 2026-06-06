import { test, expect } from '@playwright/test';

test('admin can login and create executor and job through UI', async ({ page }) => {
  await page.goto('/login');
  await expect(page.getByRole('button', { name: /登\s*录/ })).toBeVisible();

  await page.getByLabel('用户名').fill('admin');
  await page.getByLabel('密码').fill('admin123');
  await page.getByRole('button', { name: /登\s*录/ }).click();
  await expect(page.getByRole('heading', { name: '运行概览' })).toBeVisible();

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
});
