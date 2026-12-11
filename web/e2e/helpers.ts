import { type APIRequestContext, expect } from '@playwright/test';
import { APP_URL } from './env';

export const seedFeed = async (
  request: APIRequestContext,
  data: { url: string; title?: string }
) => {
  const response = await request.post('/api/feeds', {
    data,
    headers: { Origin: APP_URL },
  });
  expect(response.status()).toBe(201);

  return response;
};
