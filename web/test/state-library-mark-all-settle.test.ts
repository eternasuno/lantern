import { beforeEach, describe, expect, it, vi } from 'vitest';
import {
  apiCallCount,
  deferApiCall,
  loadLater,
  mockSidebar,
} from './support/mark-all-mocks';
import {
  createStateTestContext,
  loadWindowedScope,
  makeFeed,
  makeFolder,
  makeItem,
  makePage,
  mountTestWindow,
  savedOrder,
  uuid,
} from './support/state-fixture';

const B2 = '019363b8-0000-7000-8000-000000000002';
const B1 = '019363b8-0000-7000-8000-000000000001';
const B3 = '019363b8-0000-7000-8000-000000000003';

const laterB1 = {
  ...makePage({ id: B1, read: false }),
  kind: 'later' as const,
};

const ctx = createStateTestContext();

beforeEach(async () => {
  await ctx.reset();
});

describe('mark-all session guard', () => {
  it('sends no read-all when the session ends during the first-click count GET and a new session starts', async () => {
    const { state, solid, ui } = ctx;
    const { savedPagesApi } = ctx.api;
    const countReq = deferApiCall(savedPagesApi.unreadCount);
    const marking = state.markScopeAllRead({ kind: 'later' });
    solid.flush();
    expect(savedPagesApi.unreadCount).toHaveBeenCalledExactlyOnceWith();

    state.markUnauthenticated();
    state.markAuthenticated();
    countReq.resolve({ count: 1, boundary: B2 });
    await marking;
    await new Promise((resolve) => setTimeout(resolve, 0));
    solid.flush();

    expect(apiCallCount(ctx.api)).toBe(1);
    expect(savedPagesApi.markAllRead).not.toHaveBeenCalled();
    expect(ui.currentToast()).toBeNull();
  });
});

describe('mark-all boundary cutoff', () => {
  it('sends a later toggle above the boundary but not one at or below it', async () => {
    const { state, solid } = ctx;
    await loadLater(ctx, [makePage({ id: B1 }), makePage({ id: B3 })], B2);
    const { markAllRead, setRead } = ctx.api.savedPagesApi;
    const barrier = deferApiCall(markAllRead);
    const write = deferApiCall(setRead);
    mockSidebar(ctx.api);

    const marking = state.markScopeAllRead({ kind: 'later' });
    const covered = state.toggleArticleRead(B1, true);
    const above = state.toggleArticleRead(B3, true);
    solid.flush();
    await vi.waitFor(() =>
      expect(markAllRead).toHaveBeenCalledExactlyOnceWith(B2)
    );

    expect(setRead).not.toHaveBeenCalled();
    barrier.resolve();
    await vi.waitFor(() =>
      expect(setRead).toHaveBeenCalledExactlyOnceWith(B3, true)
    );
    write.resolve();

    await expect(Promise.all([covered, above])).resolves.toEqual([true, true]);
    await marking;
    expect(markAllRead).toHaveBeenCalledTimes(1);
    expect(setRead).toHaveBeenCalledTimes(1);
  });
});

describe('mark-all ambiguous settlement', () => {
  it('sends an explicit later intent after an ambiguous barrier instead of trusting an unknown value', async () => {
    const { state, solid, ui } = ctx;
    await loadLater(ctx, [makePage({ id: B1, read: false })], B2);
    const { markAllRead, setRead } = ctx.api.savedPagesApi;
    const barrier = deferApiCall(markAllRead);
    const write = deferApiCall(setRead);
    mockSidebar(ctx.api);

    const marking = state.markScopeAllRead({ kind: 'later' });
    const toggle = state.toggleArticleRead(B1, true);
    solid.flush();
    await vi.waitFor(() =>
      expect(markAllRead).toHaveBeenCalledExactlyOnceWith(B2)
    );

    expect(setRead).not.toHaveBeenCalled();
    barrier.reject(new ctx.api.ApiError('NetworkError', 0));
    await vi.waitFor(() =>
      expect(setRead).toHaveBeenCalledExactlyOnceWith(B1, true)
    );
    write.resolve();

    await expect(toggle).resolves.toBe(true);
    await marking;
    expect(markAllRead).toHaveBeenCalledTimes(1);
    expect(setRead).toHaveBeenCalledTimes(1);
    expect(ui.currentToast()).toBeNull();
  });
});

describe('mark-all snapshot stamps', () => {
  it('keeps a pre-barrier snapshot from restoring unread only while it is in flight', async () => {
    const { state } = ctx;
    const readSync = await import('../src/state/read-sync');
    await loadLater(ctx, [makePage({ id: B1, read: false })], B2);
    mockSidebar(ctx.api);

    const older = readSync.beginRecordSnapshot();
    await state.markScopeAllRead({ kind: 'later' });
    expect(readSync.mergeSnapshotRead(laterB1, older.seq)).toBe(true);
    older.release();

    const newer = readSync.beginRecordSnapshot();
    expect(readSync.mergeSnapshotRead(laterB1, newer.seq)).toBe(false);
    newer.release();
  });

  it('does not infer read from an ambiguous mark-all for a pre-barrier snapshot', async () => {
    const { state } = ctx;
    const readSync = await import('../src/state/read-sync');
    await loadLater(ctx, [makePage({ id: B1, read: false })], B2);
    vi.mocked(ctx.api.savedPagesApi.markAllRead).mockRejectedValueOnce(
      new ctx.api.ApiError('NetworkError', 0)
    );
    mockSidebar(ctx.api);

    const older = readSync.beginRecordSnapshot();
    await state.markScopeAllRead({ kind: 'later' });
    expect(readSync.mergeSnapshotRead(laterB1, older.seq)).toBe(false);
    older.release();
  });
});

describe('mark-all folder membership', () => {
  it('keeps a pre-barrier snapshot unread for a feed moved into the folder after mark-all was sent', async () => {
    const { state, solid } = ctx;
    const readSync = await import('../src/state/read-sync');
    const release = state.trackLibraryMount();
    const unmountWindow = mountTestWindow(state);
    ctx.queueSidebar({
      feeds: [
        makeFeed({ id: uuid(1001), folderId: 'A' }),
        makeFeed({ id: uuid(1002) }),
      ],
      folders: [makeFolder('A')],
    });
    await state.refreshSidebar();
    vi.mocked(ctx.api.foldersApi.itemsOrder).mockResolvedValue({
      groups: [],
      boundary: B2,
    });
    await loadWindowedScope(state, { kind: 'folder', folderId: 'A' }, false);
    solid.flush();
    const staleSnapshot = readSync.beginRecordSnapshot();
    await state.markScopeAllRead({ kind: 'folder', folderId: 'A' });
    await state.moveFeedToFolder(makeFeed({ id: uuid(1002) }), 'A');
    const f2Item = {
      ...makeItem({ id: B1, feedId: uuid(1002) }),
      kind: 'feed' as const,
    };
    expect(readSync.mergeSnapshotRead(f2Item, staleSnapshot.seq)).toBe(false);
    staleSnapshot.release();
    unmountWindow();
    release();
  });
});

describe('mark-all covered entries', () => {
  it('shows covered rows read after an ok barrier while an older snapshot still holds their entry', async () => {
    const { state, solid } = ctx;
    const readSync = await import('../src/state/read-sync');
    await loadLater(ctx, [makePage({ id: B1, read: true })], B2);
    mockSidebar(ctx.api);

    const olderSnapshot = readSync.beginRecordSnapshot();
    await state.toggleArticleRead(B1, false);
    solid.flush();
    expect(state.articleById(state.rowIds()[0])?.read).toBe(false);

    await state.markScopeAllRead({ kind: 'later' });
    solid.flush();
    expect(state.articleById(state.rowIds()[0])?.read).toBe(true);
    olderSnapshot.release();
  });
});

describe('mark-all detail refresh settlement', () => {
  it('keeps read:true when a detail GET dispatched before mark-all settles resolves afterwards', async () => {
    const { state, solid } = ctx;
    const release = state.trackLibraryMount();
    const unmountWindow = mountTestWindow(state);
    await loadLater(ctx, [makePage({ id: B1, read: false })], B2);
    const { savedPagesApi } = ctx.api;
    const readPage = makePage({ id: B1, read: true });
    vi.mocked(savedPagesApi.order).mockResolvedValueOnce(
      savedOrder([readPage], B2)
    );
    vi.mocked(savedPagesApi.byIds).mockResolvedValueOnce({ items: [readPage] });
    vi.mocked(savedPagesApi.getById).mockResolvedValue(readPage);
    const staleDetail = deferApiCall(savedPagesApi.getById);
    const opening = state.openArticleByRoute({ kind: 'later' }, B1);

    await state.markScopeAllRead({ kind: 'later' });
    solid.flush();
    expect(state.articleById(state.rowIds()[0])?.read).toBe(true);

    staleDetail.resolve(makePage({ id: B1, read: false }));
    await opening;
    solid.flush();

    expect(state.articleById(state.rowIds()[0])?.read).toBe(true);
    expect(state.openArticle()?.read).toBe(true);
    expect(savedPagesApi.setRead).not.toHaveBeenCalled();
    expect(ctx.api.feedItemsApi.setRead).not.toHaveBeenCalled();
    unmountWindow();
    release();
  });
});

describe('mark-all deep-linked article settlement', () => {
  it('keeps read:true for a deep-linked article outside the store when its pre-barrier detail GET resolves late', async () => {
    const { state, solid } = ctx;
    const release = state.trackLibraryMount();
    const unmountWindow = mountTestWindow(state);
    await loadLater(ctx, [], B2);
    const { savedPagesApi } = ctx.api;
    vi.mocked(savedPagesApi.order).mockResolvedValueOnce(savedOrder([], B2));
    const staleDetail = deferApiCall(savedPagesApi.getById);
    const opening = state.openArticleByRoute({ kind: 'later' }, B1);

    await state.markScopeAllRead({ kind: 'later' });
    staleDetail.resolve(makePage({ id: B1, read: false }));
    await opening;
    solid.flush();

    expect(state.openArticle()?.read).toBe(true);
    expect(savedPagesApi.setRead).not.toHaveBeenCalled();
    expect(ctx.api.feedItemsApi.setRead).not.toHaveBeenCalled();
    unmountWindow();
    release();
  });
});

describe('mark-all count refresh after the queue drains', () => {
  it('refreshes sidebar counts exactly once after the drain while the library is mounted', async () => {
    const { state } = ctx;
    const sidebarRefresh = await import('../src/state/sidebar-refresh');
    const releaseLibrary = state.trackLibraryMount();
    const stopPolling = sidebarRefresh.mountSidebarRefresh();
    await loadLater(ctx, [makePage({ id: B1 })], B2);
    vi.mocked(ctx.api.savedPagesApi.order).mockResolvedValueOnce(
      savedOrder([makePage({ id: B1, read: true })], B2)
    );
    mockSidebar(ctx.api);

    const { unreadCounts } = ctx.api.feedsApi;
    await state.markScopeAllRead({ kind: 'later' });
    await vi.waitFor(() => expect(unreadCounts).toHaveBeenCalledTimes(1));
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(unreadCounts).toHaveBeenCalledTimes(1);
    stopPolling();
    releaseLibrary();
  });

  it('refreshes sidebar counts once directly when no library page is mounted', async () => {
    const { state } = ctx;
    await loadLater(ctx, [makePage({ id: B1 })], B2);
    mockSidebar(ctx.api);

    const { unreadCounts } = ctx.api.feedsApi;
    await state.markScopeAllRead({ kind: 'later' });

    expect(unreadCounts).toHaveBeenCalledTimes(1);
  });
});
