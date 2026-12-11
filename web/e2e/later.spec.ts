import { expect, test } from '@playwright/test';
import { FIXTURE_URL } from './env';

test('SP: an added link stays put, opens extracted, and saving it again reuses the page', async ({
  page,
}) => {
  const articleUrl = `${FIXTURE_URL}/articles/slow-reading`;
  await page.goto('/later');
  await page
    .getByRole('region', { name: '稍后阅读' })
    .getByRole('button', { name: '更多操作' })
    .click();
  await page.getByRole('menuitem', { name: '新增文章链接' }).click();
  const dialog = page.getByRole('dialog', { name: '新增文章链接' });
  await dialog.getByLabel('文章链接').fill(articleUrl);
  await dialog.getByRole('button', { name: '添加' }).click();

  await expect(page.getByText('文章已添加')).toBeVisible();
  await expect(dialog).toBeHidden();
  await expect(page).toHaveURL(/\/later(\?all)?$/);

  const row = page.getByRole('link', { name: /The Art of Slow Reading/ });
  await row.click();
  const reader = page.getByRole('main');
  await expect(
    reader.getByRole('heading', { level: 1, name: 'The Art of Slow Reading' })
  ).toBeVisible();
  await expect(
    reader.getByText('A small, self-hosted reader keeps the list short')
  ).toBeVisible();

  const tracked = `${articleUrl}?utm_source=newsletter`;
  await page.goto('/later');
  await page
    .getByRole('region', { name: '稍后阅读' })
    .getByRole('button', { name: '更多操作' })
    .click();
  await page.getByRole('menuitem', { name: '新增文章链接' }).click();
  await dialog.getByLabel('文章链接').fill(tracked);
  const urlBeforeSubmit = page.url();
  await dialog.getByRole('button', { name: '添加' }).click();
  await expect(page.getByText('该文章已在稍后阅读中')).toBeVisible();
  await expect(page).toHaveURL(urlBeforeSubmit);
});
