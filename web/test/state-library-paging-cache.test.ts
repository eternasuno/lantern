import { beforeEach, expect, it, vi } from 'vitest';
import { deferResult } from './support/d-state-mocks';
import { queueFeedBatches } from './support/library-api-mocks';
import {
  createStateTestContext,
  feedOrder,
  makeFeed,
  makeItem,
  uuid,
} from './support/state-fixture';

const ctx = createStateTestContext();

const boundary = uuid(2000);

beforeEach(ctx.reset);

const expectCachedPrefix = (
  items: ReadonlyArray<ReturnType<typeof makeItem>>
): void => {
  const cachedIds = items
    .slice(0, 10)
    .filter(({ id }) => ctx.state.articleById(id) !== null);
  expect(cachedIds.map(({ id }) => id)).toEqual(
    items.slice(0, 3).map(({ id }) => id)
  );
};

it('evicts the farthest records and preserves the reader, pending read, and moving feed pins', async () => {
  const { state } = ctx;
  const movingFeed = makeFeed({ id: uuid(2001) });
  const feed = makeFeed({ id: uuid(2002) });
  const items = Array.from({ length: 1010 }, (_, index) =>
    makeItem({
      id: uuid(index + 1),
      feedId: index === 0 ? movingFeed.id : feed.id,
    })
  );
  vi.mocked(ctx.api.feedItemsApi.order).mockResolvedValueOnce(
    feedOrder(items, boundary)
  );
  await state.loadScopeFirstPage({ kind: 'all' }, false);
  vi.mocked(ctx.api.feedItemsApi.byIds).mockResolvedValueOnce({
    items: items.slice(0, 24),
  });
  state.requestWindow({ start: 0, end: 3 });
  await vi.waitFor(() =>
    expect(state.articleById(items[23].id)).not.toBeNull()
  );
  state.retainReaderArticle(items[1].id);
  const read = deferResult(ctx.api.feedItemsApi.setRead);
  const reading = state.toggleArticleRead(items[2].id, true);
  const move = deferResult(ctx.api.feedsApi.moveToFolder);
  const moving = state.moveFeedToFolder(movingFeed, 'destination');
  queueFeedBatches(ctx.api.feedItemsApi.byIds, items.slice(24));
  state.requestWindow({ start: 44, end: 1009 });
  await vi.waitFor(() =>
    expect(state.articleById(items[1009].id)).not.toBeNull()
  );
  expect(items.filter(({ id }) => state.articleById(id) !== null)).toHaveLength(
    1003
  );
  expectCachedPrefix(items);
  expect(state.articleById(items[10].id)).not.toBeNull();
  expect(state.rowIds()).toHaveLength(1010);

  move.resolve(undefined);
  read.resolve(undefined);
  await Promise.all([moving, reading]);
  ctx.solid.flush();
  expect(state.articleById(items[0].id)).toBeNull();
  expect(state.articleById(items[1].id)).not.toBeNull();
});

it('trims the cache when an older GET releases a settled read pin', async () => {
  const { state } = ctx;
  const { hasActiveEntry } = await import('../src/state/read-sync-state');
  const { queueIdle } = await import('../src/state/read-sync');
  const items = Array.from({ length: 1001 }, (_, index) =>
    makeItem({ id: uuid(index + 1), feedId: uuid(2001) })
  );
  const first = items[0].id;
  const last = items[1000].id;
  vi.mocked(ctx.api.feedItemsApi.order).mockResolvedValueOnce(
    feedOrder(items, boundary)
  );
  await state.loadScopeFirstPage({ kind: 'all' }, false);
  queueFeedBatches(ctx.api.feedItemsApi.byIds, items.slice(0, 1000));
  state.requestWindow({ start: 0, end: 979 });
  await vi.waitFor(() =>
    expect(state.articleById(items[999].id)).not.toBeNull()
  );

  const get = deferResult(ctx.api.feedItemsApi.byIds);
  state.requestWindow({ start: 1000, end: 1000 });
  expect(ctx.api.feedItemsApi.byIds).toHaveBeenNthCalledWith(
    6,
    [last],
    expect.anything()
  );
  vi.mocked(ctx.api.feedItemsApi.setRead).mockResolvedValueOnce(undefined);
  expect(await state.toggleArticleRead(first, true)).toBe(true);
  await vi.waitFor(() => expect(queueIdle()).toBe(true));
  expect(hasActiveEntry(first)).toBe(true);

  get.resolve({ items: [items[1000]] });
  await vi.waitFor(() => expect(hasActiveEntry(first)).toBe(false));
  expect(state.articleById(last)).not.toBeNull();
  expect(items.filter(({ id }) => state.articleById(id) !== null)).toHaveLength(
    1000
  );
});
