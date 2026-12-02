import { expect, test } from '@playwright/test';
import { APP_PASSWORD, APP_URL } from './env';

test.use({ storageState: { cookies: [], origins: [] } });

test('AC-AUTH-4: quick-save sign-in keeps the draft out of ?next', async ({
  page,
}) => {
  const target = 'https://example.com/post?a=1&b=2';
  await page.goto(`/save#url=${encodeURIComponent(target)}`);
  await expect(page).toHaveURL(`${APP_URL}/login?next=%2Fsave`);

  const password = page.getByLabel('密码');
  const submit = page.getByRole('button', { name: '登录' });
  await password.fill('wrong-password');
  await submit.click();
  await expect(page.getByText('密码不正确')).toBeVisible();
  await expect(page).toHaveURL(`${APP_URL}/login?next=%2Fsave`);

  await password.fill(APP_PASSWORD);
  await submit.click();
  await expect(page).toHaveURL(`${APP_URL}/save`);
  await expect(
    page.getByRole('heading', { name: '保存到稍后阅读' })
  ).toBeVisible();
  await expect(page.getByLabel('文章链接')).toHaveValue(target);
});
