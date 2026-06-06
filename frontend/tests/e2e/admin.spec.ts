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

  const jobRequest = page.waitForRequest((request) =>
    request.method() === 'POST' &&
    request.url().includes('/api/jobs') &&
    Boolean(request.headers()['x-csrf-token'])
  );
  await page.getByRole('button', { name: /确\s*定|OK/ }).click();
  await jobRequest;
  await expect(page.getByText('e2e job')).toBeVisible();
});
