import { expect, test } from '@playwright/test';
import { APP_URL, FIXTURE_URL } from './env';
import { seedFeed } from './helpers';

test('FD-MOVE-1: the sidebar move menu stays open and the row moves once it closes', async ({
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

  await page.goto('/all');
  const sidebar = page.getByRole('complementary', { name: 'Lantern' });
  const row = sidebar
    .getByRole('button', { name: 'Movable Feed' })
    .locator('xpath=..');
  const target = sidebar.locator('[id]', {
    has: page.getByRole('button', { name: 'Movable Feed' }),
  });
  await row.hover();
  await row.getByRole('button', { name: '更多操作' }).click();
  await page.getByRole('menuitem', { name: '移动到' }).click();
  const checkbox = page.getByRole('menuitemcheckbox', { name: 'Move Target' });

  await checkbox.click();
  await expect(checkbox).toBeChecked();
  await expect(page.getByText('已移动', { exact: true })).toBeVisible();
  await expect(checkbox).toBeVisible();
  await expect(target).toHaveCount(0);

  await page.keyboard.press('Escape');
  await expect(checkbox).toBeHidden();
  await expect(target).toHaveCount(1);
  await expect(row.getByRole('button', { name: '更多操作' })).toBeFocused();
});
