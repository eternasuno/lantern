import { beforeEach, describe, expect, it, vi } from 'vitest';
import { deferResult } from './support/d-state-mocks';
import { loadLater, mockSidebar } from './support/mark-all-mocks';
import {
  createStateTestContext,
  makeFeed,
  makeFolder,
  makeItem,
  makePage,
  mountTestWindow,
  requireArticle,
  savedOrder,
  uuid,
} from './support/state-fixture';

const B2 = '019363b8-0000-7000-8000-000000000002';
const B1 = '019363b8-0000-7000-8000-000000000001';
const B3 = '019363b8-0000-7000-8000-000000000003';

const ctx = createStateTestContext();

beforeEach(async () => {
  await ctx.reset();
});

it('mark-all: sends no read-all when the session ends during the first-click count GET and a new session starts', async () => {
  const { state, solid, ui } = ctx;
  const { savedPagesApi } = ctx.api;
  const countReq = deferResult(savedPagesApi.unreadCount);
  const marking = state.markScopeAllRead({ kind: 'later' });
  solid.flush();
  expect(savedPagesApi.unreadCount).toHaveBeenCalledExactlyOnceWith();

  state.markUnauthenticated();
  state.markAuthenticated();
  countReq.resolve({ count: 1, boundary: B2 });
  await marking;
  await new Promise((resolve) => setTimeout(resolve, 0));
  solid.flush();

  expect(savedPagesApi.unreadCount).toHaveBeenCalledTimes(1);
  expect(savedPagesApi.order).not.toHaveBeenCalled();
  expect(savedPagesApi.markAllRead).not.toHaveBeenCalled();
  expect(ui.currentToast()).toBeNull();
});

it('mark-all boundary: sends a later toggle above the boundary but not one at or below it', async () => {
  const { state, solid } = ctx;
  await loadLater(ctx, [makePage({ id: B1 }), makePage({ id: B3 })], B2);
  const { markAllRead, setRead } = ctx.api.savedPagesApi;
  const barrier = deferResult(markAllRead);
  const write = deferResult(setRead);
  mockSidebar(ctx.api);

  const marking = state.markScopeAllRead({ kind: 'later' });
  const covered = state.toggleArticleRead(requireArticle(state, B1), true);
  const above = state.toggleArticleRead(requireArticle(state, B3), true);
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

it('sends an explicit later intent after an ambiguous barrier instead of trusting an unknown value', async () => {
  const { state, solid, ui } = ctx;
  await loadLater(ctx, [makePage({ id: B1, read: false })], B2);
  const { markAllRead, setRead } = ctx.api.savedPagesApi;
  const barrier = deferResult(markAllRead);
  const write = deferResult(setRead);
  mockSidebar(ctx.api);

  const marking = state.markScopeAllRead({ kind: 'later' });
  const toggle = state.toggleArticleRead(requireArticle(state, B1), true);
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

it('keeps cached read bits when a window GET crosses an ambiguous mark-all', async () => {
  const { state } = ctx;
  const page = makePage({ id: B1, read: false });
  await loadLater(ctx, [page], B2);
  const { byIds, markAllRead } = ctx.api.savedPagesApi;
  const stale = deferResult(byIds);
  state.refreshWindow();
  vi.mocked(markAllRead).mockRejectedValueOnce(
    new ctx.api.ApiError('NetworkError', 0)
  );
  mockSidebar(ctx.api);

  await state.markScopeAllRead({ kind: 'later' });
  stale.resolve({ items: [{ ...page, title: 'Late window', read: true }] });

  await vi.waitFor(() => {
    expect(requireArticle(state, B1)).toMatchObject({
      title: 'Late window',
      read: false,
    });
  });
});

it('keeps a cached row unread when its feed moves into the folder after mark-all dispatch', async () => {
  const { state, api } = ctx;
  const feed = makeFeed({ id: uuid(1002) });
  const item = makeItem({ id: uuid(0), feedId: feed.id });
  mockSidebar(api);
  ctx.queueSidebar({ feeds: [feed], folders: [makeFolder('A')] });
  await state.refreshSidebar();
  await ctx.queueLoadedLibrary({ scope: { kind: 'all' }, items: [item] });
  const markAll = deferResult(api.foldersApi.markAllRead);
  const marking = state.markScopeAllRead({ kind: 'folder', folderId: 'A' });
  await vi.waitFor(() =>
    expect(api.foldersApi.markAllRead).toHaveBeenCalledExactlyOnceWith(
      'A',
      item.id
    )
  );

  await expect(state.moveFeedToFolder(feed, 'A')).resolves.toBe(true);
  markAll.resolve();
  await marking;

  expect(requireArticle(state, item.id).read).toBe(false);
});

it('mark-all: keeps read:true when a detail GET dispatched before mark-all settles resolves afterwards', async () => {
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
  const staleDetail = deferResult(savedPagesApi.getById);
  const opening = state.openArticleByRoute({ kind: 'later' }, B1);

  await state.markScopeAllRead({ kind: 'later' });
  solid.flush();
  expect(state.articleById(state.rowIds()[0])?.read).toBe(true);

  staleDetail.resolve(makePage({ id: B1, read: false }));
  await opening;
  solid.flush();

  expect(state.articleById(state.rowIds()[0])?.read).toBe(true);
  expect(state.openArticle()?.read).toBe(true);
  expect(savedPagesApi.setRead).toHaveBeenCalledExactlyOnceWith(B1, true);
  expect(ctx.api.feedItemsApi.setRead).not.toHaveBeenCalled();
  unmountWindow();
  release();
});

it('refetches uncached detail after mark-all before deciding auto-read', async () => {
  const { state, solid } = ctx;
  const release = state.trackLibraryMount();
  const unmountWindow = mountTestWindow(state);
  await loadLater(ctx, [], B2);
  const { savedPagesApi } = ctx.api;
  vi.mocked(savedPagesApi.order).mockResolvedValueOnce(savedOrder([], B2));
  vi.mocked(savedPagesApi.getById).mockResolvedValue(
    makePage({ id: B1, read: true })
  );
  const staleDetail = deferResult(savedPagesApi.getById);
  const opening = state.openArticleByRoute({ kind: 'later' }, B1);

  await state.markScopeAllRead({ kind: 'later' });
  staleDetail.resolve(makePage({ id: B1, read: false }));
  await opening;
  solid.flush();

  expect(savedPagesApi.getById).toHaveBeenCalledTimes(2);
  expect(state.openArticle()?.read).toBe(true);
  expect(savedPagesApi.setRead).not.toHaveBeenCalled();
  expect(ctx.api.feedItemsApi.setRead).not.toHaveBeenCalled();
  unmountWindow();
  release();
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
