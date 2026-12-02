import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { SavedPageUnreadCount, Session } from '../src/api';
import { createAppHarness } from './support/app-harness';
import { createStateTestContext, uuid } from './support/state-fixture';

type ReadSyncMod = typeof import('../src/state/read-sync');
type SidebarRefreshMod = typeof import('../src/state/sidebar-refresh');

const ctx = createStateTestContext();
let readSync: ReadSyncMod;
let sidebarRefresh: SidebarRefreshMod;
let stopPolling: () => void = () => {};

const setHidden = (hidden: boolean): void => {
  Object.defineProperty(document, 'hidden', {
    configurable: true,
    value: hidden,
  });
};

const feedCalls = (): number =>
  vi.mocked(ctx.api.feedsApi.list).mock.calls.length;

const queueDefaultSidebar = (saved = 1): void => {
  ctx.queueSidebar({ saved });
};

const setupPollingTest = async (): Promise<void> => {
  vi.useFakeTimers();
  setHidden(false);
  await ctx.reset();
  readSync = await import('../src/state/read-sync');
  sidebarRefresh = await import('../src/state/sidebar-refresh');
};

const teardownPollingTest = (): void => {
  stopPolling();
  stopPolling = () => {};
  setHidden(false);
  vi.useRealTimers();
};

describe('sidebar periodic 60 s polling', () => {
  beforeEach(setupPollingTest);
  afterEach(teardownPollingTest);

  it('polls every 60 s and skips ticks while the read queue is busy', async () => {
    stopPolling = sidebarRefresh.mountSidebarRefresh();
    const onTick = vi.fn();
    sidebarRefresh.onLibraryTick(onTick);

    await vi.advanceTimersByTimeAsync(59_999);
    expect(feedCalls()).toBe(0);

    queueDefaultSidebar(2);
    await vi.advanceTimersByTimeAsync(1);
    expect(feedCalls()).toBe(1);
    expect(ctx.state.savedUnreadCount()).toBe(2);
    expect(onTick.mock.calls).toEqual([['periodic']]);

    const pending = Promise.withResolvers<'ok'>();
    const barrier = readSync.enqueueBarrier({
      affects: () => true,
      execute: () => pending.promise,
    });
    await vi.advanceTimersByTimeAsync(60_000);
    expect(feedCalls()).toBe(1);

    queueDefaultSidebar(1);
    pending.resolve('ok');
    await barrier;
    await vi.waitFor(() => expect(feedCalls()).toBe(2));
    expect(onTick.mock.calls).toEqual([['periodic']]);
  });
});

describe('sidebar visibility polling pause and resume', () => {
  beforeEach(setupPollingTest);
  afterEach(teardownPollingTest);

  it('pauses timer while hidden and refreshes immediately when visible', async () => {
    stopPolling = sidebarRefresh.mountSidebarRefresh();
    const onTick = vi.fn();
    sidebarRefresh.onLibraryTick(onTick);

    await vi.advanceTimersByTimeAsync(30_000);
    setHidden(true);
    document.dispatchEvent(new Event('visibilitychange'));

    await vi.advanceTimersByTimeAsync(180_000);
    expect(feedCalls()).toBe(0);

    queueDefaultSidebar(3);
    setHidden(false);
    document.dispatchEvent(new Event('visibilitychange'));
    await vi.advanceTimersByTimeAsync(0);
    expect(ctx.state.savedUnreadCount()).toBe(3);
    expect(feedCalls()).toBe(1);
    expect(onTick.mock.calls).toEqual([['visible']]);

    await vi.advanceTimersByTimeAsync(59_999);
    expect(feedCalls()).toBe(1);
    queueDefaultSidebar(4);
    await vi.advanceTimersByTimeAsync(1);
    expect(feedCalls()).toBe(2);
  });
});

describe('sidebar polling timer reset on applied counts', () => {
  beforeEach(setupPollingTest);
  afterEach(teardownPollingTest);

  it('resets the 60 s timer on applied counts refresh, not on failed counts GET', async () => {
    stopPolling = sidebarRefresh.mountSidebarRefresh();

    await vi.advanceTimersByTimeAsync(40_000);
    queueDefaultSidebar(5);
    await ctx.state.refreshSidebar();

    await vi.advanceTimersByTimeAsync(30_000);
    expect(feedCalls()).toBe(1);

    queueDefaultSidebar(6);
    await vi.advanceTimersByTimeAsync(30_000);
    expect(feedCalls()).toBe(2);

    await vi.advanceTimersByTimeAsync(40_000);
    const { ApiError, feedsApi, foldersApi, savedPagesApi } = ctx.api;
    const failure = new ApiError('Err', 500);
    vi.mocked(feedsApi.list).mockResolvedValueOnce([]);
    vi.mocked(foldersApi.list).mockResolvedValueOnce([]);
    vi.mocked(feedsApi.unreadCounts).mockRejectedValueOnce(failure);
    vi.mocked(savedPagesApi.unreadCount).mockRejectedValueOnce(failure);
    await ctx.state.refreshSidebar();

    queueDefaultSidebar(7);
    await vi.advanceTimersByTimeAsync(20_000);
    expect(feedCalls()).toBe(4);
  });
});

describe('sidebar refresh session clear cleanup', () => {
  beforeEach(setupPollingTest);
  afterEach(teardownPollingTest);

  it('clears timers, listeners, and in-flight refresh owner on session clear', async () => {
    stopPolling = sidebarRefresh.mountSidebarRefresh();
    const onTick = vi.fn();
    sidebarRefresh.onLibraryTick(onTick);
    const stale = Promise.withResolvers<SavedPageUnreadCount>();
    const { feedsApi, foldersApi, savedPagesApi } = ctx.api;
    vi.mocked(feedsApi.list).mockResolvedValueOnce([]);
    vi.mocked(foldersApi.list).mockResolvedValueOnce([]);
    vi.mocked(feedsApi.unreadCounts).mockResolvedValueOnce({
      items: [],
      boundary: uuid(0),
    });
    vi.mocked(savedPagesApi.unreadCount).mockReturnValueOnce(stale.promise);
    const inflight = ctx.state.refreshSidebar();

    await vi.advanceTimersByTimeAsync(30_000);
    ctx.state.markUnauthenticated();

    stale.resolve({ count: 9, boundary: uuid(0) });
    await inflight;
    expect(ctx.state.savedUnreadCount()).toBe(0);

    setHidden(false);
    document.dispatchEvent(new Event('visibilitychange'));
    await vi.advanceTimersByTimeAsync(120_000);
    expect(feedCalls()).toBe(1);

    stopPolling = sidebarRefresh.mountSidebarRefresh();
    queueDefaultSidebar();
    document.dispatchEvent(new Event('visibilitychange'));
    await vi.advanceTimersByTimeAsync(0);
    expect(feedCalls()).toBe(2);
    expect(onTick).not.toHaveBeenCalled();
  });
});

type Harness = ReturnType<typeof createAppHarness>;

const libraryRequestCounts = ({ api }: Harness) => ({
  feeds: () => vi.mocked(api.feedsApi.list).mock.calls.length,
  orders: () =>
    vi.mocked(api.savedPagesApi.order).mock.calls.length +
    vi.mocked(api.feedItemsApi.order).mock.calls.length +
    vi.mocked(api.feedsApi.itemsOrder).mock.calls.length +
    vi.mocked(api.foldersApi.itemsOrder).mock.calls.length,
});

const expectSidebarTickWithoutLiveList = async (
  harness: Harness,
  feeds: number,
  orders: number
): Promise<void> => {
  const { mountSidebarRefresh } = await import('../src/state/sidebar-refresh');
  // Enable the mount gate without registering another live-list listener.
  const untrack = harness.modules.state.trackLibraryMount();
  const stopPolling = mountSidebarRefresh();
  try {
    await vi.advanceTimersByTimeAsync(60_000);
    const counts = libraryRequestCounts(harness);
    expect(counts.feeds()).toBe(feeds + 1);
    expect(counts.orders()).toBe(orders);
  } finally {
    stopPolling();
    untrack();
  }
};

const mockPendingSessionAndSnapshots = ({ api }: Harness) => {
  const session = Promise.withResolvers<Session>();
  const initialBoundary = uuid(10);
  const liveBoundary = uuid(11);
  vi.mocked(api.authApi.getSession).mockReturnValue(session.promise);
  vi.mocked(api.savedPagesApi.order)
    .mockResolvedValueOnce({ ids: [], boundary: initialBoundary })
    .mockResolvedValue({ ids: [], boundary: liveBoundary });

  return { session, initialBoundary, liveBoundary };
};

const verifyLibraryPollingLifecycle = async (harness: Harness) => {
  vi.useFakeTimers();
  const { session, initialBoundary, liveBoundary } =
    mockPendingSessionAndSnapshots(harness);
  const { feeds, orders } = libraryRequestCounts(harness);
  const { listBoundary } = harness.modules.state;
  const { history } = harness.mountApp('/login');
  await vi.advanceTimersByTimeAsync(60_000);
  expect(feeds()).toBe(0);
  expect(orders()).toBe(0);
  expect(history.get()).toBe('/login');

  history.set({ value: '/later' });
  harness.modules.solid.flush();
  await vi.advanceTimersByTimeAsync(20_000);
  expect(feeds()).toBe(0);
  expect(orders()).toBe(0);

  session.resolve({ authenticated: true });
  await vi.advanceTimersByTimeAsync(10);
  harness.modules.solid.flush();
  await vi.waitFor(() => expect(feeds()).toBeGreaterThanOrEqual(1));
  await vi.waitFor(() => expect(orders()).toBeGreaterThanOrEqual(1));
  await vi.waitFor(() => expect(listBoundary()).toBe(initialBoundary));
  const initialFeeds = feeds();
  const initialOrders = orders();

  await vi.advanceTimersByTimeAsync(60_000);
  expect(feeds()).toBe(initialFeeds + 1);
  await vi.waitFor(() => expect(orders()).toBe(initialOrders + 1));
  expect(listBoundary()).toBe(liveBoundary);

  history.set({ value: '/settings' });
  harness.modules.solid.flush();
  await vi.advanceTimersByTimeAsync(120_000);
  expect(history.get()).toBe('/settings');
  expect(feeds()).toBe(initialFeeds + 1);
  expect(orders()).toBe(initialOrders + 1);
  await expectSidebarTickWithoutLiveList(
    harness,
    initialFeeds + 1,
    initialOrders + 1
  );
};

describe('sidebar polling by route', () => {
  const harness = createAppHarness({ settleTimes: 3 });
  harness.installHarnessLifecycle();

  afterEach(() => {
    vi.useRealTimers();
  });

  it('starts polling only after SessionGuard verifies auth and stops on unmount', () =>
    verifyLibraryPollingLifecycle(harness));

  it.each(['/settings', '/save'])(
    'never polls sidebar counts on %s',
    async (path) => {
      vi.useFakeTimers();
      const { history } = harness.mountApp(path);
      await vi.advanceTimersByTimeAsync(10);
      harness.modules.solid.flush();

      expect(history.get()).toBe(path);
      const { authApi, feedsApi, foldersApi, savedPagesApi } = harness.api;
      expect(authApi.getSession).toHaveBeenCalled();

      await vi.advanceTimersByTimeAsync(180_000);
      expect(feedsApi.list).not.toHaveBeenCalled();
      expect(feedsApi.unreadCounts).not.toHaveBeenCalled();
      expect(foldersApi.list).not.toHaveBeenCalled();
      expect(savedPagesApi.unreadCount).not.toHaveBeenCalled();
    }
  );
});
