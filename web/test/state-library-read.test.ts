import { beforeEach, describe, expect, it, vi } from 'vitest';
import { deferResult } from './support/d-state-mocks';
import {
  createStateTestContext,
  feedOrder,
  loadWindowedScope,
  makeFeed,
  makeItem,
  makePage,
  requireArticle,
  savedOrder,
  uuid,
} from './support/state-fixture';

const B = '019363b8-0000-7000-8000-000000000001';

const ctx = createStateTestContext();

beforeEach(async () => {
  await ctx.reset();
});

describe('optimistic read toggle', () => {
  it('marks a row read optimistically and keeps it under the unread filter', async () => {
    const { state, solid } = ctx;
    const items = [makePage({ id: uuid(1018) })];
    vi.mocked(ctx.api.savedPagesApi.order).mockResolvedValueOnce(
      savedOrder(items, B)
    );
    vi.mocked(ctx.api.savedPagesApi.byIds).mockResolvedValueOnce({ items });
    await loadWindowedScope(state, { kind: 'later' }, true);
    ctx.queueSidebar({ saved: 1 });
    await state.refreshSidebar();
    solid.flush();

    vi.mocked(ctx.api.savedPagesApi.setRead).mockResolvedValueOnce(undefined);
    await expect(state.toggleArticleRead(uuid(1018), true)).resolves.toBe(true);
    solid.flush();

    expect(state.rowIds()).toHaveLength(1);
    expect(state.articleById(state.rowIds()[0])?.read).toBe(true);
    expect(state.savedUnreadCount()).toBe(0);
    expect(ctx.api.savedPagesApi.setRead).toHaveBeenCalledExactlyOnceWith(
      uuid(1018),
      true
    );
  });
});

describe('feed item read toggle', () => {
  it('marks a feed item read through the feed-items endpoint', async () => {
    const { state, solid } = ctx;
    await ctx.queueLoadedLibrary({
      scope: { kind: 'all' },
      items: [makeItem({ id: uuid(1007), feedId: uuid(1001) })],
      feeds: [makeFeed({ id: uuid(1001) })],
      counts: [{ feedId: uuid(1001), count: 1 }],
    });

    vi.mocked(ctx.api.feedItemsApi.setRead).mockResolvedValueOnce(undefined);
    await expect(state.toggleArticleRead(uuid(1007), true)).resolves.toBe(true);
    solid.flush();

    expect(ctx.api.feedItemsApi.setRead).toHaveBeenCalledExactlyOnceWith(
      uuid(1007),
      true
    );
    expect(state.feedUnreadCount(uuid(1001))).toBe(0);
    expect(state.articleById(state.rowIds()[0])?.read).toBe(true);
  });
});

describe('read no-op', () => {
  it('is a no-op when the read state already matches', async () => {
    const { state } = ctx;
    await ctx.queueLoadedLibrary({
      scope: { kind: 'later' },
      items: [makePage({ id: uuid(1018), read: true })],
    });

    await expect(state.toggleArticleRead(uuid(1018), true)).resolves.toBe(true);
    expect(ctx.api.savedPagesApi.setRead).not.toHaveBeenCalled();
    expect(ctx.api.savedPagesApi.order).toHaveBeenCalledTimes(1);
    expect(ctx.api.savedPagesApi.byIds).toHaveBeenCalledTimes(1);
  });
});

describe('read toggle rollback', () => {
  it('restores the confirmed state and counts of a failed read toggle', async () => {
    const { state, solid, ui, i18n } = ctx;
    const items = [makePage({ id: uuid(1018) })];
    vi.mocked(ctx.api.savedPagesApi.order).mockResolvedValueOnce(
      savedOrder(items, B)
    );
    vi.mocked(ctx.api.savedPagesApi.byIds).mockResolvedValueOnce({ items });
    await loadWindowedScope(state, { kind: 'later' }, false);
    ctx.queueSidebar({ saved: 1 });
    await state.refreshSidebar();
    solid.flush();

    const req = deferResult(ctx.api.savedPagesApi.setRead);
    const toggling = state.toggleArticleRead(uuid(1018), true);
    solid.flush();
    expect(state.articleById(state.rowIds()[0])?.read).toBe(true);
    expect(state.savedUnreadCount()).toBe(0);

    req.reject(new ctx.api.ApiError('SavedPageRepositoryError', 500));
    await expect(toggling).resolves.toBe(false);
    solid.flush();

    expect(ctx.api.savedPagesApi.setRead).toHaveBeenCalledExactlyOnceWith(
      uuid(1018),
      true
    );
    expect(ctx.api.savedPagesApi.byIds).toHaveBeenCalledTimes(1);
    expect(state.articleById(state.rowIds()[0])?.read).toBe(false);
    expect(state.savedUnreadCount()).toBe(1);
    expect(ui.currentToast()?.variant).toBe('error');
    expect(ui.currentToast()?.message).toBe(
      i18n.translateErrorCode('SavedPageRepositoryError')
    );
  });
});

describe('mark read above', () => {
  it('marks every cached unread row through the visible end in one batch', async () => {
    const { state, solid } = ctx;
    await ctx.queueLoadedLibrary({
      scope: { kind: 'all' },
      items: [
        makeItem({ id: uuid(1007), feedId: uuid(1001) }),
        makeItem({ id: uuid(1008), feedId: uuid(1001) }),
        makeItem({ id: uuid(1009), feedId: uuid(1001), read: true }),
      ],
      feeds: [makeFeed({ id: uuid(1001) })],
      counts: [{ feedId: uuid(1001), count: 2 }],
    });

    vi.mocked(ctx.api.feedItemsApi.markIdsRead).mockResolvedValueOnce(
      undefined
    );
    state.markReadAbove();
    solid.flush();
    await vi.waitFor(() =>
      expect(ctx.api.feedItemsApi.markIdsRead).toHaveBeenCalledExactlyOnceWith([
        uuid(1007),
        uuid(1008),
      ])
    );
    expect(
      state.rowIds().every((id) => state.articleById(id)?.read === true)
    ).toBe(true);
    expect(state.feedUnreadCount(uuid(1001))).toBe(0);

    state.markReadAbove();
    expect(ctx.api.feedItemsApi.markIdsRead).toHaveBeenCalledTimes(1);
  });
});

const loadPartiallyCachedFeedList = async (feedId: string) => {
  const { state } = ctx;
  const items = Array.from({ length: 28 }, (_, index) =>
    makeItem({ id: uuid(1100 + index), feedId, read: index === 24 })
  );
  const feeds = [makeFeed({ id: feedId })];
  ctx.queueSidebar({ feeds, counts: [{ feedId, count: 27 }] });
  await state.refreshSidebar();
  vi.mocked(ctx.api.feedItemsApi.order).mockResolvedValueOnce(feedOrder(items));
  await state.loadScopeFirstPage({ kind: 'all' }, false);
  vi.mocked(ctx.api.feedItemsApi.byIds).mockResolvedValueOnce({
    items: items.slice(5),
  });
  state.requestWindow({ start: 25, end: 25 });
  await vi.waitFor(() =>
    expect(requireArticle(state, items[25].id).read).toBe(false)
  );

  return { items, feeds };
};

it('marks cached and uncached IDs through the visible end and reconciles counts after drain', async () => {
  const { state, solid } = ctx;
  const { mountSidebarRefresh } = await import('../src/state/sidebar-refresh');
  const feedId = uuid(1001);
  const { items, feeds } = await loadPartiallyCachedFeedList(feedId);
  state.markReadAbove();
  expect(ctx.api.feedItemsApi.markIdsRead).not.toHaveBeenCalled();
  state.setVisibleRange({ first: 25, last: 25 });
  solid.flush();
  const stopPolling = mountSidebarRefresh();
  const write = deferResult(ctx.api.feedItemsApi.markIdsRead);
  ctx.queueSidebar({ feeds, counts: [{ feedId, count: 2 }] });

  state.markReadAbove();

  const expected = items.slice(0, 26).filter((item) => !item.read);
  expect(ctx.api.feedItemsApi.markIdsRead).toHaveBeenCalledExactlyOnceWith(
    expected.map(({ id }) => id)
  );
  expect(ctx.api.feedsApi.unreadCounts).toHaveBeenCalledTimes(1);
  expect(items.slice(0, 5).map(({ id }) => state.articleById(id))).toEqual(
    Array(5).fill(null)
  );
  expect(
    items.slice(5, 26).every(({ id }) => requireArticle(state, id).read)
  ).toBe(true);
  expect(requireArticle(state, items[26].id).read).toBe(false);
  expect(state.feedUnreadCount(feedId)).toBe(7);

  write.resolve();
  await vi.waitFor(() => expect(state.feedUnreadCount(feedId)).toBe(2));
  expect(ctx.api.feedsApi.list).toHaveBeenCalledTimes(2);
  expect(ctx.api.foldersApi.list).toHaveBeenCalledTimes(2);
  expect(ctx.api.feedsApi.unreadCounts).toHaveBeenCalledTimes(2);
  expect(ctx.api.savedPagesApi.unreadCount).toHaveBeenCalledTimes(2);
  expect(ctx.api.feedItemsApi.byIds).toHaveBeenCalledTimes(1);
  stopPolling();
});

describe('mark read above rollback', () => {
  it('rolls back a failed mark-read-above', async () => {
    const { state, solid, ui } = ctx;
    await ctx.queueLoadedLibrary({
      scope: { kind: 'later' },
      items: [makePage({ id: uuid(1018) })],
      saved: 1,
    });

    vi.mocked(ctx.api.savedPagesApi.setRead).mockRejectedValueOnce(
      new ctx.api.ApiError('SavedPageRepositoryError', 500)
    );
    state.markReadAbove();
    await vi.waitFor(() => expect(ui.currentToast()).not.toBeNull());
    solid.flush();

    expect(state.articleById(state.rowIds()[0])?.read).toBe(false);
    expect(state.savedUnreadCount()).toBe(1);
    expect(ui.currentToast()?.variant).toBe('error');
  });
});
