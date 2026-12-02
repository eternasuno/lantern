import { expect, type Page, test } from '@playwright/test';
import { FIXTURE_URL } from './env';

const subscribe = async (page: Page, feedUrl: string): Promise<void> => {
  await page.getByRole('button', { name: '新增 RSS 订阅' }).click();
  const dialog = page.getByRole('dialog', { name: '新增 RSS 订阅' });
  await dialog.getByLabel('RSS 地址').fill(feedUrl);
  await dialog.getByRole('button', { name: '预览订阅' }).click();
  await expect(dialog.getByText('Evening Reading')).toBeVisible();
  await dialog.getByRole('button', { name: '确认订阅' }).click();
  await expect(page.getByText('订阅已添加')).toBeVisible();
};

test('a subscribed item can be read, saved, and leaves the unread list', async ({
  page,
}) => {
  await page.goto('/all');
  await subscribe(page, `${FIXTURE_URL}/feeds/lantern-notes.xml`);

  await page
    .getByRole('region', { name: 'Lantern Notes' })
    .getByRole('link', { name: /Evening Reading/ })
    .click();
  const reader = page.getByRole('main');
  await expect(
    reader.getByRole('heading', { level: 1, name: 'Evening Reading' })
  ).toBeVisible();
  await expect(
    reader.getByText('Evening Reading begins with a quiet evening')
  ).toBeVisible();
  await reader.getByRole('button', { name: '保存到稍后阅读' }).click();
  await expect(page.getByText('已保存到稍后阅读')).toBeVisible();

  const sidebar = page.getByRole('complementary', { name: 'Lantern' });
  await sidebar.getByRole('button', { name: '稍后阅读' }).click();
  await expect(
    page
      .getByRole('region', { name: '稍后阅读' })
      .getByRole('link', { name: /Evening Reading/ })
  ).toBeVisible();

  await page.goto('/all');
  const unread = page.getByRole('region', { name: '全部订阅' });
  await expect(
    unread.getByRole('link', { name: /Morning Pages/ })
  ).toBeVisible();
  await expect(
    unread.getByRole('link', { name: /Evening Reading/ })
  ).toHaveCount(0);
});
