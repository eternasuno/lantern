import { vi } from 'vitest';
import type { SavedPage } from '../../src/api';
import type { createStateTestContext } from './state-fixture';
import { loadWindowedScope, savedOrder } from './state-fixture';

type StateTestContext = ReturnType<typeof createStateTestContext>;

type Api = StateTestContext['api'];

export const deferApiCall = <Args extends Array<unknown>, Result>(
  call: (...args: Args) => Promise<Result>
) => {
  const response = Promise.withResolvers<Result>();
  vi.mocked(call).mockReturnValueOnce(response.promise);

  return response;
};

export const apiCallCount = (api: Api): number =>
  Object.entries(api)
    .filter(([name]) => name.endsWith('Api'))
    .flatMap(([, methods]) => Object.values(methods))
    .filter(vi.isMockFunction)
    .reduce((count, method) => count + method.mock.calls.length, 0);

export const mockSidebar = (api: Api, saved = 0): void => {
  const boundary = '019363b8-0000-7000-8000-000000000002';
  vi.mocked(api.feedsApi.list).mockResolvedValue([]);
  vi.mocked(api.foldersApi.list).mockResolvedValue([]);
  vi.mocked(api.feedsApi.unreadCounts).mockResolvedValue({
    items: [],
    boundary,
  });
  vi.mocked(api.savedPagesApi.unreadCount).mockResolvedValue({
    count: saved,
    boundary,
  });
};

export const loadLater = async (
  ctx: StateTestContext,
  items: Array<SavedPage>,
  boundary: string
): Promise<void> => {
  vi.mocked(ctx.api.savedPagesApi.order).mockResolvedValueOnce(
    savedOrder(items, boundary)
  );
  if (items.length > 0) {
    vi.mocked(ctx.api.savedPagesApi.byIds).mockResolvedValueOnce({ items });
  }

  await loadWindowedScope(ctx.state, { kind: 'later' }, false);
  ctx.solid.flush();
};
