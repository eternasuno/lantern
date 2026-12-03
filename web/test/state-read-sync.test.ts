import { beforeEach, expect, it, vi } from 'vitest';
import type { BarrierTarget, ReadBarrier } from '../src/state/read-sync';
import { deferResult } from './support/d-state-mocks';
import { mockSidebar } from './support/mark-all-mocks';
import {
  createStateTestContext,
  makeFeed,
  makePage,
  requireArticle,
  uuid,
} from './support/state-fixture';

const ctx = createStateTestContext();
let readSync: typeof import('../src/state/read-sync');

beforeEach(async () => {
  await ctx.reset();
  readSync = await import('../src/state/read-sync');
});

const loadPages = async (
  items: Array<ReturnType<typeof makePage>>
): Promise<void> => {
  await ctx.queueLoadedLibrary({
    scope: { kind: 'later' },
    items,
    feeds: [],
    saved: items.filter((item) => !item.read).length,
  });
};

const failure = () => new ctx.api.ApiError('SavedPageRepositoryError', 500);
const deferredBarrier = (affects: (entry: BarrierTarget) => boolean) => {
  const { promise, resolve } = Promise.withResolvers<
    'ok' | 'failed' | 'ambiguous'
  >();
  const execute = vi.fn(() => promise);
  const barrier: ReadBarrier = { affects, execute };

  return { barrier, resolve, execute };
};

it('read sync: never runs concurrent writes per article and sends explicit values', async () => {
  const { state, solid } = ctx;
  await loadPages([makePage({ id: uuid(1018), read: false })]);
  const first = deferResult(ctx.api.savedPagesApi.setRead);
  const second = deferResult(ctx.api.savedPagesApi.setRead);

  const pRead = state.toggleArticleRead(
    requireArticle(state, uuid(1018)),
    true
  );
  const pUnread = state.toggleArticleRead(
    requireArticle(state, uuid(1018)),
    false
  );
  solid.flush();
  expect(ctx.api.savedPagesApi.setRead).toHaveBeenCalledTimes(1);
  expect(ctx.api.savedPagesApi.setRead).toHaveBeenNthCalledWith(
    1,
    uuid(1018),
    true
  );
  expect(state.rowIds()).toContain(uuid(1018));
  expect(state.articleById(uuid(1018))?.read).toBe(false);

  first.resolve();
  await vi.waitFor(() =>
    expect(ctx.api.savedPagesApi.setRead).toHaveBeenNthCalledWith(
      2,
      uuid(1018),
      false
    )
  );

  second.resolve();
  await expect(Promise.all([pRead, pUnread])).resolves.toEqual([false, true]);
});

it('read sync: coalesces rapid toggles into the next segment', async () => {
  const { state, solid } = ctx;
  await loadPages([makePage({ id: uuid(1018), read: false })]);
  const first = deferResult(ctx.api.savedPagesApi.setRead);
  const second = deferResult(ctx.api.savedPagesApi.setRead);

  const calls = [
    state.toggleArticleRead(requireArticle(state, uuid(1018)), true),
    state.toggleArticleRead(requireArticle(state, uuid(1018)), false),
    state.toggleArticleRead(requireArticle(state, uuid(1018)), true),
    state.toggleArticleRead(requireArticle(state, uuid(1018)), false),
  ];
  expect(ctx.api.savedPagesApi.setRead).toHaveBeenCalledTimes(1);
  expect(ctx.api.savedPagesApi.setRead).toHaveBeenNthCalledWith(
    1,
    uuid(1018),
    true
  );

  first.resolve();
  await vi.waitFor(() =>
    expect(ctx.api.savedPagesApi.setRead).toHaveBeenNthCalledWith(
      2,
      uuid(1018),
      false
    )
  );

  second.resolve();
  expect(await Promise.all(calls)).toEqual([false, true, false, true]);
  solid.flush();
  expect(ctx.api.savedPagesApi.setRead).toHaveBeenCalledTimes(2);
  expect(state.articleById(uuid(1018))?.read).toBe(false);
  expect(state.savedUnreadCount()).toBe(1);
});

it('read sync: orders toggles around barriers without coalescing across them', async () => {
  const { state } = ctx;
  await loadPages([makePage({ id: uuid(1018), read: false })]);
  const first = deferResult(ctx.api.savedPagesApi.setRead);
  const afterReq = deferResult(ctx.api.savedPagesApi.setRead);
  const gate = deferredBarrier((e) => e.kind === 'later');

  const p1 = state.toggleArticleRead(requireArticle(state, uuid(1018)), true);
  const barrierPromise = readSync.enqueueBarrier(gate.barrier);
  const p2 = state.toggleArticleRead(requireArticle(state, uuid(1018)), false);
  expect(ctx.api.savedPagesApi.setRead).toHaveBeenCalledTimes(1);
  expect(gate.execute).not.toHaveBeenCalled();

  first.resolve();
  await vi.waitFor(() => expect(gate.execute).toHaveBeenCalledTimes(1));
  expect(ctx.api.savedPagesApi.setRead).toHaveBeenCalledTimes(1);

  gate.resolve('ok');
  await expect(barrierPromise).resolves.toBe('ok');
  await vi.waitFor(() =>
    expect(ctx.api.savedPagesApi.setRead).toHaveBeenNthCalledWith(
      2,
      uuid(1018),
      false
    )
  );

  afterReq.resolve();
  await expect(Promise.all([p1, p2])).resolves.toEqual([false, true]);
});

it('is silent and changes nothing when superseded by a later intent', async () => {
  const { state, solid, ui } = ctx;
  await loadPages([makePage({ id: uuid(1018), read: false })]);
  const first = deferResult(ctx.api.savedPagesApi.setRead);

  const markRead = state.toggleArticleRead(
    requireArticle(state, uuid(1018)),
    true
  );
  const markUnread = state.toggleArticleRead(
    requireArticle(state, uuid(1018)),
    false
  );
  first.reject(failure());
  expect(await Promise.all([markRead, markUnread])).toEqual([false, true]);
  solid.flush();
  expect(ctx.api.savedPagesApi.setRead).toHaveBeenCalledTimes(1);
  expect(state.articleById(uuid(1018))?.read).toBe(false);
  expect(state.savedUnreadCount()).toBe(1);
  expect(ui.currentToast()).toBeNull();
});

it('sends a queued unread intent after an ambiguous failure even when it equals the old confirmed value', async () => {
  const { state, solid, api } = ctx;
  await loadPages([makePage({ id: uuid(1018), read: false })]);
  const { byIds, setRead, unreadCount } = api.savedPagesApi;
  const first = deferResult(setRead);
  const second = deferResult(setRead);
  mockSidebar(api, 1);
  vi.mocked(byIds).mockResolvedValueOnce({
    items: [makePage({ id: uuid(1018), read: false })],
  });

  const markRead = state.toggleArticleRead(
    requireArticle(state, uuid(1018)),
    true
  );
  const markUnread = state.toggleArticleRead(
    requireArticle(state, uuid(1018)),
    false
  );
  solid.flush();
  expect(setRead).toHaveBeenCalledExactlyOnceWith(uuid(1018), true);

  first.reject(new ctx.api.ApiError('NetworkError', 0));
  await vi.waitFor(() =>
    expect(setRead).toHaveBeenNthCalledWith(2, uuid(1018), false)
  );

  expect(byIds).toHaveBeenCalledTimes(1);
  expect(unreadCount).toHaveBeenCalledTimes(1);
  second.resolve();
  expect(await Promise.all([markRead, markUnread])).toEqual([false, true]);
  await vi.waitFor(() => expect(readSync.queueIdle()).toBe(true));
  await vi.waitFor(() => {
    expect(byIds).toHaveBeenCalledTimes(2);
    expect(unreadCount).toHaveBeenCalledTimes(2);
    expect(api.feedsApi.unreadCounts).toHaveBeenCalledTimes(2);
  });
  expect(state.articleById(uuid(1018))?.read).toBe(false);
});

it('read sync: rolls back a failed toggle after a successful barrier to true', async () => {
  const { state, solid, ui } = ctx;
  await loadPages([makePage({ id: uuid(1018), read: false })]);
  const gate = deferredBarrier((e) => e.kind === 'later');
  const afterReq = deferResult(ctx.api.savedPagesApi.setRead);

  const barrierPromise = readSync.enqueueBarrier(gate.barrier);
  const p1 = state.toggleArticleRead(requireArticle(state, uuid(1018)), true);
  const p2 = state.toggleArticleRead(requireArticle(state, uuid(1018)), false);
  gate.resolve('ok');
  await expect(barrierPromise).resolves.toBe('ok');
  await vi.waitFor(() =>
    expect(ctx.api.savedPagesApi.setRead).toHaveBeenCalledTimes(1)
  );

  afterReq.reject(failure());
  await expect(Promise.all([p1, p2])).resolves.toEqual([true, false]);
  solid.flush();
  expect(state.articleById(uuid(1018))?.read).toBe(true);
  expect(state.savedUnreadCount()).toBe(0);
  expect(ui.currentToast()?.variant).toBe('error');
});

it('keeps a cached read bit for a late window GET and accepts the next GET', async () => {
  const { state } = ctx;
  const page = makePage({ id: uuid(1018), read: false });
  await loadPages([page]);
  const { byIds, setRead } = ctx.api.savedPagesApi;
  const stale = deferResult(byIds);
  state.refreshWindow();
  vi.mocked(setRead).mockResolvedValueOnce(undefined);

  expect(
    await state.toggleArticleRead(requireArticle(state, page.id), true)
  ).toBe(true);
  stale.resolve({ items: [{ ...page, title: 'Late window' }] });
  await vi.waitFor(() => {
    expect(requireArticle(state, page.id)).toMatchObject({
      title: 'Late window',
      read: true,
    });
  });

  vi.mocked(byIds).mockResolvedValueOnce({ items: [page] });
  state.refreshWindow();
  await vi.waitFor(() =>
    expect(requireArticle(state, page.id).read).toBe(false)
  );
});

it('chunks bulk read requests by 200 IDs', async () => {
  const feedTargets = Array.from({ length: 205 }, (_, i) => ({
    id: `f-${i}`,
    kind: 'feed' as const,
    feedId: makeFeed({ id: 'feed1' }).id,
    read: false,
  }));
  const { markIdsRead } = ctx.api.feedItemsApi;
  const first = deferResult(markIdsRead);
  const second = deferResult(markIdsRead);

  readSync.requestReadMany(feedTargets);
  await vi.waitFor(() => expect(markIdsRead).toHaveBeenCalledTimes(2));
  const ids = feedTargets.map(({ id }) => id);
  expect(markIdsRead).toHaveBeenNthCalledWith(1, ids.slice(0, 200));
  expect(markIdsRead).toHaveBeenNthCalledWith(2, ids.slice(200));
  first.resolve();
  second.resolve();
  await vi.waitFor(() => expect(readSync.queueIdle()).toBe(true));
});

it('read sync: drops queued work and suppresses toasts when session clears', async () => {
  const { state, solid, ui } = ctx;
  await loadPages([makePage({ id: uuid(1018), read: false })]);
  const first = deferResult(ctx.api.savedPagesApi.setRead);
  const execute = vi.fn<ReadBarrier['execute']>().mockResolvedValue('ok');

  const p1 = readSync.requestRead(
    {
      id: uuid(1018),
      kind: 'later',
      feedId: null,
      read: false,
    },
    true
  );
  const barrierPromise = readSync.enqueueBarrier({
    affects: () => true,
    execute,
  });
  state.markUnauthenticated();
  first.reject(failure());

  await expect(p1).resolves.toBeNull();
  await expect(barrierPromise).resolves.toBe('cleared');
  solid.flush();
  expect(readSync.queueIdle()).toBe(true);
  expect(execute).not.toHaveBeenCalled();
  expect(ctx.api.savedPagesApi.setRead).toHaveBeenCalledTimes(1);
  expect(state.rowIds()).toEqual([]);
  expect(ui.currentToast()).toBeNull();
});
