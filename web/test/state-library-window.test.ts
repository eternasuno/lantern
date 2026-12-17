import { beforeEach, expect, it, vi } from 'vitest';
import { ids, loadLater, pages } from './support/library-paging-fixture';
import { requestOverflowRecord } from './support/library-records';
import {
  createStateTestContext,
  makeItem,
  requireArticle,
  uuid,
} from './support/state-fixture';

const ctx = createStateTestContext();

beforeEach(ctx.reset);

it('services an uncached window requested synchronously after a cached window', async () => {
  const { state } = ctx;
  await loadLater(ctx);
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
  await loadLater(ctx);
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

it('evicts the farthest cached record once an off-window fetch exceeds the cache budget', async () => {
  const { state } = ctx;
  const { items, first, last, pending } = await requestOverflowRecord(ctx);
  expect(state.articleById(first)).not.toBeNull();

  pending.resolve({ items: [items[1000]] });
  await vi.waitFor(() => expect(state.articleById(last)).not.toBeNull());
  expect(state.articleById(first)).toBeNull();
  expect(state.rowIds()).toContain(first);
});

it.each([
  { urlChange: 'same', url: 'https://example.com/original', keepsBody: true },
  {
    urlChange: 'changed',
    url: 'https://example.com/refreshed',
    keepsBody: false,
  },
])(
  'merges a refreshed feed item with the $urlChange URL',
  async ({ url, keepsBody }) => {
    const { state, api } = ctx;
    const item = makeItem({
      id: uuid(1007),
      feedId: uuid(1001),
      url: 'https://example.com/original',
    });
    const extractedContent = '<p>Cached extracted body</p>';
    await ctx.queueLoadedLibrary({
      scope: { kind: 'all' },
      items: [{ ...item, extractedContent }],
    });
    expect(requireArticle(state, item.id)).toMatchObject({ extractedContent });

    const refreshed = { ...item, url, title: 'Refreshed item' };
    vi.mocked(api.feedItemsApi.byIds).mockResolvedValueOnce({
      items: [refreshed],
    });
    state.refreshWindow();
    await vi.waitFor(() =>
      expect(requireArticle(state, item.id)).toMatchObject(refreshed)
    );
    const cached = requireArticle(state, item.id);
    if (cached.kind !== 'feed') throw new Error('Expected a feed item');

    expect(cached.extractedContent).toBe(
      keepsBody ? extractedContent : undefined
    );
  }
);

it('retries only missing window IDs and keeps cached records fresh', async () => {
  const { state } = ctx;
  await loadLater(ctx);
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
  state.retryLoad();
  await vi.waitFor(() => expect(state.articleById(ids[21])).not.toBeNull());
  expect(ctx.api.savedPagesApi.byIds).toHaveBeenNthCalledWith(
    4,
    ids.slice(21, 22),
    expect.anything()
  );
  expect(state.windowError()).toBeNull();

  state.requestWindow({ start: 449, end: 449 });
  expect(ctx.api.savedPagesApi.byIds).toHaveBeenCalledTimes(4);
});
