import { beforeEach, describe, expect, it, vi } from 'vitest';
import { queueDeferredSidebar } from './support/e-sidebar-mocks';
import {
  createStateTestContext,
  makeFeed,
  makeFolder,
  makePage,
  uuid,
} from './support/state-fixture';

type ReadSyncMod = typeof import('../src/state/read-sync');

const ctx = createStateTestContext();
let readSync: ReadSyncMod;

const queueFoldersOfFeeds = async (): Promise<void> => {
  ctx.queueSidebar({
    feeds: [
      makeFeed({ id: uuid(1001), folderId: 'd1' }),
      makeFeed({ id: uuid(1002), folderId: 'd1' }),
      makeFeed({ id: uuid(1003) }),
    ],
    counts: [
      { feedId: uuid(1001), count: 2 },
      { feedId: uuid(1002), count: 3 },
      { feedId: uuid(1003), count: 1 },
    ],
    saved: 2,
  });
  await ctx.state.refreshSidebar();
  ctx.solid.flush();
};

const pageTarget = (id: string, read = false) => ({
  id,
  kind: 'later' as const,
  feedId: null,
  read,
});

beforeEach(async () => {
  await ctx.reset();
  readSync = await import('../src/state/read-sync');
});

describe('unread count adjustments', () => {
  it('adjusts and clamps saved and feed unread counts', async () => {
    const { state, solid } = ctx;
    await queueFoldersOfFeeds();

    state.adjustSavedUnread(1);
    state.adjustFeedUnread(uuid(1001), -1);
    solid.flush();
    expect(state.savedUnreadCount()).toBe(3);
    expect(state.feedUnreadCount(uuid(1001))).toBe(1);

    state.adjustSavedUnread(-10);
    state.adjustFeedUnread(uuid(1001), -10);
    solid.flush();
    expect(state.savedUnreadCount()).toBe(0);
    expect(state.feedUnreadCount(uuid(1001))).toBe(0);

    state.adjustSavedUnread(5);
    state.adjustFeedUnread(uuid(1002), 2);
    state.adjustFeedUnread(uuid(1002), -1);
    solid.flush();
    expect(state.savedUnreadCount()).toBe(5);
    expect(state.feedUnreadCount(uuid(1002))).toBe(4);
  });
});

describe('unread count resets', () => {
  it('clears only the removed feed unread count', async () => {
    const { state, solid } = ctx;
    await queueFoldersOfFeeds();

    state.clearFeedUnread(uuid(1001));
    solid.flush();
    expect(state.feedUnreadCount(uuid(1001))).toBe(0);
    expect(state.feedUnreadCount(uuid(1002))).toBe(3);
    expect(state.feedUnreadCount(uuid(1003))).toBe(1);
  });
});

describe('local feed and folder edits', () => {
  it('updates, removes feeds and dissolves folders locally', async () => {
    const { state, solid } = ctx;
    ctx.queueSidebar({
      feeds: [
        makeFeed({ id: uuid(1001), folderId: 'd1' }),
        makeFeed({ id: uuid(1002), folderId: 'd1' }),
      ],
      folders: [makeFolder('d1')],
      counts: [
        { feedId: uuid(1001), count: 1 },
        { feedId: uuid(1002), count: 2 },
      ],
    });
    await state.refreshSidebar();
    solid.flush();

    state.updateFeedLocal(uuid(1001), {
      title: 'Renamed',
      readerMode: 'extracted',
    });
    solid.flush();
    expect(state.feeds()[0].title).toBe('Renamed');
    expect(state.feeds()[0].readerMode).toBe('extracted');

    state.removeFolderLocal('d1');
    solid.flush();
    expect(state.folders()).toHaveLength(0);
    expect(state.feeds().every((feed) => feed.folderId === null)).toBe(true);

    state.removeFeedLocal(uuid(1002));
    solid.flush();
    expect(state.feeds().map((feed) => feed.id)).toEqual([uuid(1001)]);
    expect(state.feedUnreadMap()).toEqual({ [uuid(1001)]: 1 });
  });
});

describe('queue-busy count drop and drain refresh', () => {
  it('drops count GET dispatched while queue is busy, applies lists, and refreshes once on drain', async () => {
    const { state, solid } = ctx;
    await queueFoldersOfFeeds();
    const write = Promise.withResolvers<void>();
    vi.mocked(ctx.api.savedPagesApi.setRead).mockReturnValueOnce(write.promise);
    void readSync.requestRead(pageTarget(uuid(1018), false), true);
    expect(state.savedUnreadCount()).toBe(1);

    const stale = queueDeferredSidebar(ctx.api, {
      feeds: [makeFeed({ id: uuid(1001) }), makeFeed({ id: uuid(1004) })],
      counts: [{ feedId: uuid(1001), count: 9 }],
      saved: 9,
    });
    const fresh = queueDeferredSidebar(ctx.api, {
      feeds: [makeFeed({ id: uuid(1001) }), makeFeed({ id: uuid(1004) })],
      counts: [{ feedId: uuid(1001), count: 2 }],
      saved: 1,
    });
    const refreshing = state.refreshSidebar();
    stale.resolve();
    await refreshing;
    solid.flush();

    expect(state.feeds().map((f) => f.id)).toEqual([uuid(1001), uuid(1004)]);
    expect(state.savedUnreadCount()).toBe(1);
    expect(state.feedUnreadCount(uuid(1001))).toBe(2);
    expect(ctx.api.feedsApi.list).toHaveBeenCalledTimes(2);

    write.resolve();
    await vi.waitFor(() =>
      expect(ctx.api.feedsApi.list).toHaveBeenCalledTimes(3)
    );
    fresh.resolve();
    await vi.waitFor(() => expect(readSync.queueIdle()).toBe(true));
    expect(state.savedUnreadCount()).toBe(1);
    expect(ctx.api.feedsApi.list).toHaveBeenCalledTimes(3);
  });
});

describe('coalesced intent epoch drop', () => {
  it('drops count GET dispatched idle when a coalesced intent advances queue epoch', async () => {
    const { state } = ctx;
    await queueFoldersOfFeeds();

    const stale = queueDeferredSidebar(ctx.api, { saved: 99 });
    const refreshing = state.refreshSidebar();
    const hold = Promise.withResolvers<void>();
    vi.mocked(ctx.api.savedPagesApi.setRead).mockReturnValueOnce(hold.promise);
    const fresh = queueDeferredSidebar(ctx.api, {
      counts: [{ feedId: uuid(1001), count: 2 }],
      saved: 2,
    });
    const pHold = readSync.requestRead(pageTarget('p-hold', false), true);
    const pCoal1 = readSync.requestRead(pageTarget('p-coal', false), true);
    const pCoal2 = readSync.requestRead(pageTarget('p-coal', true), false);
    stale.resolve();
    await refreshing;
    expect(state.savedUnreadCount()).toBe(1);

    hold.resolve();
    await Promise.all([pHold, pCoal1, pCoal2]);
    await vi.waitFor(() =>
      expect(ctx.api.feedsApi.list).toHaveBeenCalledTimes(3)
    );
    fresh.resolve();
    await vi.waitFor(() => expect(state.savedUnreadCount()).toBe(2));
  });
});

describe('barrier epoch drop', () => {
  it('drops count GET dispatched idle when a barrier advances queue epoch', async () => {
    const { state, solid } = ctx;
    await queueFoldersOfFeeds();

    const stale = queueDeferredSidebar(ctx.api, {
      counts: [{ feedId: uuid(1001), count: 88 }],
      saved: 88,
    });
    const refreshing = state.refreshSidebar();
    let releaseBarrier!: (outcome: 'ok') => void;
    const barrier = readSync.enqueueBarrier({
      affects: () => true,
      execute: () =>
        new Promise((res) => {
          releaseBarrier = res;
        }),
    });
    stale.resolve();
    await refreshing;
    solid.flush();
    expect(state.feedUnreadCount(uuid(1001))).toBe(2);
    expect(state.savedUnreadCount()).toBe(2);

    ctx.queueSidebar({ counts: [{ feedId: uuid(1001), count: 4 }], saved: 2 });
    releaseBarrier('ok');
    await barrier;
    await vi.waitFor(() => expect(state.feedUnreadCount(uuid(1001))).toBe(4));
  });
});

describe('late GET no double count', () => {
  it('prevents double count from optimistic toggle plus late stale GET', async () => {
    const { state, solid } = ctx;
    await queueFoldersOfFeeds();

    const late = queueDeferredSidebar(ctx.api, { saved: 2 });
    const pRefresh = state.refreshSidebar();
    const patch = Promise.withResolvers<void>();
    vi.mocked(ctx.api.savedPagesApi.setRead).mockReturnValueOnce(patch.promise);
    const toggle = readSync.requestRead(pageTarget(uuid(1018), false), true);
    expect(state.savedUnreadCount()).toBe(1);

    ctx.queueSidebar({ counts: [{ feedId: uuid(1001), count: 2 }], saved: 1 });
    patch.resolve();
    await toggle;
    late.resolve();
    await pRefresh;
    solid.flush();
    expect(state.savedUnreadCount()).toBe(1);
  });
});

describe('ok barrier settlement and unread badges', () => {
  it('shows a covered idle row read without decrementing the saved unread badge', async () => {
    const { state, solid } = ctx;
    await ctx.queueLoadedLibrary({
      scope: { kind: 'later' },
      items: [makePage({ id: uuid(1018), read: true })],
      feeds: [],
      saved: 0,
    });
    vi.mocked(ctx.api.savedPagesApi.setRead).mockResolvedValueOnce(undefined);
    vi.mocked(ctx.api.savedPagesApi.byIds).mockRejectedValue(
      new ctx.api.ApiError('InvalidResponse', 204)
    );
    vi.mocked(ctx.api.feedsApi.list).mockRejectedValue(
      new ctx.api.ApiError('InvalidResponse', 204)
    );
    vi.mocked(ctx.api.foldersApi.list).mockRejectedValue(
      new ctx.api.ApiError('InvalidResponse', 204)
    );
    vi.mocked(ctx.api.feedsApi.unreadCounts).mockRejectedValue(
      new ctx.api.ApiError('InvalidResponse', 204)
    );
    vi.mocked(ctx.api.savedPagesApi.unreadCount).mockRejectedValue(
      new ctx.api.ApiError('InvalidResponse', 204)
    );
    const older = readSync.beginRecordSnapshot();

    await state.toggleArticleRead(uuid(1018), false);
    solid.flush();
    expect(state.savedUnreadCount()).toBe(1);

    const barrier = readSync.enqueueBarrier({
      affects: (entry) => entry.kind === 'later',
      execute: () => Promise.resolve('ok'),
    });
    await expect(barrier).resolves.toBe('ok');
    solid.flush();
    expect(state.articleById(state.rowIds()[0])?.read).toBe(true);
    expect(state.savedUnreadCount()).toBe(1);
    older.release();
  });
});
