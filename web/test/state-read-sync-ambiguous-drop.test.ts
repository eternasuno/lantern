import { beforeEach, describe, expect, it, vi } from 'vitest';
import { deferApiCall } from './support/mark-all-mocks';
import {
  createStateTestContext,
  makePage,
  savedOrder,
  uuid,
} from './support/state-fixture';

const BOUNDARY = '019363b8-0000-7000-8000-000000000002';

type ReadSyncMod = typeof import('../src/state/read-sync');

const ctx = createStateTestContext();
let readSync: ReadSyncMod;

beforeEach(async () => {
  await ctx.reset();
  readSync = await import('../src/state/read-sync');
});

describe('read sync: ambiguous failure outside the store', () => {
  it('drops the idle unknown entry at drain so a later snapshot restores the server value', async () => {
    const { api, state, solid } = ctx;
    const { ApiError, savedPagesApi } = api;
    await ctx.queueLoadedLibrary({
      scope: { kind: 'later' },
      items: [makePage({ id: uuid(1018), read: false })],
      feeds: [],
      saved: 1,
    });
    const write = deferApiCall(savedPagesApi.setRead);
    const older = readSync.beginRecordSnapshot();

    const toggle = state.toggleArticleRead(uuid(1018), true);
    solid.flush();
    await vi.waitFor(() =>
      expect(savedPagesApi.setRead).toHaveBeenCalledExactlyOnceWith(
        uuid(1018),
        true
      )
    );

    const items = [makePage({ id: uuid(1019), read: true })];
    vi.mocked(savedPagesApi.order).mockResolvedValueOnce(
      savedOrder(items, BOUNDARY)
    );
    vi.mocked(savedPagesApi.byIds).mockResolvedValueOnce({ items });
    await state.loadScopeFirstPage({ kind: 'later' }, false);
    solid.flush();
    expect(state.rowIds()).toEqual([uuid(1019)]);

    write.reject(new ApiError('NetworkError', 0));
    await expect(toggle).resolves.toBe(false);
    await vi.waitFor(() => expect(readSync.queueIdle()).toBe(true));

    const incoming = {
      ...makePage({ id: uuid(1018), read: true }),
      kind: 'later' as const,
    };
    expect(readSync.mergeSnapshotRead(incoming, older.seq)).toBe(true);
    older.release();
  });
});
