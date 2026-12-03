import { expect, it, vi } from 'vitest';
import { deferResult } from './support/d-state-mocks';
import {
  ctx,
  feed,
  feedItem,
  folder,
  initialBoundary,
  liveBoundary,
  settle,
  snapshot,
  startLiveRequest,
} from './support/library-live-fixture';
import { feedOrder, makeItem, uuid } from './support/state-fixture';

it('discards a response after a folder move and overlays the pending move on the next snapshot', async () => {
  vi.mocked(ctx.api.foldersApi.itemsOrder).mockResolvedValueOnce(
    feedOrder([feedItem], initialBoundary)
  );
  await ctx.state.loadScopeFirstPage(folder, false);
  const stale = startLiveRequest(ctx.api.foldersApi.itemsOrder);
  const move = deferResult(ctx.api.feedsApi.moveToFolder);
  ctx.queueSidebar();
  const moving = ctx.state.moveFeedToFolder(feed, null);
  stale.resolve(feedOrder([feedItem], liveBoundary));
  await settle();
  expect(ctx.state.listBoundary()).toBe(initialBoundary);
  expect(ctx.state.rowIds()).toEqual([]);

  const fresh = startLiveRequest(ctx.api.foldersApi.itemsOrder);
  const remaining = makeItem({ id: uuid(23), feedId: uuid(24) });
  fresh.resolve(feedOrder([feedItem, remaining], liveBoundary));
  await settle();
  expect(ctx.state.listBoundary()).toBe(liveBoundary);
  expect(snapshot.snapshotIds()).toEqual([feedItem.id, remaining.id]);
  expect(ctx.state.rowIds()).toEqual([remaining.id]);

  move.resolve(undefined);
  await moving;
});

it('shows a feed moved back remotely after the local move has settled', async () => {
  vi.mocked(ctx.api.foldersApi.itemsOrder).mockResolvedValueOnce(
    feedOrder([feedItem], initialBoundary)
  );
  await ctx.state.loadScopeFirstPage(folder, false);
  vi.mocked(ctx.api.feedsApi.moveToFolder).mockResolvedValueOnce(undefined);
  await ctx.state.moveFeedToFolder(feed, null);
  expect(ctx.state.rowIds()).toEqual([]);

  const fresh = startLiveRequest(ctx.api.foldersApi.itemsOrder);
  fresh.resolve(feedOrder([feedItem], liveBoundary));
  await settle();

  expect(ctx.state.listBoundary()).toBe(liveBoundary);
  expect(ctx.state.rowIds()).toEqual([feedItem.id]);
});

it('discards a live folder response dispatched before the pending move settled', async () => {
  vi.mocked(ctx.api.foldersApi.itemsOrder).mockResolvedValueOnce(
    feedOrder([feedItem], initialBoundary)
  );
  await ctx.state.loadScopeFirstPage(folder, false);
  const move = deferResult(ctx.api.feedsApi.moveToFolder);
  const moving = ctx.state.moveFeedToFolder(feed, null);
  const stale = startLiveRequest(ctx.api.foldersApi.itemsOrder);
  move.resolve(undefined);
  await moving;
  expect(ctx.state.rowIds()).toEqual([]);

  stale.resolve(feedOrder([feedItem], liveBoundary));
  await settle();

  expect(ctx.state.listBoundary()).toBe(initialBoundary);
  expect(ctx.state.rowIds()).toEqual([]);
});
