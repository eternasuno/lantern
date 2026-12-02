import { afterEach, beforeEach, expect, vi } from 'vitest';
import type { Feed, FeedItem } from '../../src/api';
import { deferApiResult } from './library-api-mocks';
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

export const firstRefreshCalls = () => {
  const { feedsApi, foldersApi, savedPagesApi } = ctx.api;
  const methods = {
    listFeeds: feedsApi.list,
    listFolders: foldersApi.list,
    feedCounts: feedsApi.unreadCounts,
    savedCount: savedPagesApi.unreadCount,
    feedOrder: feedsApi.itemsOrder,
    savedOrder: savedPagesApi.order,
  };

  return Object.entries(methods)
    .flatMap(([method, fn]) =>
      vi.mocked(fn).mock.invocationCallOrder.map((order) => ({ method, order }))
    )
    .sort((a, b) => a.order - b.order);
};

export const callCount = (): number => firstRefreshCalls().length;

export const feedListCalls = (since: number): number =>
  firstRefreshCalls()
    .slice(since)
    .filter(({ method }) => method === 'listFeeds').length;

export const refreshedFeed = (id: string): Feed =>
  makeFeed({ id, updatedAt: '2026-11-19T00:00:00Z' });

export const B = '019363b8-0000-7000-8000-000000000001';
export const queuePage = (items: Array<FeedItem> = []): void => {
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
): Promise<number> => {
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

  return callCount();
};

export const queueEmptyFeed = async (feedId: string): Promise<number> => {
  ctx.queueSidebar({ feeds: [makeFeed({ id: feedId })] });
  await state.refreshSidebar();
  solid.flush();

  return openEmptyScope({ kind: 'feed', feedId });
};

const queueReloadResponses = (feed: Feed, items: Array<FeedItem>): void => {
  ctx.queueSidebar({ feeds: [feed] });
  queuePage(items);
};

export const queueRefreshedReload = (feedId: string, itemId: string): void => {
  const refreshed = refreshedFeed(feedId);
  vi.mocked(ctx.api.feedsApi.list).mockResolvedValueOnce([refreshed]);
  queueReloadResponses(refreshed, [makeItem({ id: itemId, feedId })]);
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
  listIndex: number,
  feedId: string,
  itemId: string,
  unread = false
): void => {
  const order = vi.mocked(ctx.api.feedsApi.itemsOrder);
  expect(firstRefreshCalls()[listIndex]?.order).toBe(
    order.mock.invocationCallOrder.at(-1)
  );
  expect(order).toHaveBeenLastCalledWith(feedId, { unread });
  expect(state.rowIds()).toEqual([itemId]);
};

export const expectStopped = (expectedCalls: number): void => {
  expect(callCount()).toBe(expectedCalls);
  expect(state.rowIds()).toHaveLength(0);
};

export const startInFlightPoll = async (itemId: string) => {
  const before = await queueEmptyFeed(uuid(1001));
  const listRequest = deferApiResult(ctx.api.feedsApi.list);
  const refreshed = refreshedFeed(uuid(1001));
  queueReloadResponses(refreshed, [
    makeItem({ id: itemId, feedId: uuid(1001) }),
  ]);
  const { controller, poll } = startWait(uuid(1001));
  await vi.advanceTimersByTimeAsync(2000);
  expect(callCount()).toBe(before + 1);
  expect(firstRefreshCalls()[before]?.method).toBe('listFeeds');
  const finish = async () => {
    listRequest.resolve([refreshed]);
    await poll;
    solid.flush();
    expectStopped(before + 1);
  };

  return { controller, finish };
};
