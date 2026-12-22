import { expect, test } from '@playwright/test';
import { APP_URL, FIXTURE_URL } from './env';
import { seedFeed } from './helpers';

const headers = { Origin: APP_URL };

test('FD-TITLE-1: a feed can be renamed from its sidebar menu', async ({
  page,
}) => {
  const response = await seedFeed(page.request, {
    url: `${FIXTURE_URL}/feeds/gesture-notes.xml?rename`,
    title: 'Before',
  });
  const { item } = await response.json();
  await page.goto(`/feed/${item.id}?all`);
  const sidebar = page.getByRole('complementary', { name: 'Lantern' });
  const row = sidebar.getByRole('button', { name: 'Before' });
  await row.hover();
  await row
    .locator('xpath=..')
    .getByRole('button', { name: '更多操作' })
    .click();
  await page.getByRole('menuitem', { name: '重命名' }).click();
  const dialog = page.getByRole('dialog', { name: '重命名订阅源' });
  await expect(dialog.getByLabel('标题')).toHaveValue('Before');
  await dialog.getByLabel('标题').fill('My Feed');
  await dialog.getByRole('button', { name: '保存' }).click();
  await expect(page.getByText('标题已修改')).toBeVisible();
  await expect(sidebar.getByRole('button', { name: 'My Feed' })).toBeVisible();
  await expect(page.getByRole('region', { name: 'My Feed' })).toBeVisible();
});

test('SP-TITLE-1: a saved page can be renamed from the reader', async ({
  page,
}) => {
  const saved = await page.request.post('/api/saved-pages', {
    data: { url: `${FIXTURE_URL}/articles/slow-reading?rename` },
    headers,
  });
  const { item } = await saved.json();
  await page.goto(`/later/${item.id}?all`);
  const reader = page.getByRole('main');
  await reader.getByRole('button', { name: '更多操作' }).click();
  await page.getByRole('menuitem', { name: '重命名' }).click();
  const dialog = page.getByRole('dialog', { name: '重命名文章' });
  await dialog.getByLabel('标题').fill('My Article');
  await dialog.getByRole('button', { name: '保存' }).click();
  await expect(
    reader.getByRole('heading', { level: 1, name: 'My Article' })
  ).toBeVisible();
  await expect(
    page
      .getByRole('region', { name: '稍后阅读' })
      .getByRole('link', { name: /My Article/ })
  ).toBeVisible();
});
