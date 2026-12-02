import { beforeEach, expect, it, vi } from 'vitest';
import { deferResult } from './support/d-state-mocks';
import { queueFeedBatches } from './support/library-api-mocks';
import {
  createStateTestContext,
  feedOrder,
  makeItem,
  makePage,
  savedOrder,
  uuid,
} from './support/state-fixture';

const ctx = createStateTestContext();
const pages = Array.from({ length: 450 }, (_, index) =>
  makePage({ id: uuid(450 - index) })
);
const ids = pages.map(({ id }) => id);
const boundary = uuid(2000);

beforeEach(ctx.reset);

const loadLater = async (): Promise<void> => {
  vi.mocked(ctx.api.savedPagesApi.order).mockResolvedValueOnce(
    savedOrder(pages, boundary)
  );
  await ctx.state.loadScopeFirstPage({ kind: 'later' }, true);
};

it('services an uncached window requested synchronously after a cached window', async () => {
  const { state } = ctx;
  await loadLater();
  vi.mocked(ctx.api.savedPagesApi.byIds).mockResolvedValueOnce({
    items: pages.slice(0, 21),
  });
  state.requestWindow({ start: 0, end: 0 });
  await vi.waitFor(() => expect(state.articleById(ids[0])).not.toBeNull());

  vi.mocked(ctx.api.savedPagesApi.byIds).mockResolvedValueOnce({
    items: pages.slice(429),
  });
  state.requestWindow({ start: 0, end: 0 });
  state.requestWindow({ start: 449, end: 449 });

  await vi.waitFor(() =>
    expect(ctx.api.savedPagesApi.byIds).toHaveBeenCalledTimes(2)
  );
  expect(ctx.api.savedPagesApi.byIds).toHaveBeenNthCalledWith(
    2,
    ids.slice(429),
    expect.anything()
  );
  await vi.waitFor(() => expect(state.articleById(ids[449])).not.toBeNull());
  expect(ctx.api.savedPagesApi.byIds).toHaveBeenCalledTimes(2);
});

it('clears a window error when scrolling back to a fully cached range', async () => {
  const { state } = ctx;
  await loadLater();
  vi.mocked(ctx.api.savedPagesApi.byIds).mockResolvedValueOnce({
    items: pages.slice(0, 21),
  });
  state.requestWindow({ start: 0, end: 0 });
  await vi.waitFor(() => expect(state.articleById(ids[0])).not.toBeNull());

  vi.mocked(ctx.api.savedPagesApi.byIds).mockRejectedValueOnce(
    new ctx.api.ApiError('SavedPageRepositoryError', 500)
  );
  state.requestWindow({ start: 449, end: 449 });
  await vi.waitFor(() =>
    expect(state.windowError()).toBe('SavedPageRepositoryError')
  );

  state.requestWindow({ start: 0, end: 0 });
  await vi.waitFor(() => expect(state.windowError()).toBeNull());
  expect(ctx.api.savedPagesApi.byIds).toHaveBeenCalledTimes(2);
});

const loadThousandRecords = async (
  items: Array<ReturnType<typeof makeItem>>
) => {
  const { state } = ctx;
  vi.mocked(ctx.api.feedItemsApi.order).mockResolvedValueOnce(
    feedOrder(items, boundary)
  );
  await state.loadScopeFirstPage({ kind: 'all' }, false);
  queueFeedBatches(ctx.api.feedItemsApi.byIds, items.slice(0, 1000));

  state.requestWindow({ start: 0, end: 979 });
  await vi.waitFor(() =>
    expect(state.articleById(items[999].id)).not.toBeNull()
  );
};

it('evicts an idle unknown off-window record and drops its entry after an older GET releases', async () => {
  const { state } = ctx;
  const { entries } = await import('../src/state/read-sync-state');
  const { queueIdle } = await import('../src/state/read-sync');
  const items = Array.from({ length: 1001 }, (_, index) =>
    makeItem({ id: uuid(index + 1), feedId: uuid(2001) })
  );
  const first = items[0].id;
  const last = items[1000].id;
  await loadThousandRecords(items);

  const older = deferResult(ctx.api.feedItemsApi.byIds);
  state.requestWindow({ start: 1000, end: 1000 });
  expect(ctx.api.feedItemsApi.byIds).toHaveBeenNthCalledWith(
    6,
    [last],
    expect.anything()
  );
  vi.mocked(ctx.api.feedItemsApi.setRead).mockRejectedValueOnce(
    new ctx.api.ApiError('NetworkError', 0)
  );
  const recovery = deferResult(ctx.api.feedItemsApi.byIds);
  await expect(state.toggleArticleRead(first, true)).resolves.toBe(false);
  await vi.waitFor(() => expect(queueIdle()).toBe(true));
  expect(entries.get(first)).toHaveProperty('confirmed', undefined);
  expect(state.articleById(first)).not.toBeNull();

  older.resolve({ items: [items[1000]] });
  await vi.waitFor(() =>
    expect(ctx.api.feedItemsApi.byIds).toHaveBeenCalledTimes(7)
  );
  expect(ctx.api.feedItemsApi.byIds).toHaveBeenNthCalledWith(
    7,
    items.slice(980).map(({ id }) => id),
    expect.anything()
  );
  expect(state.articleById(first)).toBeNull();
  expect(entries.has(first)).toBe(false);
  expect(state.rowIds()).toContain(first);
  recovery.resolve({ items: items.slice(980) });
  await state.retryLoad();
});

it('retries only missing window IDs and keeps cached records fresh', async () => {
  const { state } = ctx;
  await loadLater();
  vi.mocked(ctx.api.savedPagesApi.byIds).mockResolvedValueOnce({
    items: pages.slice(0, 21),
  });
  state.requestWindow({ start: 0, end: 0 });
  await vi.waitFor(() => expect(state.articleById(ids[0])).not.toBeNull());

  vi.mocked(ctx.api.savedPagesApi.byIds).mockResolvedValueOnce({
    items: pages.slice(429),
  });
  state.requestWindow({ start: 449, end: 449 });
  await vi.waitFor(() => expect(state.articleById(ids[449])).not.toBeNull());

  vi.mocked(ctx.api.savedPagesApi.byIds).mockRejectedValueOnce(
    new ctx.api.ApiError('SavedPageRepositoryError', 500)
  );
  state.requestWindow({ start: 0, end: 1 });
  await vi.waitFor(() =>
    expect(state.windowError()).toBe('SavedPageRepositoryError')
  );
  expect(ctx.api.savedPagesApi.byIds).toHaveBeenNthCalledWith(
    3,
    ids.slice(21, 22),
    expect.anything()
  );

  vi.mocked(ctx.api.savedPagesApi.byIds).mockResolvedValueOnce({
    items: pages.slice(0, 22),
  });
  await state.retryLoad();
  expect(ctx.api.savedPagesApi.byIds).toHaveBeenNthCalledWith(
    4,
    ids.slice(21, 22),
    expect.anything()
  );
  expect(state.articleById(ids[21])).not.toBeNull();
  expect(state.windowError()).toBeNull();

  state.requestWindow({ start: 449, end: 449 });
  expect(ctx.api.savedPagesApi.byIds).toHaveBeenCalledTimes(4);
});
