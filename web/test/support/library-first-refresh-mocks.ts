import { afterEach, beforeEach, expect, vi } from 'vitest';
import type { Feed, FeedItem } from '../../src/api';
import { deferResult, deferSidebar } from './d-state-mocks';
import {
  createStateTestContext,
  feedOrder,
  makeFeed,
  makeItem,
  uuid,
} from './state-fixture';

type StateModule = typeof import('../../src/state');

export const ctx = createStateTestContext();
let state: StateModule;
let solid: typeof import('solid-js');
let releaseMount: () => void = () => {};

export const unmountLibrary = (): void => {
  releaseMount();
  releaseMount = () => {};
};

beforeEach(async () => {
  vi.useFakeTimers();
  await ctx.reset();
  ({ state, solid } = ctx);
  releaseMount = state.trackLibraryMount();
});

afterEach(() => {
  unmountLibrary();
  vi.useRealTimers();
});

export const feedListCalls = (): number =>
  vi.mocked(ctx.api.feedsApi.list).mock.calls.length;

export const snapshotCalls = (): number =>
  vi.mocked(ctx.api.feedsApi.itemsOrder).mock.calls.length +
  vi.mocked(ctx.api.savedPagesApi.order).mock.calls.length;

export const sidebarCalls = () => ({
  folders: vi.mocked(ctx.api.foldersApi.list).mock.calls.length,
  feedUnread: vi.mocked(ctx.api.feedsApi.unreadCounts).mock.calls.length,
  savedUnread: vi.mocked(ctx.api.savedPagesApi.unreadCount).mock.calls.length,
});

const refreshedFeed = (id: string): Feed =>
  makeFeed({ id, updatedAt: '2026-11-19T00:00:00Z' });

const B = '019363b8-0000-7000-8000-000000000001';
const queuePage = (items: Array<FeedItem> = []): void => {
  vi.mocked(ctx.api.feedsApi.itemsOrder).mockResolvedValueOnce(
    feedOrder(items, B)
  );
};

export const openEmptyScope = async (
  scope: Exclude<
    Parameters<StateModule['loadScopeFirstPage']>[0],
    { kind: 'all' | 'folder' }
  >,
  unread = false
): Promise<void> => {
  if (scope.kind === 'later') {
    vi.mocked(ctx.api.savedPagesApi.order).mockResolvedValueOnce({
      ids: [],
      boundary: B,
    });
  } else {
    queuePage();
  }

  await state.loadScopeFirstPage(scope, unread);
  solid.flush();
};

export const queueEmptyFeed = async (feedId: string): Promise<void> => {
  ctx.queueSidebar({ feeds: [makeFeed({ id: feedId })] });
  await state.refreshSidebar();
  solid.flush();

  await openEmptyScope({ kind: 'feed', feedId });
};

const queueReloadResponses = (feed: Feed, items: Array<FeedItem>): void => {
  ctx.queueSidebar({ feeds: [feed] });
  queuePage(items);
};

export const queueRefreshedReload = (feedId: string, itemId: string) => {
  const refreshed = refreshedFeed(feedId);
  vi.mocked(ctx.api.feedsApi.list).mockResolvedValueOnce([refreshed]);
  const sidebar = deferSidebar(ctx.api, { feeds: [refreshed] });
  queuePage([makeItem({ id: itemId, feedId })]);

  return sidebar;
};

export const startWait = (feedId = uuid(1001)) => {
  const controller = new AbortController();
  const poll = state.reloadAfterFirstRefresh(feedId, controller.signal);
  let done = false;
  const finish = async () => {
    await poll;
    done = true;
  };
  void finish();

  return { controller, poll, isDone: () => done };
};

export const expectReloaded = (
  previousSnapshots: number,
  feedId: string,
  itemId: string,
  unread = false
): void => {
  const order = vi.mocked(ctx.api.feedsApi.itemsOrder);
  expect(snapshotCalls()).toBe(previousSnapshots + 1);
  expect(order).toHaveBeenLastCalledWith(feedId, { unread });
  expect(state.rowIds()).toEqual([itemId]);
};

export const expectStopped = (
  feeds: number,
  snapshots: number,
  sidebar: ReturnType<typeof sidebarCalls>
): void => {
  expect(feedListCalls()).toBe(feeds);
  expect(snapshotCalls()).toBe(snapshots);
  expect(sidebarCalls()).toEqual(sidebar);
  expect(state.rowIds()).toHaveLength(0);
};

export const startInFlightPoll = async (itemId: string) => {
  await queueEmptyFeed(uuid(1001));
  const feeds = feedListCalls();
  const snapshots = snapshotCalls();
  const sidebar = sidebarCalls();
  const listRequest = deferResult(ctx.api.feedsApi.list);
  const refreshed = refreshedFeed(uuid(1001));
  queueReloadResponses(refreshed, [
    makeItem({ id: itemId, feedId: uuid(1001) }),
  ]);
  const { controller, poll } = startWait(uuid(1001));
  await vi.advanceTimersByTimeAsync(2000);
  expect(feedListCalls()).toBe(feeds + 1);
  expect(snapshotCalls()).toBe(snapshots);
  const finish = async () => {
    listRequest.resolve([refreshed]);
    await poll;
    solid.flush();
    expectStopped(feeds + 1, snapshots, sidebar);
  };

  return { controller, finish };
};
