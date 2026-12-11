import { expect, test } from '@playwright/test';
import { APP_URL, FIXTURE_URL } from './env';

test('EX-SAVE-1 / EX-TOKEN-3: a generated token saves a link until revoked', async ({
  page,
  playwright,
}) => {
  await page.goto('/settings');
  const apiSettings = page.getByRole('button', { name: 'API', exact: true });
  await apiSettings.click();
  await page.getByRole('button', { name: '生成 Token' }).click();
  await page.getByLabel('名称').fill('e2e 脚本');
  await page.getByRole('button', { name: '生成', exact: true }).click();

  const tokenField = page.getByLabel('Token', { exact: true });
  await expect(tokenField).toHaveValue(/^lt_[A-Za-z0-9_-]{43}$/);
  const secret = await tokenField.inputValue();
  await page.getByRole('button', { name: '完成' }).click();
  const revoke = page.getByRole('button', { name: '撤销 Token「e2e 脚本」' });
  await expect(revoke).toBeVisible();

  const listed = await page.request.get('/api/settings/tokens');
  expect(listed.ok()).toBe(true);
  expect(await listed.text()).not.toContain(secret);

  const endpoint = new URL('saved-pages', `${APP_URL}/external/api/`).href;
  const options = {
    headers: { Authorization: `Bearer ${secret}` },
    data: { url: `${FIXTURE_URL}/articles/external-api` },
  };
  const api = await playwright.request.newContext();
  try {
    const saved = await api.post(endpoint, options);
    expect(saved.status()).toBe(201);

    await page.goto('/later');
    await expect(
      page.getByRole('link', { name: /Saved Through The External API/ })
    ).toBeVisible();

    await page.goto('/settings');
    await apiSettings.click();
    page.once('dialog', (dialog) => dialog.accept());
    await revoke.click();
    await expect(page.getByText('Token 已撤销')).toBeVisible();

    const rejected = await api.post(endpoint, options);
    expect(rejected.status()).toBe(401);
    expect(await rejected.json()).toEqual({ error: 'Unauthorized' });
  } finally {
    await api.dispose();
  }
});
