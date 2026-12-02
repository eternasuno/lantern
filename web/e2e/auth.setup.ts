import { expect, test as setup } from '@playwright/test';
import { APP_PASSWORD, APP_URL, STORAGE_STATE } from './env';

setup('sign in', async ({ request }) => {
  const response = await request.post('/api/auth/login', {
    data: { password: APP_PASSWORD },
    headers: { Origin: APP_URL },
  });
  expect(response.status()).toBe(204);
  await request.storageState({ path: STORAGE_STATE });
});
