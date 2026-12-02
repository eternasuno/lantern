import { beforeEach, describe, expect, it, vi } from 'vitest';
import { deferResult } from './support/d-state-mocks';
import {
  createStateTestContext,
  feedOrder,
  loadWindowedScope,
  makeFeed,
  makeItem,
  makePage,
  mountLibraryViewport,
  mountTestWindow,
  savedOrder,
  uuid,
  waitForWindow,
} from './support/state-fixture';

const B1 = '019363b8-0000-7000-8000-000000000001';
const B2 = '019363b8-0000-7000-8000-000000000002';
const B3 = '019363b8-0000-7000-8000-000000000003';

const ctx = createStateTestContext();

beforeEach(async () => {
  await ctx.reset();
});

const mockFeedReload = (): void => {
  ctx.queueSidebar({
    feeds: [makeFeed({ id: uuid(1001) }), makeFeed({ id: uuid(1002) })],
    counts: [
      { feedId: uuid(1001), count: 0 },
      { feedId: uuid(1002), count: 1 },
    ],
    saved: 0,
  });
  const readItems = [
    makeItem({ id: uuid(1007), feedId: uuid(1001), read: true }),
  ];
  vi.mocked(ctx.api.feedsApi.itemsOrder).mockResolvedValue(
    feedOrder(readItems, B2)
  );
  vi.mocked(ctx.api.feedItemsApi.byIds).mockResolvedValue({ items: readItems });
};

it('is pessimistic and reloads the active feed scope after confirmation', async () => {
  const { state, solid } = ctx;
  const sidebarRefresh = await import('../src/state/sidebar-refresh');
  const releaseLibrary = mountLibraryViewport(state);
  const stopPolling = sidebarRefresh.mountSidebarRefresh();
  await ctx.queueLoadedLibrary({
    scope: { kind: 'feed', feedId: uuid(1001) },
    items: [makeItem({ id: uuid(1007), feedId: uuid(1001) })],
    feeds: [makeFeed({ id: uuid(1001) }), makeFeed({ id: uuid(1002) })],
    counts: [
      { feedId: uuid(1001), count: 1 },
      { feedId: uuid(1002), count: 1 },
    ],
  });

  const markReq = deferResult(ctx.api.feedsApi.markAllRead);
  const marking = state.markScopeAllRead({
    kind: 'feed',
    feedId: uuid(1001),
  });
  solid.flush();

  expect(ctx.api.feedsApi.markAllRead).toHaveBeenCalledExactlyOnceWith(
    uuid(1001),
    uuid(0)
  );
  expect(state.articleById(uuid(1007))?.read).toBe(false);
  expect(state.feedUnreadCount(uuid(1001))).toBe(1);
  expect(state.feedUnreadCount(uuid(1002))).toBe(1);
  expect(state.isMarkingScope({ kind: 'feed', feedId: uuid(1001) })).toBe(true);

  mockFeedReload();
  markReq.resolve();
  await marking;
  await vi.waitFor(() => expect(state.feedUnreadCount(uuid(1001))).toBe(0));
  solid.flush();

  await vi.waitFor(() =>
    expect(state.articleById(uuid(1007))?.read).toBe(true)
  );
  expect(state.feedUnreadCount(uuid(1002))).toBe(1);
  expect(state.isMarkingScope({ kind: 'feed', feedId: uuid(1001) })).toBe(
    false
  );
  stopPolling();
  releaseLibrary();
});

const mockReadSavedPages = (
  items: ReadonlyArray<ReturnType<typeof makePage>>
): void => {
  const { savedPagesApi } = ctx.api;
  const readItems = items.map((item) => ({ ...item, read: true }));
  vi.mocked(savedPagesApi.order).mockResolvedValue(savedOrder(readItems, B2));
  vi.mocked(savedPagesApi.byIds).mockResolvedValue({ items: readItems });
};

describe('saved mark-all', () => {
  it('reloads saved pages and refreshes count only after server confirmation', async () => {
    const { state, solid } = ctx;
    const sidebarRefresh = await import('../src/state/sidebar-refresh');
    const releaseLibrary = state.trackLibraryMount();
    const unmountWindow = mountTestWindow(state);
    const stopPolling = sidebarRefresh.mountSidebarRefresh();
    const items = [makePage({ id: uuid(1018) })];
    vi.mocked(ctx.api.savedPagesApi.order).mockResolvedValueOnce(
      savedOrder(items, B1)
    );
    vi.mocked(ctx.api.savedPagesApi.byIds).mockResolvedValueOnce({ items });
    await loadWindowedScope(state, { kind: 'later' }, false);
    ctx.queueSidebar({ saved: 1 });
    await state.refreshSidebar();
    solid.flush();

    const markReq = deferResult(ctx.api.savedPagesApi.markAllRead);
    const marking = state.markScopeAllRead();
    solid.flush();

    expect(ctx.api.savedPagesApi.markAllRead).toHaveBeenCalledExactlyOnceWith(
      B1
    );
    expect(state.savedUnreadCount()).toBe(1);
    expect(state.articleById(state.rowIds()[0])?.read).toBe(false);

    mockReadSavedPages(items);
    ctx.queueSidebar({ saved: 0 });
    markReq.resolve();
    await marking;
    await waitForWindow(state);
    await vi.waitFor(() => expect(state.savedUnreadCount()).toBe(0));
    solid.flush();
    stopPolling();
    unmountWindow();
    releaseLibrary();

    expect(state.savedUnreadCount()).toBe(0);
    await vi.waitFor(() =>
      expect(state.articleById(state.rowIds()[0])?.read).toBe(true)
    );
  });
});

describe('mark-all failure', () => {
  it('toasts and leaves rows, counts, and list unchanged on server failure', async () => {
    const { state, solid, ui, i18n } = ctx;
    await ctx.queueLoadedLibrary({
      scope: { kind: 'all' },
      items: [makeItem({ id: uuid(1007), feedId: uuid(1001) })],
      feeds: [makeFeed({ id: uuid(1001) })],
      counts: [{ feedId: uuid(1001), count: 1 }],
    });

    vi.mocked(ctx.api.feedItemsApi.markAllRead).mockRejectedValueOnce(
      new ctx.api.ApiError('FeedItemRepositoryError', 500)
    );
    await state.markScopeAllRead({ kind: 'all' });
    solid.flush();

    expect(ctx.api.feedItemsApi.markAllRead).toHaveBeenCalledExactlyOnceWith(
      uuid(0)
    );
    expect(ctx.api.feedItemsApi.order).toHaveBeenCalledTimes(1);
    expect(ctx.api.feedItemsApi.byIds).toHaveBeenCalledTimes(1);
    expect(ctx.api.feedsApi.unreadCounts).toHaveBeenCalledTimes(1);
    expect(state.articleById(state.rowIds()[0])?.read).toBe(false);
    expect(state.feedUnreadCount(uuid(1001))).toBe(1);
    expect(state.isMarkingScope({ kind: 'all' })).toBe(false);
    expect(ui.currentToast()?.message).toBe(
      i18n.translateErrorCode('FeedItemRepositoryError')
    );
  });
});

describe('stale scope rollback guard', () => {
  it('does not roll back read state after a newer scope has loaded', async () => {
    const { state, solid, ui } = ctx;
    await ctx.queueLoadedLibrary({
      scope: { kind: 'later' },
      items: [makePage({ id: uuid(1018) })],
    });

    const failure = deferResult(ctx.api.savedPagesApi.setRead);
    state.markReadAbove();
    solid.flush();

    const items = [makeItem({ id: uuid(1007), feedId: uuid(1001) })];
    vi.mocked(ctx.api.feedItemsApi.order).mockResolvedValueOnce(
      feedOrder(items, B1)
    );
    vi.mocked(ctx.api.feedItemsApi.byIds).mockResolvedValueOnce({ items });
    await loadWindowedScope(state, { kind: 'all' }, false);
    solid.flush();

    ctx.queueSidebar({ saved: 1 });
    failure.reject(new ctx.api.ApiError('SavedPageRepositoryError', 500));
    await vi.waitFor(() => expect(ui.currentToast()).not.toBeNull());
    solid.flush();

    expect(state.rowIds()).toEqual([uuid(1007)]);
    expect(state.articleById(state.rowIds()[0])?.read).toBe(false);
    expect(ui.currentToast()?.variant).toBe('error');
  });
});

describe('bulk vs newer toggle: failure', () => {
  it('does not let a failed bulk request overwrite a newer toggle on a row', async () => {
    const { state, solid } = ctx;
    await ctx.queueLoadedLibrary({
      scope: { kind: 'later' },
      items: [makePage({ id: uuid(1018) }), makePage({ id: uuid(1019) })],
      feeds: [],
      saved: 2,
    });
    const bulkReq = deferResult(ctx.api.savedPagesApi.markIdsRead);

    state.markReadAbove();
    solid.flush();
    const toggling = state.toggleArticleRead(uuid(1018), false);
    solid.flush();
    expect(state.articleById(uuid(1018))?.read).toBe(false);

    bulkReq.reject(new ctx.api.ApiError('SavedPageRepositoryError', 500));
    await expect(toggling).resolves.toBe(true);
    solid.flush();

    expect(state.rowIds().map((id) => state.articleById(id)?.read)).toEqual([
      false,
      false,
    ]);
    expect(state.savedUnreadCount()).toBe(2);
    expect(ctx.api.savedPagesApi.markIdsRead).toHaveBeenCalledExactlyOnceWith([
      uuid(1018),
      uuid(1019),
    ]);
    expect(ctx.api.savedPagesApi.setRead).not.toHaveBeenCalled();
    expect(ctx.api.savedPagesApi.order).toHaveBeenCalledTimes(1);
    expect(ctx.api.savedPagesApi.byIds).toHaveBeenCalledTimes(1);
    expect(ctx.api.savedPagesApi.unreadCount).toHaveBeenCalledTimes(1);
  });
});

describe('bulk vs newer toggle: success', () => {
  it('sends a toggle made during markScopeAllRead after the barrier succeeds', async () => {
    const { state, solid } = ctx;
    const releaseLibrary = mountLibraryViewport(state);
    ctx.queueSidebar({ saved: 2 });
    await state.refreshSidebar();
    const items = [makePage({ id: B1 }), makePage({ id: B3 })];
    const { savedPagesApi } = ctx.api;
    vi.mocked(savedPagesApi.order).mockResolvedValueOnce(savedOrder(items, B2));
    vi.mocked(savedPagesApi.byIds).mockResolvedValueOnce({ items });
    await loadWindowedScope(state, { kind: 'later' }, false);
    solid.flush();
    const bulk = deferResult(savedPagesApi.markAllRead);
    const toggle = deferResult(savedPagesApi.setRead);
    mockReadSavedPages(items);
    ctx.queueSidebar({ saved: 1 });

    const marking = state.markScopeAllRead({ kind: 'later' });
    solid.flush();
    expect(state.savedUnreadCount()).toBe(2);
    expect(state.rowIds().map((id) => state.articleById(id)?.read)).toEqual([
      false,
      false,
    ]);

    const markUnread = state.toggleArticleRead(B1, false);
    solid.flush();
    expect(state.savedUnreadCount()).toBe(2);

    expect(savedPagesApi.setRead).not.toHaveBeenCalled();
    bulk.resolve();
    await vi.waitFor(() =>
      expect(savedPagesApi.setRead).toHaveBeenCalledExactlyOnceWith(B1, false)
    );
    await marking;

    toggle.resolve();
    await expect(markUnread).resolves.toBe(true);
    solid.flush();

    await waitForWindow(state);
    expect(state.rowIds().map((id) => state.articleById(id)?.read)).toEqual([
      false,
      true,
    ]);
    releaseLibrary();
  });
});
