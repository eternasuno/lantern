import { expect, it, vi } from 'vitest';
import { deferApiResult } from './support/library-api-mocks';
import {
  B,
  callCount,
  ctx,
  expectReloaded,
  expectStopped,
  feedListCalls,
  firstRefreshCalls,
  openEmptyScope,
  queueEmptyFeed,
  queuePage,
  queueRefreshedReload,
  refreshedFeed,
  startInFlightPoll,
  startWait,
  unmountLibrary,
} from './support/library-first-refresh-mocks';
import { makeFeed, makeItem, uuid } from './support/state-fixture';

it('reloads the feed list once the feed finishes refreshing on the 2nd poll', async () => {
  const before = await queueEmptyFeed(uuid(1001));
  vi.mocked(ctx.api.feedsApi.list).mockResolvedValueOnce([
    makeFeed({ id: uuid(1001) }),
  ]);
  queueRefreshedReload(uuid(1001), uuid(1007));

  const { poll } = startWait(uuid(1001));
  await vi.advanceTimersByTimeAsync(2000);
  expect(callCount()).toBe(before + 1);

  await vi.advanceTimersByTimeAsync(2000);
  await poll;
  ctx.solid.flush();

  expect(firstRefreshCalls()[before]?.method).toBe('listFeeds');
  expect(firstRefreshCalls()[before + 1]?.method).toBe('listFeeds');
  expectReloaded(before + 6, uuid(1001), uuid(1007));
});

it('retries after a failed feedsApi.list request and reloads when the next succeeds', async () => {
  const before = await queueEmptyFeed(uuid(1001));
  vi.mocked(ctx.api.feedsApi.list).mockRejectedValueOnce(
    new ctx.api.ApiError('NetworkError', 0)
  );
  queueRefreshedReload(uuid(1001), uuid(1008));

  const { poll } = startWait(uuid(1001));
  await vi.advanceTimersByTimeAsync(2000);
  expect(callCount()).toBe(before + 1);

  await vi.advanceTimersByTimeAsync(2000);
  await poll;
  ctx.solid.flush();

  expect(firstRefreshCalls()[before]?.method).toBe('listFeeds');
  expect(firstRefreshCalls()[before + 1]?.method).toBe('listFeeds');
  expectReloaded(before + 6, uuid(1001), uuid(1008));
});

it('stops without further polling or reloading when aborted before the next tick', async () => {
  const before = await queueEmptyFeed(uuid(1001));
  vi.mocked(ctx.api.feedsApi.list).mockResolvedValueOnce([
    makeFeed({ id: uuid(1001) }),
  ]);
  queueRefreshedReload(uuid(1001), uuid(1009));

  const { controller, poll } = startWait(uuid(1001));
  await vi.advanceTimersByTimeAsync(2000);
  expect(callCount()).toBe(before + 1);

  controller.abort();
  await vi.advanceTimersByTimeAsync(2000);
  await poll;
  ctx.solid.flush();

  expectStopped(before + 1);
});

it('stops without reloading when aborted while feedsApi.list is in flight', async () => {
  const { controller, finish } = await startInFlightPoll(uuid(1040));
  controller.abort();
  await finish();
});

it('stops without reloading when aborted while refreshSidebar is in flight', async () => {
  const before = await queueEmptyFeed(uuid(1001));
  const refreshed = refreshedFeed(uuid(1001));
  vi.mocked(ctx.api.feedsApi.list).mockResolvedValueOnce([refreshed]);
  const sidebarRequest = deferApiResult(ctx.api.feedsApi.list);
  vi.mocked(ctx.api.foldersApi.list).mockResolvedValueOnce([]);
  vi.mocked(ctx.api.feedsApi.unreadCounts).mockResolvedValueOnce({
    items: [],
    boundary: B,
  });
  vi.mocked(ctx.api.savedPagesApi.unreadCount).mockResolvedValueOnce({
    count: 0,
    boundary: B,
  });
  queuePage([makeItem({ id: uuid(1010), feedId: uuid(1001) })]);

  const { controller, poll } = startWait(uuid(1001));
  await vi.advanceTimersByTimeAsync(2000);
  expect(callCount()).toBe(before + 5);

  controller.abort();
  sidebarRequest.resolve([refreshed]);
  await poll;
  ctx.solid.flush();
  expectStopped(before + 5);
});

it('stops without reloading when a successful list does not contain the feed', async () => {
  const before = await queueEmptyFeed(uuid(1001));
  vi.mocked(ctx.api.feedsApi.list).mockResolvedValueOnce([
    makeFeed({ id: uuid(1016) }),
  ]);
  queueRefreshedReload(uuid(1001), uuid(1060));

  const { poll } = startWait(uuid(1001));
  await vi.advanceTimersByTimeAsync(2000);
  await poll;
  await vi.advanceTimersByTimeAsync(2000);
  ctx.solid.flush();

  expect(firstRefreshCalls()[before]?.method).toBe('listFeeds');
  expectStopped(before + 1);
});

it('stops without polling feedsApi.list when the library unmounts before the tick', async () => {
  const before = await queueEmptyFeed(uuid(1001));
  queueRefreshedReload(uuid(1001), uuid(1070));

  const { isDone } = startWait(uuid(1001));
  unmountLibrary();

  await vi.advanceTimersByTimeAsync(4000);
  ctx.solid.flush();

  expect(isDone()).toBe(true);
  expect(feedListCalls(before)).toBe(0);
  expectStopped(before);
});

it('stops without refreshing sidebar or reloading when unmounted while feedsApi.list is in flight', async () => {
  const { finish } = await startInFlightPoll(uuid(1110));
  unmountLibrary();
  await finish();
});

it('skips ticks on another scope and polls once the empty feed opens', async () => {
  ctx.queueSidebar({ feeds: [makeFeed({ id: uuid(1001) })] });
  await ctx.state.refreshSidebar();
  const beforeLater = await openEmptyScope({ kind: 'later' });

  const { poll, isDone } = startWait(uuid(1001));
  await vi.advanceTimersByTimeAsync(4000);
  expect(isDone()).toBe(false);
  expect(feedListCalls(beforeLater)).toBe(0);

  const afterOpen = await openEmptyScope({ kind: 'feed', feedId: uuid(1001) });
  queueRefreshedReload(uuid(1001), uuid(1023));

  await vi.advanceTimersByTimeAsync(2000);
  await poll;
  ctx.solid.flush();

  expect(feedListCalls(afterOpen)).toBe(2);
  expect(firstRefreshCalls()[afterOpen]?.method).toBe('listFeeds');
  expectReloaded(afterOpen + 5, uuid(1001), uuid(1023));
});

it('stops polling once another scope opens after the feed was viewed', async () => {
  const before = await queueEmptyFeed(uuid(1001));
  vi.mocked(ctx.api.feedsApi.list).mockResolvedValueOnce([
    makeFeed({ id: uuid(1001) }),
  ]);

  const { isDone } = startWait(uuid(1001));
  await vi.advanceTimersByTimeAsync(2000);
  expect(feedListCalls(before)).toBe(1);

  const afterLeave = await openEmptyScope({ kind: 'later' });
  queueRefreshedReload(uuid(1001), uuid(1090));

  await vi.advanceTimersByTimeAsync(4000);
  ctx.solid.flush();

  expect(isDone()).toBe(true);
  expect(feedListCalls(afterLeave)).toBe(0);
  expectStopped(afterLeave);
});

it('keeps polling after toggling unread on the same feed and reloads when refreshed', async () => {
  const before = await queueEmptyFeed(uuid(1001));
  vi.mocked(ctx.api.feedsApi.list).mockResolvedValueOnce([
    makeFeed({ id: uuid(1001) }),
  ]);

  const { poll } = startWait(uuid(1001));
  await vi.advanceTimersByTimeAsync(2000);
  expect(feedListCalls(before)).toBe(1);

  const afterToggle = await openEmptyScope(
    { kind: 'feed', feedId: uuid(1001) },
    true
  );
  queueRefreshedReload(uuid(1001), uuid(1024));

  await vi.advanceTimersByTimeAsync(2000);
  await poll;
  ctx.solid.flush();

  expect(feedListCalls(afterToggle)).toBe(2);
  expect(firstRefreshCalls()[afterToggle]?.method).toBe('listFeeds');
  expectReloaded(afterToggle + 5, uuid(1001), uuid(1024), true);
});

it('aborts the earlier wait so only one poll stream runs', async () => {
  const beforeA = await queueEmptyFeed(uuid(1005));
  ctx.state.startFirstRefreshWait(uuid(1005));
  ctx.state.startFirstRefreshWait(uuid(1006));

  await vi.advanceTimersByTimeAsync(2000);
  expect(feedListCalls(beforeA)).toBe(0);

  const afterOpenB = await openEmptyScope({ kind: 'feed', feedId: uuid(1006) });
  vi.mocked(ctx.api.feedsApi.list).mockResolvedValueOnce([
    makeFeed({ id: uuid(1006) }),
  ]);
  queueRefreshedReload(uuid(1006), uuid(1025));

  await vi.advanceTimersByTimeAsync(2000);
  expect(feedListCalls(afterOpenB)).toBe(1);

  await vi.advanceTimersByTimeAsync(2000);
  await Promise.resolve();
  ctx.solid.flush();

  expect(feedListCalls(afterOpenB)).toBe(3);
  expectReloaded(afterOpenB + 6, uuid(1006), uuid(1025));
});
