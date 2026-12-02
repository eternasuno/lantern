import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { ReadBarrier } from '../src/state/read-sync';
import { apiCallCount, deferApiCall } from './support/mark-all-mocks';
import {
  createStateTestContext,
  makeFeed,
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
const pageTarget = (id: string, read = false) => ({
  id,
  kind: 'later' as const,
  feedId: null,
  read,
});

describe('read sync: mark-read-above', () => {
  it('adjusts counts only for changed rows, chunks by 200, and avoids double-send', async () => {
    const { state, solid } = ctx;
    const before = await loadPages([
      makePage({ id: uuid(1018), read: false }),
      makePage({ id: uuid(1019), read: false }),
      makePage({ id: uuid(1020), read: true }),
    ]);
    const first = deferApiCall(ctx.api.savedPagesApi.setRead);
    const batch = deferApiCall(ctx.api.savedPagesApi.setRead);

    const p1Req = state.toggleArticleRead(uuid(1018), true);
    state.markReadAbove();
    solid.flush();
    expect(state.savedUnreadCount()).toBe(0);
    expect(apiCallCount(ctx.api)).toBe(before + 1);

    first.resolve();
    await waitRequests(before + 2);
    expect(ctx.api.savedPagesApi.setRead).toHaveBeenNthCalledWith(
      2,
      uuid(1019),
      true
    );
    batch.resolve();
    await p1Req;
    await vi.waitFor(() => expect(readSync.queueIdle()).toBe(true));

    const feedTargets = Array.from({ length: 205 }, (_, i) => ({
      id: `f-${i}`,
      kind: 'feed' as const,
      feedId: makeFeed({ id: 'feed1' }).id,
      read: false,
    }));
    const { markIdsRead } = ctx.api.feedItemsApi;
    const c1 = deferApiCall(markIdsRead);
    const c2 = deferApiCall(markIdsRead);
    readSync.requestReadMany(feedTargets);
    await waitRequests(before + 4);
    const ids = feedTargets.map(({ id }) => id);
    expect(markIdsRead).toHaveBeenNthCalledWith(1, ids.slice(0, 200));
    expect(markIdsRead).toHaveBeenNthCalledWith(2, ids.slice(200));
    c1.resolve();
    c2.resolve();
    await vi.waitFor(() => expect(readSync.queueIdle()).toBe(true));
  });
});

describe('read sync: telemetry and session clear', () => {
  it('tracks queueIdle, queueEpoch, and onQueueDrained', async () => {
    const { state } = ctx;
    await loadPages([makePage({ id: uuid(1018), read: false })]);
    const req = deferApiCall(ctx.api.savedPagesApi.setRead);
    const drained = vi.fn();
    const off = readSync.onQueueDrained(drained);
    const startEpoch = readSync.queueEpoch();

    expect(readSync.queueIdle()).toBe(true);
    const p1 = state.toggleArticleRead(uuid(1018), true);
    expect(readSync.queueIdle()).toBe(false);
    expect(readSync.queueEpoch()).toBe(startEpoch + 1);

    req.resolve();
    await p1;
    await vi.waitFor(() => expect(readSync.queueIdle()).toBe(true));
    expect(drained).toHaveBeenCalledTimes(1);
    off();
    void readSync.requestRead(pageTarget(uuid(1018), true), false);
    expect(readSync.queueEpoch()).toBe(startEpoch + 2);
  });

  it('drops queued work and suppresses toasts when session clears', async () => {
    const { state, solid, ui } = ctx;
    const before = await loadPages([makePage({ id: uuid(1018), read: false })]);
    const first = deferApiCall(ctx.api.savedPagesApi.setRead);
    const execute = vi.fn<ReadBarrier['execute']>().mockResolvedValue('ok');

    const p1 = readSync.requestRead(pageTarget(uuid(1018), false), true);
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
    expect(apiCallCount(ctx.api)).toBe(before + 1);
    expect(state.rowIds()).toEqual([]);
    expect(ui.currentToast()).toBeNull();
  });
});
