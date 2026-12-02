import { beforeEach, expect, it, vi } from 'vitest';
import { deferApiResult } from './support/library-api-mocks';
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

it('publishes all IDs and the boundary immediately, then clamps and chunks the requested window', async () => {
  const { state } = ctx;
  await loadLater();
  expect(state.rowIds()).toEqual(ids);
  expect(state.listBoundary()).toBe(boundary);
  expect(state.snapshotLoading()).toBe(false);
  expect(ctx.api.savedPagesApi.order).toHaveBeenCalledExactlyOnceWith({
    unread: true,
  });
  expect(ctx.api.savedPagesApi.byIds).not.toHaveBeenCalled();
  expect(state.articleById(ids[0])).toBeNull();

  vi.mocked(ctx.api.savedPagesApi.byIds).mockResolvedValueOnce({
    items: pages.slice(0, 200).reverse(),
  });
  vi.mocked(ctx.api.savedPagesApi.byIds).mockResolvedValueOnce({
    items: pages.slice(200, 221),
  });
  state.requestWindow({ start: 0, end: 200 });
  expect(ctx.api.savedPagesApi.byIds).toHaveBeenNthCalledWith(
    1,
    ids.slice(0, 200),
    expect.anything()
  );
  await vi.waitFor(() => expect(state.articleById(ids[220])).not.toBeNull());
  expect(ctx.api.savedPagesApi.byIds).toHaveBeenNthCalledWith(
    2,
    ids.slice(200, 221),
    expect.anything()
  );
  expect(state.articleById(ids[221])).toBeNull();
  expect(state.rowIds()).toEqual(ids);
});

it('services only the latest pending range and clamps right padding at the list end', async () => {
  const { state } = ctx;
  await loadLater();
  const first = deferApiResult(ctx.api.savedPagesApi.byIds);
  state.requestWindow({ start: 30, end: 130 });
  expect(ctx.api.savedPagesApi.byIds).toHaveBeenNthCalledWith(
    1,
    ids.slice(10, 151),
    expect.anything()
  );
  state.requestWindow({ start: 250, end: 300 });
  state.requestWindow({ start: 449, end: 449 });
  expect(ctx.api.savedPagesApi.byIds).toHaveBeenCalledTimes(1);

  vi.mocked(ctx.api.savedPagesApi.byIds).mockResolvedValueOnce({
    items: pages.slice(429),
  });
  first.resolve({ items: pages.slice(10, 151) });
  await vi.waitFor(() => expect(state.articleById(ids[449])).not.toBeNull());
  expect(ctx.api.savedPagesApi.byIds).toHaveBeenNthCalledWith(
    2,
    ids.slice(429),
    expect.anything()
  );
  expect(ctx.api.savedPagesApi.byIds).toHaveBeenCalledTimes(2);
  expect(state.articleById(ids[250])).toBeNull();
});

it('drops omissions, revises the list, and recomputes the window and group start', async () => {
  const { state } = ctx;
  const items = pages
    .slice(0, 22)
    .map(({ id }) => makeItem({ id, feedId: uuid(501) }));
  vi.mocked(ctx.api.feedItemsApi.order).mockResolvedValueOnce(
    feedOrder(items, boundary)
  );
  await state.loadScopeFirstPage({ kind: 'all' }, false);
  expect(state.groupStartIds()).toEqual(new Set([items[0].id]));
  expect(state.feedIdOf(items[0].id)).toBe(uuid(501));
  expect(state.listRevision()).toBe(1);
  vi.mocked(ctx.api.feedItemsApi.byIds).mockResolvedValueOnce({
    items: items.slice(1, 21),
  });
  vi.mocked(ctx.api.feedItemsApi.byIds).mockResolvedValueOnce({
    items: items.slice(21),
  });
  state.requestWindow({ start: 0, end: 0 });
  await vi.waitFor(() =>
    expect(state.articleById(items[21].id)).not.toBeNull()
  );
  expect(state.rowIds()).toEqual(ids.slice(1, 22));
  expect(state.listRevision()).toBe(2);
  expect(state.groupStartIds()).toEqual(new Set([items[1].id]));
  expect(state.feedIdOf(items[0].id)).toBeNull();
});

it('retries window failures without removing skeleton IDs', async () => {
  const { state } = ctx;
  await loadLater();
  vi.mocked(ctx.api.savedPagesApi.byIds).mockRejectedValueOnce(
    new ctx.api.ApiError('SavedPageRepositoryError', 500)
  );
  state.requestWindow({ start: 0, end: 0 });
  await vi.waitFor(() =>
    expect(state.windowError()).toBe('SavedPageRepositoryError')
  );
  expect(state.rowIds()).toEqual(ids);
  expect(state.snapshotError()).toBeNull();
  expect(state.articleById(ids[0])).toBeNull();
  vi.mocked(ctx.api.savedPagesApi.byIds).mockResolvedValueOnce({
    items: pages.slice(0, 21),
  });
  await state.retryLoad();
  const [first, retry] = vi.mocked(ctx.api.savedPagesApi.byIds).mock.calls;
  expect(retry[0]).toEqual(first[0]);
  expect(state.articleById(ids[0])).not.toBeNull();
  expect(state.windowError()).toBeNull();
});

it('retries the order request after a snapshot failure', async () => {
  const { state } = ctx;
  vi.mocked(ctx.api.savedPagesApi.order).mockRejectedValueOnce(
    new ctx.api.ApiError('SavedPageRepositoryError', 500)
  );
  await state.loadScopeFirstPage({ kind: 'later' }, false);
  expect(state.listBoundary()).toBeNull();
  expect(state.snapshotError()).toBe('SavedPageRepositoryError');
  vi.mocked(ctx.api.savedPagesApi.order).mockResolvedValueOnce(
    savedOrder([], boundary)
  );
  await state.retryLoad();
  expect(ctx.api.savedPagesApi.order).toHaveBeenNthCalledWith(1, {
    unread: false,
  });
  expect(ctx.api.savedPagesApi.order).toHaveBeenNthCalledWith(2, {
    unread: false,
  });
  expect(state.listBoundary()).toBe(boundary);
  expect(state.snapshotError()).toBeNull();
});

it('discards stale content and omissions after a generation change', async () => {
  const { state } = ctx;
  await loadLater();
  const byIds = vi.mocked(ctx.api.savedPagesApi.byIds);
  const late = deferApiResult(byIds);
  state.requestWindow({ start: 0, end: 0 });
  expect(byIds).toHaveBeenCalledTimes(1);

  vi.mocked(ctx.api.savedPagesApi.order).mockResolvedValueOnce(
    savedOrder(pages, uuid(2001))
  );
  await state.loadScopeFirstPage({ kind: 'later' }, false);
  vi.mocked(ctx.api.savedPagesApi.byIds).mockResolvedValueOnce({
    items: pages.slice(429),
  });
  state.requestWindow({ start: 449, end: 449 });
  expect(byIds.mock.calls[0]?.[1]?.signal?.aborted).toBe(true);
  expect(byIds).toHaveBeenCalledTimes(1);

  late.resolve({ items: pages.slice(0, 1) });
  await vi.waitFor(() => expect(state.articleById(ids[449])).not.toBeNull());
  expect(state.rowIds()).toEqual(ids);
  expect(state.articleById(ids[0])).toBeNull();
  expect(state.listRevision()).toBe(2);
  expect(state.listBoundary()).toBe(uuid(2001));
});

it('refreshes the current window and refetches stale records when revisiting another window', async () => {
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

  vi.mocked(ctx.api.savedPagesApi.byIds).mockResolvedValueOnce({
    items: pages.slice(429).map((page) => ({ ...page, title: 'Refreshed' })),
  });
  state.refreshWindow();
  expect(ctx.api.savedPagesApi.byIds).toHaveBeenNthCalledWith(
    3,
    ids.slice(429),
    expect.anything()
  );
  await vi.waitFor(() =>
    expect(state.articleById(ids[449])?.title).toBe('Refreshed')
  );
  expect(state.articleById(ids[0])?.title).toBe(pages[0].title);
  vi.mocked(ctx.api.savedPagesApi.byIds).mockResolvedValueOnce({
    items: pages.slice(0, 21),
  });
  state.requestWindow({ start: 0, end: 0 });
  expect(ctx.api.savedPagesApi.byIds).toHaveBeenNthCalledWith(
    4,
    ids.slice(0, 21),
    expect.anything()
  );
});

it('refetches the retained reader record after reloading the same ID', async () => {
  const { state } = ctx;
  const page = pages[0];
  vi.mocked(ctx.api.savedPagesApi.order).mockResolvedValueOnce(
    savedOrder([page], boundary)
  );
  await state.loadScopeFirstPage({ kind: 'later' }, false);
  vi.mocked(ctx.api.savedPagesApi.byIds).mockResolvedValueOnce({
    items: [page],
  });
  state.requestWindow({ start: 0, end: 0 });
  await vi.waitFor(() => expect(state.articleById(page.id)).not.toBeNull());
  state.retainReaderArticle(page.id);

  vi.mocked(ctx.api.savedPagesApi.order).mockResolvedValueOnce(
    savedOrder([page], uuid(2001))
  );
  await state.loadScopeFirstPage({ kind: 'later' }, false);
  expect(state.articleById(page.id)?.content).toBe(page.content);

  vi.mocked(ctx.api.savedPagesApi.byIds).mockResolvedValueOnce({
    items: [{ ...page, content: '<p>Updated content</p>' }],
  });
  state.requestWindow({ start: 0, end: 0 });
  await vi.waitFor(() =>
    expect(state.articleById(page.id)?.content).toBe('<p>Updated content</p>')
  );
  expect(ctx.api.savedPagesApi.byIds).toHaveBeenNthCalledWith(
    2,
    [page.id],
    expect.anything()
  );
});

it('uses uncached snapshot neighbours and tracks the IDs through the visible end', async () => {
  const { state, solid } = ctx;
  await loadLater();
  vi.mocked(ctx.api.savedPagesApi.getById).mockResolvedValueOnce({
    ...pages[1],
    read: true,
  });
  await state.openArticleByRoute({ kind: 'later' }, ids[1]);
  expect(state.articleById(ids[0])).toBeNull();
  expect(state.articleById(ids[2])).toBeNull();
  expect(state.adjacentArticleIds()).toEqual({
    prevId: ids[0],
    nextId: ids[2],
  });
  state.setVisibleRange({ first: 2, last: 3 });
  solid.flush();
  expect(state.idsThroughVisibleEnd()).toEqual(ids.slice(0, 4));
  state.setVisibleRange(null);
  solid.flush();
  expect(state.idsThroughVisibleEnd()).toEqual([]);
  state.removeSavedPageLocal(ids[1]);
  expect(state.adjacentArticleIds()).toEqual({ prevId: null, nextId: null });
});
