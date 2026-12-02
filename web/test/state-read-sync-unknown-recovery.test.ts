import { beforeEach, expect, it, vi } from 'vitest';
import { deferResult } from './support/d-state-mocks';
import { apiCallCount } from './support/mark-all-mocks';
import {
  createStateTestContext,
  makePage,
  requireArticle,
  uuid,
} from './support/state-fixture';

const ctx = createStateTestContext();

beforeEach(async () => {
  await ctx.reset();
});

const loadPages = async (items: Array<ReturnType<typeof makePage>>) => {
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

it('recovers a single ambiguous toggle and refreshes sidebar counts once after drain', async () => {
  const { state, solid, ui } = ctx;
  const { mountSidebarRefresh } = await import('../src/state/sidebar-refresh');
  const stopPolling = mountSidebarRefresh();
  const page = makePage({ id: uuid(1018) });
  const before = await loadPages([page]);
  vi.mocked(ctx.api.savedPagesApi.setRead).mockRejectedValueOnce(
    new ctx.api.ApiError('NetworkError', 0)
  );
  const window = deferResult(ctx.api.savedPagesApi.byIds);
  ctx.queueSidebar({ saved: 1 });

  await expect(state.toggleArticleRead(page.id, true)).resolves.toBe(false);
  solid.flush();
  expect(ui.currentToast()?.variant).toBe('error');
  await waitRequests(before + 6);
  expect(ctx.api.savedPagesApi.byIds).toHaveBeenNthCalledWith(
    2,
    [page.id],
    expect.objectContaining({ signal: expect.any(AbortSignal) })
  );

  window.resolve({ items: [{ ...page, read: true }] });
  await vi.waitFor(() =>
    expect(requireArticle(state, page.id).read).toBe(true)
  );
  expect(state.savedUnreadCount()).toBe(1);
  stopPolling();
});

it('refreshes the window and sidebar counts once after a batch fails ambiguously', async () => {
  const { api, state, solid, ui } = ctx;
  const byIds = vi.mocked(api.savedPagesApi.byIds);
  const markIdsRead = vi.mocked(api.savedPagesApi.markIdsRead);
  const { mountSidebarRefresh } = await import('../src/state/sidebar-refresh');
  const stopPolling = mountSidebarRefresh();
  const items = [makePage({ id: uuid(1018) }), makePage({ id: uuid(1019) })];
  const before = await loadPages(items);
  markIdsRead.mockRejectedValueOnce(new api.ApiError('NetworkError', 0));
  const window = deferResult(byIds);
  ctx.queueSidebar({ saved: 1 });

  state.markReadAbove();
  solid.flush();
  expect(items.map(({ id }) => requireArticle(state, id).read)).toEqual([
    true,
    true,
  ]);
  await waitRequests(before + 6);
  expect(ui.currentToast()?.variant).toBe('error');
  const ids = items.map(({ id }) => id);
  expect(markIdsRead).toHaveBeenCalledExactlyOnceWith(ids);
  expect(byIds).toHaveBeenNthCalledWith(2, ids, expect.anything());
  expect(byIds.mock.invocationCallOrder[1]).toBeGreaterThan(
    markIdsRead.mock.invocationCallOrder[0]
  );

  window.resolve({ items: [{ ...items[0], read: true }, items[1]] });
  await vi.waitFor(() => {
    expect(items.map(({ id }) => requireArticle(state, id).read)).toEqual([
      true,
      false,
    ]);
    expect(state.savedUnreadCount()).toBe(1);
  });
  expect(apiCallCount(ctx.api)).toBe(before + 6);
  stopPolling();
});

it('retires an idle unknown entry when the recovery window omits its record', async () => {
  const { state } = ctx;
  const page = makePage({ id: uuid(1018) });
  const before = await loadPages([page]);
  const { entries } = await import('../src/state/read-sync-state');
  vi.mocked(ctx.api.savedPagesApi.setRead).mockRejectedValueOnce(
    new ctx.api.ApiError('NetworkError', 0)
  );
  const recovery = deferResult(ctx.api.savedPagesApi.byIds);

  await expect(state.toggleArticleRead(page.id, true)).resolves.toBe(false);
  await waitRequests(before + 2);
  expect(ctx.api.savedPagesApi.byIds).toHaveBeenNthCalledWith(
    2,
    [page.id],
    expect.objectContaining({ signal: expect.any(AbortSignal) })
  );
  expect(entries.get(page.id)).toHaveProperty('confirmed', undefined);

  recovery.resolve({ items: [] });
  await vi.waitFor(() => expect(state.articleById(page.id)).toBeNull());
  expect(state.rowIds()).toEqual([]);
  expect(entries.has(page.id)).toBe(false);
});

it('shows an empty reader and releases its retained record when detail recovery returns missing', async () => {
  const { state } = ctx;
  const page = makePage({ id: uuid(1018), read: true });
  const { savedPagesApi } = ctx.api;
  vi.mocked(savedPagesApi.getById).mockResolvedValueOnce(page);
  await state.openArticleByRoute({ kind: 'later' }, page.id);
  expect(state.openArticle()?.id).toBe(page.id);
  expect(state.rowIds()).toEqual([]);
  const before = apiCallCount(ctx.api);
  vi.mocked(ctx.api.savedPagesApi.setRead).mockRejectedValueOnce(
    new ctx.api.ApiError('NetworkError', 0)
  );
  const recovery = deferResult(savedPagesApi.getById);

  await expect(state.toggleArticleRead(page.id, false)).resolves.toBe(false);
  await waitRequests(before + 2);
  expect(savedPagesApi.getById).toHaveBeenNthCalledWith(2, page.id);
  recovery.resolve(null);

  await vi.waitFor(() => expect(state.openArticle()).toBeNull());
  expect(state.openArticleId()).toBe(page.id);
  expect(state.articleById(page.id)).toBeNull();
});

it.each([true, false])(
  'recovers an open article with window membership %s',
  async (inWindow) => {
    const { state } = ctx;
    const page = makePage({ id: uuid(1018), read: true });
    if (inWindow) await loadPages([page]);
    else vi.mocked(ctx.api.savedPagesApi.getById).mockResolvedValueOnce(page);

    await state.openArticleByRoute({ kind: 'later' }, page.id);
    expect(state.openArticle()?.id).toBe(page.id);
    const before = apiCallCount(ctx.api);
    vi.mocked(ctx.api.savedPagesApi.setRead).mockRejectedValueOnce(
      new ctx.api.ApiError('NetworkError', 0)
    );
    const updated = { ...page, read: false };
    if (inWindow) {
      vi.mocked(ctx.api.savedPagesApi.byIds).mockResolvedValueOnce({
        items: [updated],
      });
    } else {
      vi.mocked(ctx.api.savedPagesApi.getById).mockResolvedValueOnce(updated);
    }

    await expect(state.toggleArticleRead(page.id, false)).resolves.toBe(false);
    await vi.waitFor(() => {
      expect(state.openArticle()?.id).toBe(page.id);
      expect(state.openArticle()?.read).toBe(false);
    });
    expect(apiCallCount(ctx.api)).toBe(before + 2);
    if (inWindow) {
      expect(ctx.api.savedPagesApi.byIds).toHaveBeenNthCalledWith(
        2,
        [page.id],
        expect.objectContaining({ signal: expect.any(AbortSignal) })
      );
    } else {
      expect(ctx.api.savedPagesApi.getById).toHaveBeenNthCalledWith(2, page.id);
    }
  }
);
