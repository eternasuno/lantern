import { beforeEach, expect, it, vi } from 'vitest';
import { deferResult, deferSidebar } from './support/d-state-mocks';
import {
  createStateTestContext,
  makeFeed,
  makeItem,
  makePage,
  requireArticle,
  uuid,
} from './support/state-fixture';

const ctx = createStateTestContext();

beforeEach(async () => {
  await ctx.reset();
});

it('starts a feed item in its feed reader mode and extracts automatically', async () => {
  const { state, solid } = ctx;
  await ctx.queueLoadedLibrary({
    scope: { kind: 'feed', feedId: uuid(1001) },
    items: [makeItem({ id: uuid(1007), feedId: uuid(1001), read: true })],
    feeds: [makeFeed({ id: uuid(1001), readerMode: 'extracted' })],
  });

  vi.mocked(ctx.api.feedItemsApi.getById).mockResolvedValueOnce(
    makeItem({ id: uuid(1007), feedId: uuid(1001), read: true })
  );
  vi.mocked(ctx.api.feedItemsApi.extract).mockResolvedValueOnce(
    makeItem({
      id: uuid(1007),
      feedId: uuid(1001),
      read: true,
      extractedContent: '<p>x</p>',
    })
  );

  await state.openArticleByRoute(
    { kind: 'feed', feedId: uuid(1001) },
    uuid(1007)
  );
  solid.flush();

  expect(state.displayMode()).toBe('extracted');
  const opened = state.openArticle();
  expect(
    opened !== null && opened.kind === 'feed'
      ? opened.extractedContent
      : undefined
  ).toBe('<p>x</p>');
  const firstRow = requireArticle(state, state.rowIds()[0]);
  expect(firstRow.kind === 'feed' ? firstRow.extractedContent : undefined).toBe(
    '<p>x</p>'
  );
  expect(ctx.api.feedItemsApi.extract).toHaveBeenCalledExactlyOnceWith(
    uuid(1007)
  );
  expect(state.extracting()).toBe(false);
});

it('keeps a feed item without a URL in default mode even in an extracted feed', async () => {
  const { api, state } = ctx;
  const feedId = uuid(1001);
  const article = makeItem({
    id: uuid(1007),
    feedId,
    read: true,
    url: undefined,
  });
  const scope = { kind: 'feed', feedId } as const;
  await ctx.queueLoadedLibrary({
    scope,
    items: [article],
    feeds: [makeFeed({ id: feedId, readerMode: 'extracted' })],
  });
  vi.mocked(api.feedItemsApi.getById).mockResolvedValueOnce(article);

  await state.openArticleByRoute(scope, article.id);
  expect(state.displayMode()).toBe('default');
  await state.toggleExtractedMode();
  expect(state.displayMode()).toBe('default');
  state.toggleEmbeddedMode();
  expect(state.displayMode()).toBe('default');
  expect(api.feedItemsApi.extract).not.toHaveBeenCalled();
});

it.each([
  { mode: 'embedded', sameUrl: true },
  { mode: 'embedded', sameUrl: false },
  { mode: 'extracted', sameUrl: true },
  { mode: 'extracted', sameUrl: false },
] as const)(
  'drops $mode mode after the open item loses its URL (restores original URL: $sameUrl)',
  async ({ mode, sameUrl }) => {
    const { api, state } = ctx;
    const feedId = uuid(1001);
    const scope = { kind: 'feed', feedId } as const;
    const article = makeItem({ id: uuid(1007), feedId, read: true });
    vi.mocked(api.feedItemsApi.getById).mockResolvedValueOnce(article);
    await ctx.queueLoadedLibrary({
      scope,
      items: [article],
      feeds: [makeFeed({ id: feedId })],
    });
    await state.openArticleByRoute(scope, article.id);

    if (mode === 'embedded') {
      state.toggleEmbeddedMode();
    } else {
      vi.mocked(api.feedItemsApi.extract).mockResolvedValueOnce({
        ...article,
        extractedContent: '<p>Extracted body</p>',
      });
      await state.toggleExtractedMode();
    }

    expect(state.displayMode()).toBe(mode);

    vi.mocked(api.feedItemsApi.getById).mockResolvedValueOnce({
      ...article,
      url: undefined,
    });
    await state.refreshOpenArticle(() => true);
    expect(state.openArticle()?.id).toBe(article.id);
    expect(state.openArticle()?.url).toBeUndefined();
    expect(state.displayMode()).toBe('default');

    const url = sameUrl ? article.url : 'https://example.com/refreshed';
    vi.mocked(api.feedItemsApi.getById).mockResolvedValueOnce({
      ...article,
      url,
    });
    await state.refreshOpenArticle(() => true);
    expect(state.openArticle()?.id).toBe(article.id);
    expect(state.openArticle()?.url).toBe(url);
    expect(state.openArticle()).not.toHaveProperty('extractedContent');
    expect(state.displayMode()).toBe('default');
  }
);

it('renders article text immediately and commits feed readerMode once sidebar resolves', async () => {
  const { state, solid } = ctx;
  const sidebarPending = deferSidebar(ctx.api, {
    feeds: [makeFeed({ id: uuid(1001), readerMode: 'extracted' })],
  });

  const sidebarPromise = state.refreshSidebar();
  vi.mocked(ctx.api.feedItemsApi.getById).mockResolvedValueOnce(
    makeItem({
      id: uuid(1007),
      feedId: uuid(1001),
      read: true,
      title: 'Item i1',
    })
  );

  const opening = state.openArticleByRoute(
    { kind: 'feed', feedId: uuid(1001) },
    uuid(1007)
  );

  await vi.waitFor(() => {
    solid.flush();
    expect(state.openArticle()?.title).toBe('Item i1');
  });
  expect(state.loadingArticle()).toBe(false);

  vi.mocked(ctx.api.feedItemsApi.extract).mockResolvedValueOnce(
    makeItem({
      id: uuid(1007),
      feedId: uuid(1001),
      read: true,
      extractedContent: '<p>extracted</p>',
    })
  );
  sidebarPending.resolve();
  await Promise.all([sidebarPromise, opening]);
  solid.flush();

  expect(state.displayMode()).toBe('extracted');
  const opened = state.openArticle();
  expect(
    opened !== null && opened.kind === 'feed'
      ? opened.extractedContent
      : undefined
  ).toBe('<p>extracted</p>');
});

it('uses the feed reader mode after auto-read invalidates the cold deep-link sidebar refresh', async () => {
  const { api, state } = ctx;
  const feedId = uuid(1001);
  const itemId = uuid(1007);
  const feeds = [makeFeed({ id: feedId, readerMode: 'extracted' })];
  const initial = deferSidebar(api, { feeds });
  const trailing = deferSidebar(api, { feeds });
  const patch = deferResult(api.feedItemsApi.setRead);
  vi.mocked(api.feedItemsApi.getById).mockResolvedValueOnce(
    makeItem({ id: itemId, feedId, read: false, extractedContent: '<p>x</p>' })
  );

  const refreshing = state.refreshSidebar();
  const opening = state.openArticleByRoute({ kind: 'feed', feedId }, itemId);
  await vi.waitFor(() => {
    expect(api.feedItemsApi.setRead).toHaveBeenCalledExactlyOnceWith(
      itemId,
      true
    );
  });

  const initialResponses = [
    vi.mocked(api.feedsApi.list).mock.results[0].value,
    vi.mocked(api.foldersApi.list).mock.results[0].value,
    vi.mocked(api.feedsApi.unreadCounts).mock.results[0].value,
    vi.mocked(api.savedPagesApi.unreadCount).mock.results[0].value,
  ];
  initial.resolve();
  await Promise.all(initialResponses);
  expect(state.feeds()).toEqual([]);

  patch.resolve();
  await vi.waitFor(() => expect(api.feedsApi.list).toHaveBeenCalledTimes(2));
  trailing.resolve();
  await Promise.all([refreshing, opening]);

  expect(state.displayMode()).toBe('extracted');
});

it('preserves manual mode changes made while cold deep-link feed preference is resolving', async () => {
  const { state, solid } = ctx;
  const sidebarPending = deferSidebar(ctx.api, {
    feeds: [makeFeed({ id: uuid(1001), readerMode: 'extracted' })],
  });

  const sidebarPromise = state.refreshSidebar();
  vi.mocked(ctx.api.feedItemsApi.getById).mockResolvedValueOnce(
    makeItem({ id: uuid(1007), feedId: uuid(1001), read: true })
  );
  const opening = state.openArticleByRoute(
    { kind: 'feed', feedId: uuid(1001) },
    uuid(1007)
  );

  await vi.waitFor(() => {
    solid.flush();
    expect(state.openArticle()?.id).toBe(uuid(1007));
  });

  state.toggleEmbeddedMode();
  solid.flush();
  expect(state.displayMode()).toBe('embedded');

  sidebarPending.resolve();
  await Promise.all([sidebarPromise, opening]);
  solid.flush();

  expect(state.displayMode()).toBe('embedded');
  expect(ctx.api.feedItemsApi.extract).not.toHaveBeenCalled();
});

it('starts saved pages in default and honours the extracted feed mode', async () => {
  const { state, solid } = ctx;
  vi.mocked(ctx.api.savedPagesApi.getById).mockResolvedValueOnce(
    makePage({ id: uuid(1018), read: true })
  );
  await state.openArticleByRoute({ kind: 'later' }, uuid(1018));
  solid.flush();
  expect(state.displayMode()).toBe('default');

  const cached = makeItem({
    id: uuid(1007),
    feedId: uuid(1001),
    read: true,
    extractedContent: '<p>cached</p>',
  });
  await ctx.queueLoadedLibrary({
    scope: { kind: 'feed', feedId: uuid(1001) },
    items: [cached],
    feeds: [makeFeed({ id: uuid(1001), readerMode: 'extracted' })],
  });
  vi.mocked(ctx.api.feedItemsApi.getById).mockResolvedValueOnce(cached);
  await state.openArticleByRoute(
    { kind: 'feed', feedId: uuid(1001) },
    uuid(1007)
  );
  solid.flush();
  expect(state.displayMode()).toBe('extracted');
});

it('toggles extracted mode and reuses cached content', async () => {
  const { state, solid } = ctx;
  await ctx.queueLoadedLibrary({
    scope: { kind: 'feed', feedId: uuid(1001) },
    items: [
      makeItem({
        id: uuid(1007),
        feedId: uuid(1001),
        read: true,
        extractedContent: '<p>cached</p>',
      }),
    ],
    feeds: [makeFeed({ id: uuid(1001) })],
  });
  vi.mocked(ctx.api.feedItemsApi.getById).mockResolvedValueOnce(
    makeItem({
      id: uuid(1007),
      feedId: uuid(1001),
      read: true,
      extractedContent: '<p>cached</p>',
    })
  );
  await state.openArticleByRoute(
    { kind: 'feed', feedId: uuid(1001) },
    uuid(1007)
  );
  solid.flush();

  await state.toggleExtractedMode();
  solid.flush();
  expect(state.displayMode()).toBe('extracted');
  expect(ctx.api.feedItemsApi.extract).not.toHaveBeenCalled();

  await state.toggleExtractedMode();
  solid.flush();
  expect(state.displayMode()).toBe('default');
});
