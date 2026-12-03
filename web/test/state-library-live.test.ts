import { expect, it, vi } from 'vitest';
import { deferResult } from './support/d-state-mocks';
import {
  ctx,
  first,
  initialBoundary,
  later,
  liveBoundary,
  loadLater,
  readWindow,
  second,
  settle,
  snapshot,
  startLiveRequest,
  third,
} from './support/library-live-fixture';
import { requireArticle, savedOrder } from './support/state-fixture';
import { deferViewTransitions } from './support/view-transition';

it('replaces IDs in server order on a periodic tick and refetches the cached window once', async () => {
  await loadLater();
  await readWindow([second, first]);
  const generation = snapshot.requestState.generation;
  const revision = snapshot.listRevision();
  vi.mocked(ctx.api.savedPagesApi.order).mockResolvedValueOnce(
    savedOrder([third, first], liveBoundary)
  );
  ctx.queueSidebar();
  vi.mocked(ctx.api.savedPagesApi.byIds).mockResolvedValueOnce({
    items: [third, { ...first, read: true }],
  });
  await vi.advanceTimersByTimeAsync(60_000);

  expect(ctx.state.rowIds()).toEqual([third.id, first.id]);
  expect(ctx.state.listBoundary()).toBe(liveBoundary);
  expect(snapshot.requestState.generation).toBe(generation);
  expect(snapshot.listRevision()).toBe(revision + 1);
  expect(ctx.state.snapshotLoading()).toBe(false);
  await vi.waitFor(() =>
    expect(ctx.state.articleById(first.id)?.read).toBe(true)
  );
  expect(ctx.api.savedPagesApi.byIds).toHaveBeenCalledTimes(2);
  expect(ctx.api.savedPagesApi.byIds).toHaveBeenNthCalledWith(
    2,
    [third.id, first.id],
    expect.anything()
  );
});

it('updates the boundary and refetches content when IDs are identical, preserving array identity and revision', async () => {
  await loadLater();
  await readWindow([second, first]);
  const ids = snapshot.snapshotIds();
  const keys = ctx.state.rowIds();
  const revision = snapshot.listRevision();
  const pending = startLiveRequest(ctx.api.savedPagesApi.order);
  vi.mocked(ctx.api.savedPagesApi.byIds).mockResolvedValueOnce({
    items: [second, first],
  });
  pending.resolve(savedOrder([second, first], liveBoundary));
  await settle();

  expect(ctx.state.listBoundary()).toBe(liveBoundary);
  expect(snapshot.snapshotIds()).toBe(ids);
  expect(ctx.state.rowIds()).toBe(keys);
  expect(snapshot.listRevision()).toBe(revision);
  expect(ctx.api.savedPagesApi.byIds).toHaveBeenCalledTimes(2);
});

it('keeps the routed read article under the unread filter and drops it once another article is routed (LIB-FILTER-1)', async () => {
  ctx.state.setRouteArticleId(second.id);
  try {
    await loadLater(true);
    await readWindow([second, first]);
    vi.mocked(ctx.api.savedPagesApi.getById).mockResolvedValueOnce(second);
    vi.mocked(ctx.api.savedPagesApi.setRead).mockResolvedValueOnce(undefined);
    ctx.queueSidebar();
    await ctx.state.openArticleByRoute(later, second.id);
    await settle();
    expect(ctx.state.openArticle()?.read).toBe(true);

    const kept = startLiveRequest(ctx.api.savedPagesApi.order);
    vi.mocked(ctx.api.savedPagesApi.byIds).mockResolvedValueOnce({
      items: [second, first],
    });
    kept.resolve(savedOrder([second, first], liveBoundary));
    await settle();

    const order = vi.mocked(ctx.api.savedPagesApi.order);
    expect(order.mock.calls).toEqual([
      [{ unread: true, keep: second.id }],
      [{ unread: true, keep: second.id }],
    ]);
    expect(ctx.state.rowIds()).toEqual([second.id, first.id]);
    expect(ctx.state.adjacentArticleIds()).toEqual({
      prevId: null,
      nextId: first.id,
    });

    ctx.state.setRouteArticleId(first.id);
    const dropped = startLiveRequest(ctx.api.savedPagesApi.order);
    vi.mocked(ctx.api.savedPagesApi.byIds).mockResolvedValueOnce({
      items: [first],
    });
    dropped.resolve(savedOrder([first], liveBoundary));
    await settle();

    expect(ctx.api.savedPagesApi.order).toHaveBeenNthCalledWith(3, {
      unread: true,
      keep: first.id,
    });
    expect(ctx.state.rowIds()).toEqual([first.id]);
  } finally {
    ctx.state.setRouteArticleId(null);
  }
});

it('keeps a local read intent that arrives during the refreshed content request', async () => {
  await loadLater();
  await readWindow([second, first]);
  const pending = startLiveRequest(ctx.api.savedPagesApi.order);
  const content = deferResult(ctx.api.savedPagesApi.byIds);
  pending.resolve(savedOrder([second, first], liveBoundary));
  await settle();
  expect(ctx.api.savedPagesApi.byIds).toHaveBeenCalledTimes(2);

  const write = deferResult(ctx.api.savedPagesApi.setRead);
  const toggle = ctx.state.toggleArticleRead(
    requireArticle(ctx.state, first.id),
    true
  );
  content.resolve({ items: [{ ...first, title: 'Refreshed' }, second] });
  await settle();
  expect(ctx.state.articleById(first.id)).toMatchObject({
    title: 'Refreshed',
    read: true,
  });
  expect(ctx.api.savedPagesApi.byIds).toHaveBeenCalledTimes(2);

  ctx.queueSidebar();
  write.resolve(undefined);
  await toggle;
  await settle();
});

it('ignores an omission from an older content request once the live snapshot is accepted', async () => {
  await loadLater();
  const olderWindow = deferResult(ctx.api.savedPagesApi.byIds);
  ctx.state.requestWindow({ start: 0, end: 1 });
  const pending = startLiveRequest(ctx.api.savedPagesApi.order);
  pending.resolve(savedOrder([third, first], liveBoundary));
  await settle();
  expect(ctx.state.listBoundary()).toBe(liveBoundary);

  vi.mocked(ctx.api.savedPagesApi.byIds).mockResolvedValueOnce({
    items: [third, first],
  });
  olderWindow.resolve({ items: [second] });
  await settle();
  expect(ctx.state.rowIds()).toEqual([third.id, first.id]);
  await vi.waitFor(() =>
    expect(ctx.state.articleById(first.id)?.id).toBe(first.id)
  );
  expect(ctx.api.savedPagesApi.byIds).toHaveBeenCalledTimes(2);
});

it('keeps a failed live snapshot silent and retries on the next tick', async () => {
  await loadLater();
  const pending = startLiveRequest(ctx.api.savedPagesApi.order);
  pending.reject(new ctx.api.ApiError('SavedPageRepositoryError', 500));
  await settle();

  expect(ctx.state.listBoundary()).toBe(initialBoundary);
  expect(ctx.state.rowIds()).toEqual([second.id, first.id]);
  expect(ctx.state.snapshotError()).toBeNull();
  expect(ctx.state.windowError()).toBeNull();
  expect(ctx.ui.currentToast()).toBeNull();

  const retry = startLiveRequest(ctx.api.savedPagesApi.order);
  retry.resolve(savedOrder([third], liveBoundary));
  await settle();
  expect(ctx.state.rowIds()).toEqual([third.id]);
});

const deferLiveTransitions = () =>
  deferViewTransitions(ctx.ui, async () => {
    await vi.advanceTimersByTimeAsync(1);
  });

it('commits a changed live snapshot inside a list transition', async () => {
  await loadLater();
  await readWindow([second, first]);
  const { transition, restore } = deferLiveTransitions();
  try {
    const pending = startLiveRequest(ctx.api.savedPagesApi.order);
    pending.resolve(savedOrder([third, first], liveBoundary));
    await settle();
    expect(ctx.state.rowIds()).toEqual([second.id, first.id]);

    vi.mocked(ctx.api.savedPagesApi.byIds).mockResolvedValueOnce({
      items: [third, first],
    });
    await transition.runUpdate();
    await settle();
    expect(ctx.state.rowIds()).toEqual([third.id, first.id]);
    expect(ctx.state.listBoundary()).toBe(liveBoundary);
    await vi.waitFor(() =>
      expect(ctx.api.savedPagesApi.byIds).toHaveBeenCalledTimes(2)
    );
  } finally {
    restore();
  }
});

it('discards a live snapshot whose guards change before the transition update runs', async () => {
  await loadLater();
  await readWindow([second, first]);
  const { transition, restore } = deferLiveTransitions();
  try {
    const pending = startLiveRequest(ctx.api.savedPagesApi.order);
    pending.resolve(savedOrder([third, first], liveBoundary));
    await settle();
    expect(transition.started).toBe(1);

    snapshot.invalidateLiveSnapshot();
    ctx.solid.flush();
    await transition.runUpdate();
    await settle();
    expect(ctx.state.rowIds()).toEqual([second.id, first.id]);
    expect(ctx.state.listBoundary()).toBe(initialBoundary);
    expect(ctx.api.savedPagesApi.byIds).toHaveBeenCalledTimes(1);
  } finally {
    restore();
  }
});

it('discards a live snapshot requested with the previous routed article (LIB-FILTER-1)', async () => {
  ctx.state.setRouteArticleId(second.id);
  try {
    await loadLater(true);
    await readWindow([second, first]);
    const pending = startLiveRequest(ctx.api.savedPagesApi.order);
    ctx.state.setRouteArticleId(first.id);
    pending.resolve(savedOrder([first], liveBoundary));
    await settle();

    expect(ctx.api.savedPagesApi.order).toHaveBeenNthCalledWith(2, {
      unread: true,
      keep: second.id,
    });
    expect(ctx.state.rowIds()).toEqual([second.id, first.id]);
    expect(ctx.state.listBoundary()).toBe(initialBoundary);
  } finally {
    ctx.state.setRouteArticleId(null);
  }
});
