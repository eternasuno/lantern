import { beforeEach, expect, it, vi } from 'vitest';
import { deferResult, deferSidebar } from './support/d-state-mocks';
import {
  createStateTestContext,
  makeItem,
  makePage,
  mountLibraryViewport,
  savedOrder,
  uuid,
} from './support/state-fixture';

const BOUNDARY = '019363b8-0000-7000-8000-000000000000';

const ctx = createStateTestContext();

beforeEach(async () => {
  await ctx.reset();
});

it('clears the reader when the route has no article', async () => {
  const { api, state, solid } = ctx;
  const page = makePage({ id: uuid(1018), read: true });
  await ctx.queueLoadedLibrary({ scope: { kind: 'later' }, items: [page] });
  vi.mocked(api.savedPagesApi.getById).mockResolvedValueOnce(page);
  await state.openArticleByRoute({ kind: 'later' }, page.id);

  state.toggleEmbeddedMode();
  solid.flush();
  expect(state.displayMode()).toBe('embedded');
  vi.mocked(api.savedPagesApi.getById).mockClear();

  await state.openArticleByRoute({ kind: 'later' }, null);
  solid.flush();

  expect(state.openArticleId()).toBeNull();
  expect(state.openArticle()).toBeNull();
  expect(state.displayMode()).toBe('default');
  expect(ctx.api.savedPagesApi.getById).not.toHaveBeenCalled();
  expect(ctx.api.feedItemsApi.getById).not.toHaveBeenCalled();
});

it('prepends a feed item saved after opening Read Later and counts it once', async () => {
  const { state, solid } = ctx;
  await ctx.queueLoadedLibrary({ scope: { kind: 'all' }, items: [] });
  const save = deferResult(ctx.api.savedPagesApi.saveFeedItem);
  const saving = state.saveFeedItemToLater(uuid(1007));
  const existing = makePage({ id: uuid(1018) });
  const saved = makePage({ id: uuid(1019) });
  await ctx.queueLoadedLibrary({
    scope: { kind: 'later' },
    unreadOnly: true,
    items: [existing],
    feeds: [],
    saved: 1,
  });
  expect(Array.from(state.rowIds())).toEqual([existing.id]);

  const refresh = deferSidebar(ctx.api, { saved: 2 });
  save.resolve(saved);
  await saving;
  solid.flush();

  expect(Array.from(state.rowIds())).toEqual([saved.id, existing.id]);
  expect(state.savedUnreadCount()).toBe(2);

  refresh.resolve();
  await state.refreshSidebar();
  solid.flush();

  expect(state.savedUnreadCount()).toBe(2);
});

it('refreshes the saved count after a pre-save sidebar request finishes', async () => {
  const { api, state, solid } = ctx;
  await ctx.queueLoadedLibrary({ scope: { kind: 'all' }, items: [] });
  const stale = deferSidebar(api, { saved: 1 });
  const refreshing = state.refreshSidebar();
  ctx.queueSidebar({ saved: 2 });
  vi.mocked(api.savedPagesApi.saveFeedItem).mockResolvedValueOnce(
    makePage({ id: uuid(1019) })
  );
  await state.saveFeedItemToLater(uuid(1007));
  stale.resolve();
  await refreshing;
  solid.flush();

  expect(state.savedUnreadCount()).toBe(2);
});

it('renders a cached row immediately and then refreshes it from the server', async () => {
  const { state, solid } = ctx;
  await ctx.queueLoadedLibrary({
    scope: { kind: 'later' },
    items: [makePage({ id: uuid(1018), read: true, title: 'Cached' })],
  });

  const remote = deferResult(ctx.api.savedPagesApi.getById);
  const opening = state.openArticleByRoute({ kind: 'later' }, uuid(1018));
  solid.flush();

  expect(state.openArticle()?.title).toBe('Cached');
  expect(state.loadingArticle()).toBe(true);

  remote.resolve(makePage({ id: uuid(1018), read: true, title: 'Fresh' }));
  await opening;
  solid.flush();

  expect(state.openArticle()?.title).toBe('Fresh');
  expect(state.loadingArticle()).toBe(false);
});

it('renders the empty reader when the remote lookup returns null', async () => {
  const { state, solid, ui } = ctx;
  await ctx.queueLoadedLibrary({
    scope: { kind: 'later' },
    items: [makePage({ id: uuid(1018), read: true })],
  });

  vi.mocked(ctx.api.savedPagesApi.getById).mockResolvedValueOnce(null);
  await state.openArticleByRoute({ kind: 'later' }, uuid(1018));
  solid.flush();

  expect(state.openArticleId()).toBe(uuid(1018));
  expect(state.openArticle()).toBeNull();
  expect(state.loadingArticle()).toBe(false);
  expect(ui.currentToast()).toBeNull();
});

it('reader navigation: lets the latest navigation win over a slow earlier response', async () => {
  const { state, solid } = ctx;
  await ctx.queueLoadedLibrary({
    scope: { kind: 'all' },
    items: [makeItem({ id: uuid(1007), feedId: uuid(1001), read: true })],
    feeds: [],
  });

  const slow = deferResult(ctx.api.feedItemsApi.getById);
  const openingA = state.openArticleByRoute({ kind: 'all' }, uuid(1007));
  vi.mocked(ctx.api.feedItemsApi.getById).mockResolvedValueOnce(
    makeItem({ id: uuid(1008), feedId: uuid(1001), read: true })
  );
  await state.openArticleByRoute({ kind: 'all' }, uuid(1008));
  solid.flush();

  slow.resolve(
    makeItem({
      id: uuid(1007),
      feedId: uuid(1001),
      read: true,
      title: 'Stale',
    })
  );
  await openingA;
  solid.flush();

  expect(state.openArticleId()).toBe(uuid(1008));
  expect(state.openArticle()?.id).toBe(uuid(1008));
});

it('marks an opened unread article read', async () => {
  const { state, solid } = ctx;
  vi.mocked(ctx.api.savedPagesApi.getById).mockResolvedValueOnce(
    makePage({ id: uuid(1018) })
  );
  vi.mocked(ctx.api.savedPagesApi.setRead).mockResolvedValueOnce(undefined);

  await state.openArticleByRoute({ kind: 'later' }, uuid(1018));
  solid.flush();

  expect(state.openArticle()?.read).toBe(true);
  expect(ctx.api.savedPagesApi.setRead).toHaveBeenCalledExactlyOnceWith(
    uuid(1018),
    true
  );
  expect(
    vi.mocked(ctx.api.savedPagesApi.getById).mock.invocationCallOrder[0]
  ).toBeLessThan(
    vi.mocked(ctx.api.savedPagesApi.setRead).mock.invocationCallOrder[0]
  );
});

it('refreshes open article in scope without resetting mode, selection, or auto-marking read', async () => {
  const { state, solid, api } = ctx;
  const { savedPagesApi } = api;
  const release = mountLibraryViewport(state);
  await ctx.queueLoadedLibrary({
    scope: { kind: 'later' },
    items: [makePage({ id: uuid(1018), read: true })],
    feeds: [],
  });
  vi.mocked(savedPagesApi.getById).mockResolvedValueOnce(
    makePage({ id: uuid(1018), read: true })
  );
  await state.openArticleByRoute({ kind: 'later' }, uuid(1018));
  state.toggleEmbeddedMode();
  vi.mocked(savedPagesApi.setRead).mockResolvedValueOnce(undefined);
  const opened = state.openArticle();
  expect(opened).not.toBeNull();
  if (opened !== null) await state.toggleArticleRead(opened, false);
  solid.flush();
  expect(state.openArticle()?.read).toBe(false);

  vi.mocked(savedPagesApi.markAllRead).mockResolvedValueOnce(undefined);
  const items = [makePage({ id: uuid(1018), read: true })];
  vi.mocked(savedPagesApi.order).mockResolvedValueOnce(
    savedOrder(items, BOUNDARY)
  );
  vi.mocked(savedPagesApi.getById).mockResolvedValueOnce(items[0]);
  vi.mocked(savedPagesApi.byIds).mockResolvedValueOnce({ items });

  await state.markScopeAllRead({ kind: 'later' });
  solid.flush();

  expect(vi.mocked(savedPagesApi.getById).mock.calls).toEqual([
    [uuid(1018)],
    [uuid(1018)],
  ]);
  expect(savedPagesApi.setRead).toHaveBeenCalledExactlyOnceWith(
    uuid(1018),
    false
  );
  expect(state.openArticleId()).toBe(uuid(1018));
  expect(state.displayMode()).toBe('embedded');
  expect(state.openArticle()?.read).toBe(true);
  release();
});

it('refreshOpenArticle: skips detail fetch when open article is outside marked scope and drops stale refreshes', async () => {
  const { state, solid } = ctx;
  await ctx.queueLoadedLibrary({
    scope: { kind: 'later' },
    items: [makePage({ id: uuid(1018), read: true })],
  });
  vi.mocked(ctx.api.savedPagesApi.getById).mockResolvedValueOnce(
    makePage({ id: uuid(1018), read: true })
  );
  await state.openArticleByRoute({ kind: 'later' }, uuid(1018));

  await state.refreshOpenArticle((row) => row.kind === 'feed');
  expect(ctx.api.savedPagesApi.getById).toHaveBeenCalledExactlyOnceWith(
    uuid(1018)
  );

  const slowRefresh = deferResult(ctx.api.savedPagesApi.getById);
  const refreshing = state.refreshOpenArticle((row) => row.kind === 'later');
  vi.mocked(ctx.api.savedPagesApi.getById).mockResolvedValueOnce(
    makePage({ id: uuid(1019), read: true })
  );
  await state.openArticleByRoute({ kind: 'later' }, uuid(1019));
  slowRefresh.resolve(makePage({ id: uuid(1018), read: true, title: 'Old' }));
  await refreshing;
  solid.flush();
  expect(state.openArticleId()).toBe(uuid(1019));
});
