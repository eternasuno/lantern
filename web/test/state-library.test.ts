import { beforeEach, describe, expect, it, vi } from 'vitest';
import {
  createStateTestContext,
  feedOrder,
  loadWindowedScope,
  makeFeed,
  makeItem,
  makePage,
  requireArticle,
  uuid,
} from './support/state-fixture';

const B = '019363b8-0000-7000-8000-000000000001';

const ctx = createStateTestContext();

beforeEach(async () => {
  await ctx.reset();
});

describe('first page load', () => {
  it('loads the saved-page snapshot and initial batch', async () => {
    const { state } = ctx;
    await ctx.queueLoadedLibrary({
      scope: { kind: 'later' },
      items: [
        makePage({ id: uuid(1018) }),
        makePage({ id: uuid(1019), read: true }),
      ],
    });

    expect(ctx.api.savedPagesApi.order).toHaveBeenCalledWith({ unread: false });
    expect(state.rowIds()).toHaveLength(2);
    expect(requireArticle(state, state.rowIds()[0]).kind).toBe('later');
    expect(
      state.articleSource(requireArticle(state, state.rowIds()[0]))
    ).toEqual({
      title: 'example.com',
      iconSrcs: ['https://example.com/favicon.ico'],
    });
    expect(state.activeScope()).toEqual({ kind: 'later' });
    expect(state.snapshotLoading()).toBe(false);
    expect(state.snapshotError()).toBeNull();
  });
});

describe('first page params', () => {
  it('passes unread on single-feed snapshots', async () => {
    const { state, solid } = ctx;
    const order = vi.mocked(ctx.api.feedsApi.itemsOrder);
    order.mockResolvedValueOnce(feedOrder([], B));
    await state.loadScopeFirstPage({ kind: 'feed', feedId: uuid(1001) }, true);
    solid.flush();
    expect(order).toHaveBeenCalledWith(uuid(1001), { unread: true });
    expect(state.listBoundary()).toBe(B);
    expect(state.activeUnreadOnly()).toBe(true);
  });

  it('keeps the routed article in unread-only snapshots (LIB-FILTER-1)', async () => {
    const { state } = ctx;
    const feedOrderMock = vi.mocked(ctx.api.feedItemsApi.order);
    const savedOrderMock = vi.mocked(ctx.api.savedPagesApi.order);
    const open = uuid(1007);
    state.setRouteArticleId(open);
    try {
      feedOrderMock.mockResolvedValueOnce(feedOrder([], B));
      await state.loadScopeFirstPage({ kind: 'all' }, true);
      expect(feedOrderMock).toHaveBeenNthCalledWith(1, {
        unread: true,
        keep: open,
      });

      savedOrderMock.mockResolvedValueOnce({ boundary: B, ids: [] });
      await state.loadScopeFirstPage({ kind: 'later' }, true);
      expect(savedOrderMock).toHaveBeenCalledWith({ unread: true, keep: open });

      feedOrderMock.mockResolvedValueOnce(feedOrder([], B));
      await state.loadScopeFirstPage({ kind: 'all' }, false);
      expect(feedOrderMock).toHaveBeenNthCalledWith(2, { unread: false });
    } finally {
      state.setRouteArticleId(null);
    }
  });
});

describe('routed article changes during a load', () => {
  it('refetches with the new keep when the route moves to another article before the snapshot arrives', async () => {
    const { state, solid } = ctx;
    const [a, b] = [uuid(1007), uuid(1008)];
    state.setRouteArticleId(a);
    try {
      const order = vi.mocked(ctx.api.feedItemsApi.order);
      const stale = Promise.withResolvers<Awaited<ReturnType<typeof order>>>();
      order.mockReturnValueOnce(stale.promise);
      const load = state.loadScopeFirstPage({ kind: 'all' }, true);
      state.setRouteArticleId(b);
      order.mockResolvedValueOnce(
        feedOrder([makeItem({ id: b, feedId: uuid(1001), read: true })], B)
      );
      stale.resolve(feedOrder([], B));
      await load;
      solid.flush();

      expect(order).toHaveBeenNthCalledWith(1, { unread: true, keep: a });
      expect(order).toHaveBeenNthCalledWith(2, { unread: true, keep: b });
      expect(state.rowIds()).toEqual([b]);
    } finally {
      state.setRouteArticleId(null);
    }
  });
});

describe('scope endpoints', () => {
  it('uses the folder and all-feeds endpoints', async () => {
    const { state, solid } = ctx;
    const items = [makeItem({ id: uuid(1007), feedId: uuid(1001) })];
    const { feedItemsApi, foldersApi } = ctx.api;
    vi.mocked(foldersApi.itemsOrder).mockResolvedValueOnce(feedOrder(items, B));
    vi.mocked(feedItemsApi.byIds).mockResolvedValueOnce({ items });
    await loadWindowedScope(state, { kind: 'folder', folderId: 'd1' }, false);
    solid.flush();
    expect(foldersApi.itemsOrder).toHaveBeenCalledWith('d1', { unread: false });
    expect(requireArticle(state, state.rowIds()[0]).kind).toBe('feed');

    vi.mocked(feedItemsApi.order).mockResolvedValueOnce(feedOrder([], B));
    await loadWindowedScope(state, { kind: 'all' }, false);
    expect(feedItemsApi.order).toHaveBeenCalledWith({ unread: false });
    expect(state.rowIds()).toHaveLength(0);
  });
});

describe('row labels', () => {
  it('labels feed rows with feed title and icon candidates', async () => {
    const { state } = ctx;
    await ctx.queueLoadedLibrary({
      scope: { kind: 'all' },
      items: [
        makeItem({ id: uuid(1007), feedId: uuid(1001) }),
        makeItem({ id: uuid(1008), feedId: uuid(1002) }),
      ],
      feeds: [
        makeFeed({
          id: uuid(1001),
          title: 'Go Blog',
          url: 'https://go.dev/blog/feed.atom',
          siteUrl: 'https://go.dev/blog/',
          iconUrl: 'https://go.dev/images/go-logo.png',
        }),
        makeFeed({
          id: uuid(1002),
          title: 'Plain',
          url: 'https://plain.example/rss',
          siteUrl: 'https://plain.example/',
        }),
      ],
    });

    expect(requireArticle(state, state.rowIds()[0]).kind).toBe('feed');
    expect(
      state.articleSource(requireArticle(state, state.rowIds()[0]))
    ).toEqual({
      title: 'Go Blog',
      iconSrcs: [
        'https://go.dev/images/go-logo.png',
        'https://go.dev/favicon.ico',
      ],
    });
    expect(
      state.articleSource(requireArticle(state, state.rowIds()[1]))
    ).toEqual({
      title: 'Plain',
      iconSrcs: ['https://plain.example/favicon.ico'],
    });
  });
});

describe('feed icon source', () => {
  it('never derives a feed icon from the subscribed feed URL', async () => {
    const { state } = ctx;
    await ctx.queueLoadedLibrary({
      scope: { kind: 'all' },
      items: [
        makeItem({ id: uuid(1007), feedId: uuid(1001) }),
        makeItem({ id: uuid(1008), feedId: uuid(1002) }),
        makeItem({ id: uuid(1009), feedId: uuid(1003) }),
      ],
      feeds: [
        makeFeed({
          id: uuid(1001),
          title: 'Generated',
          url: 'https://rsshub.example/twitter/user/alice',
          siteUrl: 'https://twitter.example/alice',
        }),
        makeFeed({
          id: uuid(1002),
          title: 'No site',
          url: 'https://rsshub.example/blog/bob',
        }),
        makeFeed({
          id: uuid(1003),
          title: 'Declared icon only',
          url: 'https://rsshub.example/blog/carol',
          iconUrl: 'https://carol.example/icon.png',
        }),
      ],
    });

    expect(
      state.articleSource(requireArticle(state, state.rowIds()[0])).iconSrcs
    ).toEqual(['https://twitter.example/favicon.ico']);
    expect(
      state.articleSource(requireArticle(state, state.rowIds()[1])).iconSrcs
    ).toEqual([]);
    expect(
      state.articleSource(requireArticle(state, state.rowIds()[2])).iconSrcs
    ).toEqual(['https://carol.example/icon.png']);
  });
});

describe('feed icon candidates', () => {
  it('deduplicates feed iconUrl and returns empty candidates when feed is unknown', async () => {
    const { state } = ctx;
    await ctx.queueLoadedLibrary({
      scope: { kind: 'all' },
      items: [
        makeItem({ id: uuid(1007), feedId: uuid(1001) }),
        makeItem({ id: uuid(1008), feedId: uuid(1015) }),
      ],
      feeds: [
        makeFeed({
          id: uuid(1001),
          title: 'Favicon Feed',
          url: 'https://fav.example/rss.xml',
          siteUrl: 'https://fav.example/',
          iconUrl: 'https://fav.example/favicon.ico',
        }),
      ],
    });

    expect(
      state.articleSource(requireArticle(state, state.rowIds()[0]))
    ).toEqual({
      title: 'Favicon Feed',
      iconSrcs: ['https://fav.example/favicon.ico'],
    });
    expect(
      state.articleSource(requireArticle(state, state.rowIds()[1]))
    ).toEqual({
      title: '',
      iconSrcs: [],
    });
  });
});
