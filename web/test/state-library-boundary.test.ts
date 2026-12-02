import { describe, expect, it, vi } from 'vitest';
import type { FeedItemOrder } from '../src/api';
import { createAppHarness } from './support/app-harness';
import { uuid } from './support/state-fixture';

const B1 = '019363b8-0000-7000-8000-000000000001';
const B2 = '019363b8-0000-7000-8000-000000000002';
const B_FEEDS = '019363b8-0000-7000-8000-000000000010';
const B_SAVED = '019363b8-0000-7000-8000-000000000020';

const harness = createAppHarness({ settleTimes: 1 });
harness.installHarnessLifecycle();

describe('boundary reset on scope and filter change', () => {
  it('resets listBoundary during scope and unread filter reloads', async () => {
    const { state } = harness.modules;
    const { savedPagesApi, feedItemsApi } = harness.api;
    vi.mocked(savedPagesApi.order).mockResolvedValueOnce({
      ids: [],
      boundary: B1,
    });
    await state.loadScopeFirstPage({ kind: 'later' }, false);
    expect(state.listBoundary()).toBe(B1);

    const scopeOrder = Promise.withResolvers<FeedItemOrder>();
    const order = vi.mocked(feedItemsApi.order);
    order.mockReturnValueOnce(scopeOrder.promise);
    const scopeReload = state.loadScopeFirstPage({ kind: 'all' }, false);
    expect(state.listBoundary()).toBeNull();
    scopeOrder.resolve({ groups: [], boundary: B2 });
    await scopeReload;
    expect(state.listBoundary()).toBe(B2);

    const filterOrder = Promise.withResolvers<FeedItemOrder>();
    order.mockReturnValueOnce(filterOrder.promise);
    const filterReload = state.loadScopeFirstPage({ kind: 'all' }, true);
    expect(state.listBoundary()).toBeNull();
    filterOrder.resolve({ groups: [], boundary: B1 });
    await filterReload;
    expect(state.listBoundary()).toBe(B1);
  });
});

describe('boundary reset on order change', () => {
  it('resets listBoundary on feed order changes', async () => {
    const { state } = harness.modules;
    await state.loadScopeFirstPage({ kind: 'feed', feedId: uuid(1001) }, false);
    const { setOrder, itemsOrder } = harness.api.feedsApi;
    vi.mocked(setOrder).mockResolvedValueOnce(undefined);
    const feedOrder = Promise.withResolvers<FeedItemOrder>();
    vi.mocked(itemsOrder).mockReturnValueOnce(feedOrder.promise);
    const feedReload = state.changeFeedOrder(
      {
        id: uuid(1001),
        url: 'https://example.com/feed.xml',
        title: 'Feed 1',
        folderId: null,
        failureCount: 0,
        readerMode: 'default',
        order: 'newest',
      },
      'oldest'
    );
    await vi.waitFor(() => expect(state.listBoundary()).toBeNull());
    feedOrder.resolve({ groups: [], boundary: B1 });
    await feedReload;
    expect(state.listBoundary()).toBe(B1);
  });
});

describe('sidebar boundary storage and failure preservation', () => {
  it('stores count boundaries, keeps previous pairs when count GETs fail, and clears on reset', async () => {
    const { state, solid } = harness.modules;
    const { ApiError, feedsApi, savedPagesApi } = harness.api;
    const feedCounts = vi.mocked(feedsApi.unreadCounts);
    const savedCount = vi.mocked(savedPagesApi.unreadCount);
    feedCounts.mockResolvedValueOnce({
      items: [{ feedId: uuid(1001), count: 3 }],
      boundary: B_FEEDS,
    });
    savedCount.mockResolvedValueOnce({ count: 5, boundary: B_SAVED });

    await state.refreshSidebar();
    solid.flush();
    expect(state.feedCountsBoundary()).toBe(B_FEEDS);
    expect(state.savedCountBoundary()).toBe(B_SAVED);
    expect(state.scopeCountBoundary({ kind: 'later' })).toBe(B_SAVED);
    expect(state.scopeCountBoundary({ kind: 'all' })).toBe(B_FEEDS);
    expect(state.scopeCountBoundary({ kind: 'feed', feedId: uuid(1001) })).toBe(
      B_FEEDS
    );
    expect(state.scopeCountBoundary({ kind: 'folder', folderId: 'd1' })).toBe(
      B_FEEDS
    );

    const failure = new ApiError('FeedRepositoryError', 500);
    feedCounts.mockRejectedValueOnce(failure);
    savedCount.mockRejectedValueOnce(failure);
    await state.refreshSidebar();
    solid.flush();
    expect(state.feedUnreadCount(uuid(1001))).toBe(3);
    expect(state.feedCountsBoundary()).toBe(B_FEEDS);
    expect(state.savedUnreadCount()).toBe(5);
    expect(state.savedCountBoundary()).toBe(B_SAVED);

    state.clearSidebarState();
    expect(state.feedCountsBoundary()).toBeNull();
    expect(state.savedCountBoundary()).toBeNull();
  });
});

describe('markScopeAllRead before boundary', () => {
  it('fetches fallback boundary when unknown, uses listBoundary for active scope, and uses scopeCountBoundary for others', async () => {
    const { state } = harness.modules;
    const { feedsApi, savedPagesApi } = harness.api;
    vi.mocked(feedsApi.unreadCounts).mockResolvedValue({
      items: [{ feedId: uuid(1001), count: 2 }],
      boundary: B_FEEDS,
    });
    vi.mocked(savedPagesApi.unreadCount).mockResolvedValue({
      count: 4,
      boundary: B_SAVED,
    });
    vi.mocked(savedPagesApi.order).mockResolvedValue({ ids: [], boundary: B1 });
    vi.mocked(savedPagesApi.markAllRead).mockResolvedValue(undefined);
    vi.mocked(feedsApi.markAllRead).mockResolvedValue(undefined);

    await state.markScopeAllRead({ kind: 'later' });
    expect(savedPagesApi.markAllRead).toHaveBeenNthCalledWith(1, B_SAVED);

    await state.loadScopeFirstPage({ kind: 'later' }, false);
    await state.refreshSidebar();

    await state.markScopeAllRead({ kind: 'later' });
    expect(savedPagesApi.markAllRead).toHaveBeenNthCalledWith(2, B1);

    await state.markScopeAllRead({ kind: 'feed', feedId: uuid(1001) });
    expect(feedsApi.markAllRead).toHaveBeenCalledWith(uuid(1001), B_FEEDS);
  });
});
