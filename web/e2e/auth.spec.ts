import { expect, test } from '@playwright/test';
import { APP_PASSWORD, APP_URL } from './env';

test.use({ storageState: { cookies: [], origins: [] } });

test('AC-AUTH-4: signing in returns to the requested page', async ({
  page,
}) => {
  await page.goto('/later');
  await expect(page).toHaveURL(`${APP_URL}/login?next=%2Flater`);

  const password = page.getByLabel('密码');
  const submit = page.getByRole('button', { name: '登录' });
  await password.fill('wrong-password');
  await submit.click();
  await expect(page.getByText('密码不正确')).toBeVisible();
  await expect(page).toHaveURL(`${APP_URL}/login?next=%2Flater`);

  await password.fill(APP_PASSWORD);
  await submit.click();
  await expect(page).toHaveURL(`${APP_URL}/later`);
});
