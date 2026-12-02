import { expect, it, vi } from 'vitest';
import {
  ctx,
  expectReloaded,
  expectStopped,
  feedListCalls,
  openEmptyScope,
  queueEmptyFeed,
  queueRefreshedReload,
  sidebarCalls,
  snapshotCalls,
  startInFlightPoll,
  startWait,
  unmountLibrary,
} from './support/library-first-refresh-mocks';
import { makeFeed, uuid } from './support/state-fixture';

it('reloads the feed list once the feed finishes refreshing on the 2nd poll', async () => {
  await queueEmptyFeed(uuid(1001));
  const feeds = feedListCalls();
  const snapshots = snapshotCalls();
  vi.mocked(ctx.api.feedsApi.list).mockResolvedValueOnce([
    makeFeed({ id: uuid(1001) }),
  ]);
  const sidebar = queueRefreshedReload(uuid(1001), uuid(1007));

  const { poll } = startWait(uuid(1001));
  await vi.advanceTimersByTimeAsync(2000);
  expect(feedListCalls()).toBe(feeds + 1);
  expect(snapshotCalls()).toBe(snapshots);

  await vi.advanceTimersByTimeAsync(2000);
  expect(feedListCalls()).toBe(feeds + 3);
  expect(snapshotCalls()).toBe(snapshots);
  sidebar.resolve();
  await poll;
  ctx.solid.flush();

  expectReloaded(snapshots, uuid(1001), uuid(1007));
});

it('retries after a failed feedsApi.list request and reloads when the next succeeds', async () => {
  await queueEmptyFeed(uuid(1001));
  const feeds = feedListCalls();
  const snapshots = snapshotCalls();
  vi.mocked(ctx.api.feedsApi.list).mockRejectedValueOnce(
    new ctx.api.ApiError('NetworkError', 0)
  );
  const sidebar = queueRefreshedReload(uuid(1001), uuid(1008));

  const { poll } = startWait(uuid(1001));
  await vi.advanceTimersByTimeAsync(2000);
  expect(feedListCalls()).toBe(feeds + 1);
  expect(snapshotCalls()).toBe(snapshots);

  await vi.advanceTimersByTimeAsync(2000);
  expect(feedListCalls()).toBe(feeds + 3);
  expect(snapshotCalls()).toBe(snapshots);
  sidebar.resolve();
  await poll;
  ctx.solid.flush();

  expectReloaded(snapshots, uuid(1001), uuid(1008));
});

it('stops without further polling or reloading when aborted before the next tick', async () => {
  await queueEmptyFeed(uuid(1001));
  const feeds = feedListCalls();
  const snapshots = snapshotCalls();
  vi.mocked(ctx.api.feedsApi.list).mockResolvedValueOnce([
    makeFeed({ id: uuid(1001) }),
  ]);
  const sidebar = sidebarCalls();
  queueRefreshedReload(uuid(1001), uuid(1009));

  const { controller, poll } = startWait(uuid(1001));
  await vi.advanceTimersByTimeAsync(2000);
  expect(feedListCalls()).toBe(feeds + 1);
  expect(snapshotCalls()).toBe(snapshots);

  controller.abort();
  await vi.advanceTimersByTimeAsync(2000);
  await poll;
  ctx.solid.flush();

  expectStopped(feeds + 1, snapshots, sidebar);
});

it('stops without reloading when aborted while feedsApi.list is in flight', async () => {
  const { controller, finish } = await startInFlightPoll(uuid(1040));
  controller.abort();
  await finish();
});

it('stops without reloading when aborted while refreshSidebar is in flight', async () => {
  await queueEmptyFeed(uuid(1001));
  const feeds = feedListCalls();
  const snapshots = snapshotCalls();
  const sidebar = queueRefreshedReload(uuid(1001), uuid(1010));

  const { controller, poll } = startWait(uuid(1001));
  await vi.advanceTimersByTimeAsync(2000);
  expect(feedListCalls()).toBe(feeds + 2);
  expect(snapshotCalls()).toBe(snapshots);

  const pendingSidebarCalls = sidebarCalls();
  controller.abort();
  sidebar.resolve();
  await poll;
  ctx.solid.flush();
  expectStopped(feeds + 2, snapshots, pendingSidebarCalls);
});

it('stops without reloading when a successful list does not contain the feed', async () => {
  await queueEmptyFeed(uuid(1001));
  const feeds = feedListCalls();
  const snapshots = snapshotCalls();
  vi.mocked(ctx.api.feedsApi.list).mockResolvedValueOnce([
    makeFeed({ id: uuid(1016) }),
  ]);
  const sidebar = sidebarCalls();
  queueRefreshedReload(uuid(1001), uuid(1060));

  const { poll } = startWait(uuid(1001));
  await vi.advanceTimersByTimeAsync(2000);
  await poll;
  await vi.advanceTimersByTimeAsync(2000);
  ctx.solid.flush();

  expectStopped(feeds + 1, snapshots, sidebar);
});

it('stops without polling feedsApi.list when the library unmounts before the tick', async () => {
  await queueEmptyFeed(uuid(1001));
  const feeds = feedListCalls();
  const snapshots = snapshotCalls();
  const sidebar = sidebarCalls();
  queueRefreshedReload(uuid(1001), uuid(1070));

  const { isDone } = startWait(uuid(1001));
  unmountLibrary();

  await vi.advanceTimersByTimeAsync(4000);
  ctx.solid.flush();

  expect(isDone()).toBe(true);
  expectStopped(feeds, snapshots, sidebar);
});

it('stops without refreshing sidebar or reloading when unmounted while feedsApi.list is in flight', async () => {
  const { finish } = await startInFlightPoll(uuid(1110));
  unmountLibrary();
  await finish();
});

it('skips ticks on another scope and polls once the empty feed opens', async () => {
  ctx.queueSidebar({ feeds: [makeFeed({ id: uuid(1001) })] });
  await ctx.state.refreshSidebar();
  await openEmptyScope({ kind: 'later' });
  const feeds = feedListCalls();

  const { poll, isDone } = startWait(uuid(1001));
  await vi.advanceTimersByTimeAsync(4000);
  expect(isDone()).toBe(false);
  expect(feedListCalls()).toBe(feeds);

  await openEmptyScope({ kind: 'feed', feedId: uuid(1001) });
  const snapshots = snapshotCalls();
  const sidebar = queueRefreshedReload(uuid(1001), uuid(1023));

  await vi.advanceTimersByTimeAsync(2000);
  expect(feedListCalls()).toBe(feeds + 2);
  expect(snapshotCalls()).toBe(snapshots);
  sidebar.resolve();
  await poll;
  ctx.solid.flush();

  expectReloaded(snapshots, uuid(1001), uuid(1023));
});

it('stops polling once another scope opens after the feed was viewed', async () => {
  await queueEmptyFeed(uuid(1001));
  const feeds = feedListCalls();
  const snapshots = snapshotCalls();
  vi.mocked(ctx.api.feedsApi.list).mockResolvedValueOnce([
    makeFeed({ id: uuid(1001) }),
  ]);

  const { isDone } = startWait(uuid(1001));
  await vi.advanceTimersByTimeAsync(2000);
  expect(feedListCalls()).toBe(feeds + 1);
  expect(snapshotCalls()).toBe(snapshots);

  await openEmptyScope({ kind: 'later' });
  const laterSnapshots = snapshotCalls();
  const sidebar = sidebarCalls();
  queueRefreshedReload(uuid(1001), uuid(1090));

  await vi.advanceTimersByTimeAsync(4000);
  ctx.solid.flush();

  expect(isDone()).toBe(true);
  expectStopped(feeds + 1, laterSnapshots, sidebar);
});

it('keeps polling after toggling unread on the same feed and reloads when refreshed', async () => {
  await queueEmptyFeed(uuid(1001));
  const feeds = feedListCalls();
  const snapshots = snapshotCalls();
  vi.mocked(ctx.api.feedsApi.list).mockResolvedValueOnce([
    makeFeed({ id: uuid(1001) }),
  ]);

  const { poll } = startWait(uuid(1001));
  await vi.advanceTimersByTimeAsync(2000);
  expect(feedListCalls()).toBe(feeds + 1);
  expect(snapshotCalls()).toBe(snapshots);

  await openEmptyScope({ kind: 'feed', feedId: uuid(1001) }, true);
  const unreadSnapshots = snapshotCalls();
  const sidebar = queueRefreshedReload(uuid(1001), uuid(1024));

  await vi.advanceTimersByTimeAsync(2000);
  expect(feedListCalls()).toBe(feeds + 3);
  expect(snapshotCalls()).toBe(unreadSnapshots);
  sidebar.resolve();
  await poll;
  ctx.solid.flush();

  expectReloaded(unreadSnapshots, uuid(1001), uuid(1024), true);
});

it('aborts the earlier wait so only one poll stream runs', async () => {
  await queueEmptyFeed(uuid(1005));
  const feeds = feedListCalls();
  ctx.state.startFirstRefreshWait(uuid(1005));
  ctx.state.startFirstRefreshWait(uuid(1006));

  await vi.advanceTimersByTimeAsync(2000);
  expect(feedListCalls()).toBe(feeds);

  await openEmptyScope({ kind: 'feed', feedId: uuid(1006) });
  const snapshots = snapshotCalls();
  vi.mocked(ctx.api.feedsApi.list).mockResolvedValueOnce([
    makeFeed({ id: uuid(1006) }),
  ]);
  const sidebar = queueRefreshedReload(uuid(1006), uuid(1025));

  await vi.advanceTimersByTimeAsync(2000);
  expect(feedListCalls()).toBe(feeds + 1);
  expect(snapshotCalls()).toBe(snapshots);

  await vi.advanceTimersByTimeAsync(2000);
  expect(feedListCalls()).toBe(feeds + 3);
  expect(snapshotCalls()).toBe(snapshots);
  sidebar.resolve();
  await vi.advanceTimersByTimeAsync(0);
  ctx.solid.flush();

  expectReloaded(snapshots, uuid(1006), uuid(1025));
});
