import { expect, vi } from 'vitest';
import type { SavedPage } from '../../src/api';
import { queueFeedBatches } from './library-api-mocks';
import {
  type createStateTestContext,
  feedOrder,
  makeFeed,
  makeItem,
  uuid,
} from './state-fixture';

type StateTestContext = ReturnType<typeof createStateTestContext>;

export const loadPages = async (
  ctx: StateTestContext,
  items: Array<SavedPage>
): Promise<void> => {
  await ctx.queueLoadedLibrary({
    scope: { kind: 'later' },
    items,
    feeds: [],
    saved: items.filter((item) => !item.read).length,
  });
};

export const openReadFeedItem = async (
  ctx: StateTestContext
): Promise<void> => {
  const feedId = uuid(1001);
  const item = makeItem({ id: uuid(1007), feedId, read: true });
  const scope = { kind: 'feed', feedId } as const;
  await ctx.queueLoadedLibrary({
    scope,
    items: [item],
    feeds: [makeFeed({ id: feedId })],
  });
  vi.mocked(ctx.api.feedItemsApi.getById).mockResolvedValueOnce({ ...item });
  await ctx.state.openArticleByRoute(scope, item.id);
  ctx.solid.flush();
};

export const loadThousandRecords = async (
  ctx: StateTestContext,
  items: ReadonlyArray<ReturnType<typeof makeItem>>
): Promise<void> => {
  const { state } = ctx;
  vi.mocked(ctx.api.feedItemsApi.order).mockResolvedValueOnce(
    feedOrder(items, uuid(2000))
  );
  await state.loadScopeFirstPage({ kind: 'all' }, false);
  queueFeedBatches(ctx.api.feedItemsApi.byIds, items.slice(0, 1000));

  state.requestWindow({ start: 0, end: 979 });
  await vi.waitFor(() =>
    expect(state.articleById(items[999].id)).not.toBeNull()
  );
};
