import { beforeEach, expect, it, vi } from 'vitest';
import { deferResult } from './support/d-state-mocks';
import { mockSidebar } from './support/mark-all-mocks';
import {
  createStateTestContext,
  makePage,
  requireArticle,
  savedOrder,
  uuid,
} from './support/state-fixture';

const ctx = createStateTestContext();
let readSync: typeof import('../src/state/read-sync');

beforeEach(async () => {
  await ctx.reset();
  readSync = await import('../src/state/read-sync');
});

const loadPages = async (items: Array<ReturnType<typeof makePage>>) => {
  await ctx.queueLoadedLibrary({
    scope: { kind: 'later' },
    items,
    feeds: [],
    saved: items.filter((item) => !item.read).length,
  });
};

const failure = () => new ctx.api.ApiError('SavedPageRepositoryError', 500);

it('sends an uncached ID without changing the unread badge', async () => {
  const { state } = ctx;
  await loadPages([makePage({ id: uuid(1018) })]);
  const write = deferResult(ctx.api.savedPagesApi.setRead);
  const id = uuid(1019);

  readSync.requestReadMany([{ id, kind: 'later', feedId: null }]);

  expect(ctx.api.savedPagesApi.setRead).toHaveBeenCalledExactlyOnceWith(
    id,
    true
  );
  expect(state.articleById(id)).toBeNull();
  expect(state.savedUnreadCount()).toBe(1);

  write.resolve();
  await vi.waitFor(() => expect(readSync.queueIdle()).toBe(true));
});

it('toasts on definite failure without patching or changing the badge, and can retry', async () => {
  const { state, ui } = ctx;
  await loadPages([makePage({ id: uuid(1018) })]);
  const id = uuid(1019);
  const target = { id, kind: 'later' as const, feedId: null };
  const write = deferResult(ctx.api.savedPagesApi.setRead);

  readSync.requestReadMany([target]);
  write.reject(failure());
  await vi.waitFor(() => expect(readSync.queueIdle()).toBe(true));

  expect(ctx.api.savedPagesApi.setRead).toHaveBeenCalledTimes(1);
  expect(ui.currentToast()?.variant).toBe('error');
  expect(state.articleById(id)).toBeNull();
  expect(state.savedUnreadCount()).toBe(1);

  vi.mocked(ctx.api.savedPagesApi.setRead).mockResolvedValueOnce(undefined);
  readSync.requestReadMany([target]);
  await vi.waitFor(() => expect(readSync.queueIdle()).toBe(true));
  expect(ctx.api.savedPagesApi.setRead).toHaveBeenCalledTimes(2);
  expect(ctx.api.savedPagesApi.setRead).toHaveBeenNthCalledWith(2, id, true);
});

it('keeps the intent when content arrives mid-write and refreshes it on definite failure', async () => {
  const { state, solid } = ctx;
  const page = makePage({ id: uuid(1018) });
  ctx.queueSidebar({ saved: 1 });
  await state.refreshSidebar();
  const { savedPagesApi } = ctx.api;
  vi.mocked(savedPagesApi.order).mockResolvedValueOnce(savedOrder([page]));
  await state.loadScopeFirstPage({ kind: 'later' }, false);
  const content = deferResult(savedPagesApi.byIds);
  state.requestWindow({ start: 0, end: 0 });
  state.setVisibleRange({ first: 0, last: 0 });
  solid.flush();
  const write = deferResult(ctx.api.savedPagesApi.setRead);
  const recovery = deferResult(ctx.api.savedPagesApi.byIds);

  state.markReadAbove();
  content.resolve({ items: [page] });
  await vi.waitFor(() =>
    expect(requireArticle(state, page.id).read).toBe(true)
  );
  expect(state.savedUnreadCount()).toBe(1);

  mockSidebar(ctx.api, 1);
  write.reject(failure());
  await vi.waitFor(() => expect(readSync.queueIdle()).toBe(true));
  recovery.resolve({ items: [page] });
  await vi.waitFor(() =>
    expect(requireArticle(state, page.id).read).toBe(false)
  );
  expect(state.savedUnreadCount()).toBe(1);
});

it('coalesces later toggles for an uncached ID without changing the badge', async () => {
  const { state } = ctx;
  await loadPages([makePage({ id: uuid(1018) })]);
  const id = uuid(1019);
  const first = deferResult(ctx.api.savedPagesApi.setRead);
  const second = deferResult(ctx.api.savedPagesApi.setRead);

  readSync.requestReadMany([{ id, kind: 'later', feedId: null }]);
  const toggles = [false, true, false].map((read) =>
    state.toggleArticleRead(
      { ...makePage({ id, read: true }), kind: 'later' },
      read
    )
  );
  expect(ctx.api.savedPagesApi.setRead).toHaveBeenCalledTimes(1);
  expect(state.savedUnreadCount()).toBe(1);

  first.reject(failure());
  await vi.waitFor(() =>
    expect(ctx.api.savedPagesApi.setRead).toHaveBeenNthCalledWith(2, id, false)
  );

  second.resolve();
  await expect(Promise.all(toggles)).resolves.toEqual([true, false, true]);
  expect(ctx.ui.currentToast()).toBeNull();
  expect(state.savedUnreadCount()).toBe(1);
  expect(ctx.api.savedPagesApi.setRead).toHaveBeenCalledTimes(2);
});

it('keeps at most two of five chunks in flight and orders mark-all after them', async () => {
  const { state } = ctx;
  const ids = Array.from({ length: 1000 }, (_, index) => uuid(index + 1));
  const { markIdsRead, markAllRead, order, setRead } = ctx.api.savedPagesApi;
  vi.mocked(order).mockResolvedValueOnce({ ids, boundary: uuid(1001) });
  await state.loadScopeFirstPage({ kind: 'later' }, false);
  const chunks = Array.from({ length: 5 }, () => deferResult(markIdsRead));
  const barrier = deferResult(markAllRead);
  vi.mocked(setRead).mockResolvedValueOnce(undefined);
  mockSidebar(ctx.api, 1);

  readSync.requestReadMany(
    ids.map((id) => ({ id, kind: 'later', feedId: null }))
  );
  const marking = state.markScopeAllRead({ kind: 'later' });
  const toggled = state.toggleArticleRead(
    { ...makePage({ id: ids[0], read: true }), kind: 'later' },
    false
  );
  expect(markIdsRead).toHaveBeenCalledTimes(2);
  expect(markAllRead).not.toHaveBeenCalled();

  for (const [offset, chunk] of chunks.slice(0, 3).entries()) {
    chunk.resolve();
    await vi.waitFor(() =>
      expect(markIdsRead).toHaveBeenCalledTimes(3 + offset)
    );
  }

  chunks[3].resolve();
  expect(markAllRead).not.toHaveBeenCalled();
  expect(setRead).not.toHaveBeenCalled();
  expect(vi.mocked(markIdsRead).mock.calls).toEqual(
    chunks.map((_, offset) => [ids.slice(offset * 200, (offset + 1) * 200)])
  );

  chunks[4].resolve();
  await vi.waitFor(() =>
    expect(markAllRead).toHaveBeenCalledExactlyOnceWith(uuid(1001))
  );
  expect(setRead).not.toHaveBeenCalled();

  barrier.resolve();
  await vi.waitFor(() =>
    expect(setRead).toHaveBeenCalledExactlyOnceWith(ids[0], false)
  );
  await expect(toggled).resolves.toBe(true);
  await marking;
});

it('mark read above: adjusts counts only for changed rows and avoids double-send', async () => {
  const { state, solid } = ctx;
  await loadPages([
    makePage({ id: uuid(1018), read: false }),
    makePage({ id: uuid(1019), read: false }),
    makePage({ id: uuid(1020), read: true }),
  ]);
  const first = deferResult(ctx.api.savedPagesApi.setRead);
  const batch = deferResult(ctx.api.savedPagesApi.setRead);

  const p1Req = state.toggleArticleRead(
    requireArticle(state, uuid(1018)),
    true
  );
  state.markReadAbove();
  solid.flush();
  expect(state.savedUnreadCount()).toBe(0);
  expect(ctx.api.savedPagesApi.setRead).toHaveBeenCalledTimes(1);

  first.resolve();
  await vi.waitFor(() =>
    expect(ctx.api.savedPagesApi.setRead).toHaveBeenNthCalledWith(
      2,
      uuid(1019),
      true
    )
  );
  batch.resolve();
  await p1Req;
  await vi.waitFor(() => expect(readSync.queueIdle()).toBe(true));
});
