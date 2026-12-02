import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError, feedsApi, onUnauthorized } from '../src/api';
import { setAuthGenerationReader } from '../src/api/request';
import { jsonResponse } from './support/api-responses';

vi.unmock(import('../src/api/feeds'));

let fetchMock: ReturnType<typeof vi.fn>;

beforeEach(() => {
  fetchMock = vi.fn();
  vi.stubGlobal('fetch', fetchMock);
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe('unauthorized notifications', () => {
  it('ignores a delayed 401 from an obsolete auth generation', async () => {
    let generation = 0;
    setAuthGenerationReader(() => generation);
    const unauthorized = vi.fn();
    const unsubscribe = onUnauthorized(unauthorized);
    const response = Promise.withResolvers<Response>();
    fetchMock.mockReturnValueOnce(response.promise);

    try {
      const staleRequest = feedsApi.list();
      generation += 1;
      response.resolve(jsonResponse({ error: 'Unauthorized' }, 401));
      await expect(staleRequest).rejects.toMatchObject({
        code: 'Unauthorized',
        status: 401,
      });
      expect(unauthorized).not.toHaveBeenCalled();
    } finally {
      unsubscribe();
      setAuthGenerationReader(() => 0);
    }
  });

  it('stops notifying onUnauthorized after unsubscribe', async () => {
    const unauthorized = vi.fn();
    const unsubscribe = onUnauthorized(unauthorized);
    fetchMock.mockResolvedValueOnce(jsonResponse({}, 401));
    await expect(feedsApi.list()).rejects.toBeInstanceOf(ApiError);
    unsubscribe();

    fetchMock.mockResolvedValueOnce(jsonResponse({}, 401));
    await expect(feedsApi.list()).rejects.toMatchObject({
      code: 'Unauthorized',
      status: 401,
    });
    expect(unauthorized).toHaveBeenCalledTimes(1);
  });
});
