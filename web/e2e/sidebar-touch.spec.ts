import { expect, type Page, test } from '@playwright/test';

const scopeMenu = (page: Page) =>
  page
    .getByRole('complementary', { name: 'Lantern' })
    .getByRole('button', { name: '全部订阅', exact: true })
    .locator('xpath=..')
    .getByRole('button', { name: '更多操作' });

test.describe('fine pointer', () => {
  test('a sidebar row hides its ⋯ menu until hovered', async ({ page }) => {
    await page.goto('/all');
    const menu = scopeMenu(page);
    await expect(menu.locator('xpath=../..')).toHaveCSS('opacity', '0');
    await menu.hover();
    await expect(menu.locator('xpath=../..')).toHaveCSS('opacity', '1');
  });
});

test.describe('touch', () => {
  test.use({ hasTouch: true });

  test('a sidebar row always shows its ⋯ menu', async ({ page }) => {
    await page.goto('/all');
    const menu = scopeMenu(page);
    await expect(menu.locator('xpath=../..')).toHaveCSS('opacity', '1');
    await menu.tap();
    await expect(
      page.getByRole('menuitem', { name: '全部标记为已读' })
    ).toBeVisible();
  });
});
