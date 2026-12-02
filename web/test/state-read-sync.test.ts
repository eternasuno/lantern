import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { BarrierTarget, ReadBarrier } from '../src/state/read-sync';
import { apiCallCount, deferApiCall } from './support/mark-all-mocks';
import {
  createStateTestContext,
  makePage,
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
): Promise<number> => {
  await ctx.queueLoadedLibrary({
    scope: { kind: 'later' },
    items,
    feeds: [],
    saved: items.filter((item) => !item.read).length,
  });
  return apiCallCount(ctx.api);
};

const waitRequests = (count: number) =>
  vi.waitFor(() => expect(apiCallCount(ctx.api)).toBe(count));

const failure = () => new ctx.api.ApiError('SavedPageRepositoryError', 500);
const deferredBarrier = (affects: (entry: BarrierTarget) => boolean) => {
  const { promise, resolve } = Promise.withResolvers<
    'ok' | 'failed' | 'ambiguous'
  >();
  const execute = vi.fn(() => promise);
  const barrier: ReadBarrier = { affects, execute };

  return { barrier, resolve, execute };
};

describe('read sync: serialization', () => {
  it('never runs concurrent writes per article and sends explicit values', async () => {
    const { state, solid } = ctx;
    const before = await loadPages([makePage({ id: uuid(1018), read: false })]);
    const first = deferApiCall(ctx.api.savedPagesApi.setRead);
    const second = deferApiCall(ctx.api.savedPagesApi.setRead);

    const pRead = state.toggleArticleRead(uuid(1018), true);
    const pUnread = state.toggleArticleRead(uuid(1018), false);
    solid.flush();
    expect(apiCallCount(ctx.api)).toBe(before + 1);
    expect(ctx.api.savedPagesApi.setRead).toHaveBeenNthCalledWith(
      1,
      uuid(1018),
      true
    );
    expect(state.rowIds()).toContain(uuid(1018));
    expect(state.articleById(uuid(1018))?.read).toBe(false);

    first.resolve();
    await waitRequests(before + 2);
    expect(ctx.api.savedPagesApi.setRead).toHaveBeenNthCalledWith(
      2,
      uuid(1018),
      false
    );

    second.resolve();
    await expect(Promise.all([pRead, pUnread])).resolves.toEqual([false, true]);
  });
});

describe('read sync: coalescing', () => {
  it('coalesces rapid toggles into the next segment', async () => {
    const { state, solid } = ctx;
    const before = await loadPages([makePage({ id: uuid(1018), read: false })]);
    const first = deferApiCall(ctx.api.savedPagesApi.setRead);
    const second = deferApiCall(ctx.api.savedPagesApi.setRead);

    const calls = [
      state.toggleArticleRead(uuid(1018), true),
      state.toggleArticleRead(uuid(1018), false),
      state.toggleArticleRead(uuid(1018), true),
      state.toggleArticleRead(uuid(1018), false),
    ];
    expect(apiCallCount(ctx.api)).toBe(before + 1);
    expect(ctx.api.savedPagesApi.setRead).toHaveBeenNthCalledWith(
      1,
      uuid(1018),
      true
    );

    first.resolve();
    await waitRequests(before + 2);
    expect(ctx.api.savedPagesApi.setRead).toHaveBeenNthCalledWith(
      2,
      uuid(1018),
      false
    );

    second.resolve();
    expect(await Promise.all(calls)).toEqual([false, true, false, true]);
    solid.flush();
    expect(apiCallCount(ctx.api)).toBe(before + 2);
    expect(state.articleById(uuid(1018))?.read).toBe(false);
    expect(state.savedUnreadCount()).toBe(1);
  });
});

describe('read sync: barrier ordering', () => {
  it('orders toggles around barriers without coalescing across them', async () => {
    const { state } = ctx;
    const before = await loadPages([makePage({ id: uuid(1018), read: false })]);
    const first = deferApiCall(ctx.api.savedPagesApi.setRead);
    const afterReq = deferApiCall(ctx.api.savedPagesApi.setRead);
    const gate = deferredBarrier((e) => e.kind === 'later');

    const p1 = state.toggleArticleRead(uuid(1018), true);
    const barrierPromise = readSync.enqueueBarrier(gate.barrier);
    const p2 = state.toggleArticleRead(uuid(1018), false);
    expect(apiCallCount(ctx.api)).toBe(before + 1);
    expect(gate.execute).not.toHaveBeenCalled();

    first.resolve();
    await vi.waitFor(() => expect(gate.execute).toHaveBeenCalledTimes(1));
    expect(apiCallCount(ctx.api)).toBe(before + 1);

    gate.resolve('ok');
    await expect(barrierPromise).resolves.toBe('ok');
    await waitRequests(before + 2);
    expect(ctx.api.savedPagesApi.setRead).toHaveBeenNthCalledWith(
      2,
      uuid(1018),
      false
    );

    afterReq.resolve();
    await expect(Promise.all([p1, p2])).resolves.toEqual([false, true]);
  });
});

describe('read sync: definite and superseded failures', () => {
  it('is silent and changes nothing when superseded by a later intent', async () => {
    const { state, solid, ui } = ctx;
    const before = await loadPages([makePage({ id: uuid(1018), read: false })]);
    const first = deferApiCall(ctx.api.savedPagesApi.setRead);

    const markRead = state.toggleArticleRead(uuid(1018), true);
    const markUnread = state.toggleArticleRead(uuid(1018), false);
    first.reject(failure());
    expect(await Promise.all([markRead, markUnread])).toEqual([false, true]);
    solid.flush();
    expect(apiCallCount(ctx.api)).toBe(before + 1);
    expect(state.articleById(uuid(1018))?.read).toBe(false);
    expect(state.savedUnreadCount()).toBe(1);
    expect(ui.currentToast()).toBeNull();
  });

  it('sends a queued unread intent after an ambiguous failure even when it equals the old confirmed value', async () => {
    const { state, solid } = ctx;
    const before = await loadPages([makePage({ id: uuid(1018), read: false })]);
    const { setRead } = ctx.api.savedPagesApi;
    const first = deferApiCall(setRead);
    const second = deferApiCall(setRead);
    vi.mocked(ctx.api.savedPagesApi.byIds).mockResolvedValueOnce({
      items: [makePage({ id: uuid(1018), read: false })],
    });

    const markRead = state.toggleArticleRead(uuid(1018), true);
    const markUnread = state.toggleArticleRead(uuid(1018), false);
    solid.flush();
    await waitRequests(before + 1);
    expect(setRead).toHaveBeenCalledExactlyOnceWith(uuid(1018), true);

    first.reject(new ctx.api.ApiError('NetworkError', 0));
    await waitRequests(before + 2);
    expect(setRead).toHaveBeenNthCalledWith(2, uuid(1018), false);

    second.resolve();
    expect(await Promise.all([markRead, markUnread])).toEqual([false, true]);
    expect(state.articleById(uuid(1018))?.read).toBe(false);
  });
});

describe('read sync: post-barrier rollback', () => {
  it('rolls back a failed toggle after a successful barrier to true', async () => {
    const { state, solid, ui } = ctx;
    const before = await loadPages([makePage({ id: uuid(1018), read: false })]);
    const gate = deferredBarrier((e) => e.kind === 'later');
    const afterReq = deferApiCall(ctx.api.savedPagesApi.setRead);

    const barrierPromise = readSync.enqueueBarrier(gate.barrier);
    const p1 = state.toggleArticleRead(uuid(1018), true);
    const p2 = state.toggleArticleRead(uuid(1018), false);
    gate.resolve('ok');
    await expect(barrierPromise).resolves.toBe('ok');
    await waitRequests(before + 1);

    afterReq.reject(failure());
    await expect(Promise.all([p1, p2])).resolves.toEqual([true, false]);
    solid.flush();
    expect(state.articleById(uuid(1018))?.read).toBe(true);
    expect(state.savedUnreadCount()).toBe(0);
    expect(ui.currentToast()?.variant).toBe('error');
  });
});

describe('read sync: snapshot merge rule', () => {
  it('ignores pre-settle GET, applies post-settle GET, and avoids blocking', async () => {
    const { state, solid } = ctx;
    const p1Unread = {
      ...makePage({ id: uuid(1018), read: false }),
      kind: 'later' as const,
    };
    await loadPages([makePage({ id: uuid(1018), read: false })]);
    const slowUnrelated = readSync.beginRecordSnapshot();
    const staleGet = readSync.beginRecordSnapshot();

    vi.mocked(ctx.api.savedPagesApi.setRead).mockResolvedValueOnce(undefined);
    await expect(state.toggleArticleRead(uuid(1018), true)).resolves.toBe(true);
    solid.flush();

    expect(readSync.mergeSnapshotRead(p1Unread, staleGet.seq)).toBe(true);
    staleGet.release();

    const freshGet = readSync.beginRecordSnapshot();
    expect(readSync.mergeSnapshotRead(p1Unread, freshGet.seq)).toBe(false);
    freshGet.release();
    slowUnrelated.release();
  });
});
