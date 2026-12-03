import { beforeEach, expect, it, vi } from 'vitest';
import { deferResult } from './support/d-state-mocks';
import { loadLater, mockSidebar } from './support/mark-all-mocks';
import {
  createStateTestContext,
  feedOrder,
  makeFeed,
  makeItem,
  makePage,
  mountTestWindow,
  requireArticle,
  uuid,
  waitForWindow,
} from './support/state-fixture';

const B1 = '019363b8-0000-7000-8000-000000000001';
const B2 = '019363b8-0000-7000-8000-000000000002';
const B_COUNT = '019363b8-0000-7000-8000-000000000099';

const ctx = createStateTestContext();

beforeEach(async () => {
  await ctx.reset();
});

it('waits for earlier toggles and holds later toggles until mark-all finishes', async () => {
  const { state, solid } = ctx;
  await loadLater(ctx, [makePage({ id: B1 }), makePage({ id: B2 })], B2);
  const { setRead, markAllRead } = ctx.api.savedPagesApi;
  mockSidebar(ctx.api, 2);
  await state.refreshSidebar();
  const firstWrite = deferResult(setRead);
  const barrier = deferResult(markAllRead);
  const lastWrite = deferResult(setRead);
  mockSidebar(ctx.api, 1);

  const pPrior = state.toggleArticleRead(requireArticle(state, B1), true);
  const marking = state.markScopeAllRead({ kind: 'later' });
  const pLater = state.toggleArticleRead(requireArticle(state, B2), false);
  solid.flush();

  expect(setRead).toHaveBeenCalledExactlyOnceWith(B1, true);
  expect(markAllRead).not.toHaveBeenCalled();

  firstWrite.resolve();
  await vi.waitFor(() =>
    expect(markAllRead).toHaveBeenCalledExactlyOnceWith(B2)
  );
  expect(setRead).toHaveBeenCalledTimes(1);
  expect(state.savedUnreadCount()).toBe(1);
  expect(state.articleById(B2)?.read).toBe(false);

  barrier.resolve();
  await vi.waitFor(() => expect(setRead).toHaveBeenNthCalledWith(2, B2, false));

  lastWrite.resolve();
  await expect(Promise.all([pPrior, marking, pLater])).resolves.toEqual([
    true,
    undefined,
    true,
  ]);
  expect(setRead).toHaveBeenCalledTimes(2);
  expect(markAllRead).toHaveBeenCalledTimes(1);
  expect(state.rowIds().map((id) => state.articleById(id)?.read)).toEqual([
    true,
    false,
  ]);
});

it('mark-all: enqueues repeat clicks serially and clears pending only after all settle', async () => {
  const { state, solid } = ctx;
  await ctx.queueLoadedLibrary({
    scope: { kind: 'later' },
    items: [makePage({ id: uuid(1018) })],
  });
  const { markAllRead } = ctx.api.savedPagesApi;
  const firstWrite = deferResult(markAllRead);
  const secondWrite = deferResult(markAllRead);
  mockSidebar(ctx.api);

  const first = state.markScopeAllRead({ kind: 'later' });
  const second = state.markScopeAllRead({ kind: 'later' });
  solid.flush();
  expect(state.isMarkingScope({ kind: 'later' })).toBe(true);
  await vi.waitFor(() => expect(markAllRead).toHaveBeenCalledTimes(1));

  firstWrite.resolve();
  await first;
  expect(state.isMarkingScope({ kind: 'later' })).toBe(true);
  await vi.waitFor(() => expect(markAllRead).toHaveBeenCalledTimes(2));

  secondWrite.resolve();
  await second;
  expect(state.isMarkingScope({ kind: 'later' })).toBe(false);
});

it('mark-all: fetches the count endpoint for boundary on first click without publishing to sidebar', async () => {
  const { state, solid } = ctx;
  const { feedItemsApi, feedsApi } = ctx.api;
  vi.mocked(feedsApi.unreadCounts).mockResolvedValueOnce({
    items: [{ feedId: uuid(1001), count: 3 }],
    boundary: B_COUNT,
  });
  const writeSlot = deferResult(feedItemsApi.markAllRead);
  ctx.queueSidebar({ feeds: [makeFeed({ id: uuid(1001) })], counts: [] });

  const marking = state.markScopeAllRead({ kind: 'all' });
  solid.flush();
  // The write stays in flight, so this snapshot is taken after the boundary fetch resolved and
  // before the post-success sidebar refresh that would publish counts.
  await vi.waitFor(() =>
    expect(feedItemsApi.markAllRead).toHaveBeenCalledExactlyOnceWith(B_COUNT)
  );

  expect(feedsApi.unreadCounts).toHaveBeenCalledExactlyOnceWith();
  expect(vi.mocked(feedsApi.unreadCounts)).toHaveBeenCalledBefore(
    vi.mocked(feedItemsApi.markAllRead)
  );
  expect(state.feedCountsBoundary()).toBeNull();
  expect(state.feedUnreadCount(uuid(1001))).toBe(0);

  writeSlot.resolve();
  await marking;
});

it('mark-all: toasts and skips write and reload when the fallback count fetch fails', async () => {
  const { state, solid, ui, i18n } = ctx;
  const { ApiError, savedPagesApi } = ctx.api;
  vi.mocked(savedPagesApi.unreadCount).mockRejectedValueOnce(
    new ApiError('SavedPageRepositoryError', 500)
  );

  await state.markScopeAllRead({ kind: 'later' });
  solid.flush();

  expect(savedPagesApi.markAllRead).not.toHaveBeenCalled();
  expect(savedPagesApi.order).not.toHaveBeenCalled();
  expect(savedPagesApi.unreadCount).toHaveBeenCalledExactlyOnceWith();
  expect(state.isMarkingScope({ kind: 'later' })).toBe(false);
  expect(ui.currentToast()?.message).toBe(
    i18n.translateErrorCode('SavedPageRepositoryError')
  );
});

it('reloads the open /all list from page one when a sidebar mark-all marks one feed', async () => {
  const { state, solid } = ctx;
  const release = state.trackLibraryMount();
  const unmountWindow = mountTestWindow(state);
  await ctx.queueLoadedLibrary({
    scope: { kind: 'all' },
    items: [makeItem({ id: uuid(1007), feedId: uuid(1001) })],
    feeds: [makeFeed({ id: uuid(1001) }), makeFeed({ id: uuid(1002) })],
    counts: [
      { feedId: uuid(1001), count: 1 },
      { feedId: uuid(1002), count: 1 },
    ],
  });
  const { feedItemsApi, feedsApi } = ctx.api;
  const items = [makeItem({ id: uuid(1007), feedId: uuid(1001), read: true })];
  vi.mocked(feedItemsApi.order).mockResolvedValueOnce(feedOrder(items, B2));
  vi.mocked(feedItemsApi.byIds).mockResolvedValueOnce({ items });
  await state.markScopeAllRead({ kind: 'feed', feedId: uuid(1001) });
  solid.flush();

  await waitForWindow(state);
  expect(feedsApi.markAllRead).toHaveBeenCalledExactlyOnceWith(
    uuid(1001),
    uuid(0)
  );
  expect(feedItemsApi.byIds).toHaveBeenCalledTimes(2);
  expect(feedItemsApi.order).toHaveBeenNthCalledWith(2, { unread: false });
  expect(
    vi.mocked(feedItemsApi.order).mock.invocationCallOrder[1]
  ).toBeGreaterThan(
    vi.mocked(feedsApi.markAllRead).mock.invocationCallOrder[0]
  );
  await vi.waitFor(() =>
    expect(state.articleById(state.rowIds()[0])?.read).toBe(true)
  );
  unmountWindow();
  release();
});

it('mark-all: reloads and refreshes without a toast on ambiguous network failure', async () => {
  const { state, solid, ui } = ctx;
  const release = state.trackLibraryMount();
  const unmountWindow = mountTestWindow(state);
  await ctx.queueLoadedLibrary({
    scope: { kind: 'all' },
    items: [makeItem({ id: uuid(1007), feedId: uuid(1001) })],
    feeds: [makeFeed({ id: uuid(1001) })],
    counts: [{ feedId: uuid(1001), count: 1 }],
  });

  const { ApiError, feedItemsApi } = ctx.api;
  vi.mocked(feedItemsApi.markAllRead).mockRejectedValueOnce(
    new ApiError('NetworkError', 0)
  );
  const items = [makeItem({ id: uuid(1007), feedId: uuid(1001), read: true })];
  vi.mocked(feedItemsApi.order).mockResolvedValueOnce(feedOrder(items, B1));
  vi.mocked(feedItemsApi.byIds).mockResolvedValueOnce({ items });

  await state.markScopeAllRead({ kind: 'all' });
  solid.flush();

  await waitForWindow(state);
  expect(feedItemsApi.markAllRead).toHaveBeenCalledExactlyOnceWith(uuid(0));
  expect(feedItemsApi.order).toHaveBeenNthCalledWith(2, { unread: false });
  expect(
    vi.mocked(feedItemsApi.order).mock.invocationCallOrder[1]
  ).toBeGreaterThan(
    vi.mocked(feedItemsApi.markAllRead).mock.invocationCallOrder[0]
  );
  await vi.waitFor(() =>
    expect(state.articleById(state.rowIds()[0])?.read).toBe(true)
  );
  expect(ui.currentToast()).toBeNull();
  unmountWindow();
  release();
});

it('mark-all: does nothing and shows no toast if session clears while pending', async () => {
  const { state, solid, ui } = ctx;
  await ctx.queueLoadedLibrary({
    scope: { kind: 'later' },
    items: [makePage({ id: uuid(1018) })],
  });
  const { ApiError, savedPagesApi } = ctx.api;
  const pendingReq = deferResult(savedPagesApi.markAllRead);
  const marking = state.markScopeAllRead({ kind: 'later' });
  solid.flush();
  expect(state.isMarkingScope({ kind: 'later' })).toBe(true);

  state.markUnauthenticated();
  solid.flush();
  expect(state.isMarkingScope({ kind: 'later' })).toBe(false);

  pendingReq.reject(new ApiError('SavedPageRepositoryError', 500));
  await marking;
  solid.flush();

  expect(savedPagesApi.markAllRead).toHaveBeenCalledTimes(1);
  expect(savedPagesApi.order).toHaveBeenCalledTimes(1);
  expect(savedPagesApi.unreadCount).not.toHaveBeenCalled();
  expect(ui.currentToast()).toBeNull();
});
