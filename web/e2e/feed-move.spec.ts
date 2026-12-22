import { expect, test } from '@playwright/test';
import { APP_URL, FIXTURE_URL } from './env';
import { seedFeed } from './helpers';

test('FD-MOVE-1: moving a feed from the drawer updates its row at once and keeps the drawer open', async ({
  page,
}) => {
  await seedFeed(page.request, {
    url: `${FIXTURE_URL}/feeds/movable-missing.xml`,
    title: 'Movable Feed',
  });
  const folder = await page.request.post('/api/folders', {
    data: { name: 'Move Target' },
    headers: { Origin: APP_URL },
  });
  expect(folder.ok()).toBe(true);

  await page.setViewportSize({ width: 390, height: 800 });
  await page.goto('/all');
  await page.getByRole('button', { name: '切换导航' }).click();
  const sidebar = page.getByRole('complementary', { name: 'Lantern' });
  const feed = sidebar.getByRole('button', { name: 'Movable Feed' });
  const row = feed.locator('xpath=..');
  const listId = await sidebar
    .getByRole('button', { name: '收起 Move Target' })
    .getAttribute('aria-controls');
  const inFolder = page
    .locator(`[id="${listId}"]`)
    .getByRole('button', { name: 'Movable Feed' });
  await expect(inFolder).toHaveCount(0);

  await row.hover();
  await row.getByRole('button', { name: '更多操作' }).click();
  await page.getByRole('menuitem', { name: '移动到' }).click();
  await page.getByRole('menuitemcheckbox', { name: 'Move Target' }).click();

  await expect(inFolder).toHaveCount(1);
  await expect(page.getByRole('menu')).toHaveCount(0);
  await expect(page.getByText('已移动', { exact: true })).toBeVisible();
  await expect(feed).toBeInViewport();
});
