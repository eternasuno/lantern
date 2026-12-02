import { expect, test } from '@playwright/test';
import { APP_URL, FIXTURE_URL } from './env';

test('SP: an added link opens extracted, and saving it again reuses the page', async ({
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
  await expect(page).toHaveURL(/\/later\/[0-9a-f-]{36}(\?all)?$/);
  const pagePath = new URL(page.url()).pathname;
  const reader = page.getByRole('main');
  await expect(
    reader.getByRole('heading', { level: 1, name: 'The Art of Slow Reading' })
  ).toBeVisible();
  await expect(
    reader.getByText('A small, self-hosted reader keeps the list short')
  ).toBeVisible();

  const tracked = `${articleUrl}?utm_source=newsletter`;
  await page.goto(`/save#url=${encodeURIComponent(tracked)}`);
  await page.getByRole('button', { name: '确认保存' }).click();
  await expect(page).toHaveURL(
    (url) => url.origin === APP_URL && url.pathname === pagePath
  );
});
