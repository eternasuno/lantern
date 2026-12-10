import { beforeEach, describe, expect, it, vi } from 'vitest';
import { deferResult } from './support/d-state-mocks';
import { openReadFeedItem } from './support/library-records';
import {
  createStateTestContext,
  loadWindowedScope,
  makeFeed,
  makeItem,
  makePage,
  requireArticle,
  savedOrder,
  uuid,
} from './support/state-fixture';

const BOUNDARY = '019363b8-0000-7000-8000-000000000000';

const ctx = createStateTestContext();

beforeEach(async () => {
  await ctx.reset();
});

it('reverts to default and toasts when extraction fails', async () => {
  const { state, solid, ui, i18n } = ctx;
  await openReadFeedItem(ctx);

  vi.mocked(ctx.api.feedItemsApi.extract).mockRejectedValueOnce(
    new ctx.api.ApiError('ArticleEmptyContent', 422)
  );
  await state.toggleExtractedMode();
  solid.flush();

  expect(state.displayMode()).toBe('default');
  expect(state.extracting()).toBe(false);
  expect(ui.currentToast()?.message).toBe(
    i18n.translateErrorCode('ArticleEmptyContent')
  );
});

it('reader extraction: does not start a second POST when toggling back to original and back', async () => {
  const { state, solid } = ctx;
  await openReadFeedItem(ctx);

  const extractPending = deferResult(ctx.api.feedItemsApi.extract);
  const first = state.toggleExtractedMode();
  expect(ctx.api.feedItemsApi.extract).toHaveBeenCalledExactlyOnceWith(
    uuid(1007)
  );
  expect(state.extracting()).toBe(true);
  await state.toggleExtractedMode();
  expect(state.displayMode()).toBe('default');

  const second = state.toggleExtractedMode();
  expect(state.displayMode()).toBe('extracted');
  expect(ctx.api.feedItemsApi.extract).toHaveBeenCalledTimes(1);

  const extractedItem = makeItem({
    id: uuid(1007),
    feedId: uuid(1001),
    read: true,
    extractedContent: '<p>extracted</p>',
  });
  extractPending.resolve(extractedItem);
  await Promise.all([first, second]);
  solid.flush();

  expect(state.extracting()).toBe(false);
  const opened = state.openArticle();
  expect(opened?.kind === 'feed' ? opened.extractedContent : undefined).toBe(
    '<p>extracted</p>'
  );
});

const makeExtractedItem = (id: string, extractedContent: string) =>
  makeItem({ id, feedId: uuid(1001), read: true, extractedContent });

it.each([
  { response: 'the previous URL', matchesUrl: false, hasBody: true },
  { response: 'no extracted body', matchesUrl: true, hasBody: false },
  {
    response: 'the current URL and an extracted body',
    matchesUrl: true,
    hasBody: true,
  },
])(
  'handles an extraction response with $response',
  async ({ matchesUrl, hasBody }) => {
    const { state, api, ui, solid } = ctx;
    await openReadFeedItem(ctx);
    const item = makeItem({ id: uuid(1007), feedId: uuid(1001), read: true });

    const pending = deferResult(api.feedItemsApi.extract);
    const extracting = state.toggleExtractedMode();
    expect(state.displayMode()).toBe('extracted');

    const refreshed = { ...item, url: 'https://example.com/refreshed' };
    vi.mocked(api.feedItemsApi.getById).mockResolvedValueOnce(refreshed);
    await state.refreshOpenArticle(() => true);
    expect(requireArticle(state, item.id).url).toBe(refreshed.url);

    const extractedContent = '<p>Extracted body</p>';
    const response = matchesUrl ? refreshed : item;
    pending.resolve(hasBody ? { ...response, extractedContent } : response);
    await extracting;
    solid.flush();

    const cached = requireArticle(state, item.id);
    if (cached.kind !== 'feed') throw new Error('Expected a feed item');

    const acceptsBody = matchesUrl && hasBody;
    expect(cached.url).toBe(refreshed.url);
    expect(cached.extractedContent).toBe(
      acceptsBody ? extractedContent : undefined
    );
    expect(state.displayMode()).toBe('default');
    expect(state.extracting()).toBe(false);
    expect(ui.currentToast()).toBeNull();
  }
);

it('discards extracted content when the refreshed item and response both omit the URL', async () => {
  const { state, api, ui } = ctx;
  await openReadFeedItem(ctx);
  const article = makeItem({
    id: uuid(1007),
    feedId: uuid(1001),
    read: true,
    url: undefined,
  });
  const pending = deferResult(api.feedItemsApi.extract);
  const extracting = state.toggleExtractedMode();

  vi.mocked(api.feedItemsApi.getById).mockResolvedValueOnce(article);
  await state.refreshOpenArticle(() => true);
  pending.resolve({ ...article, extractedContent: '<p>Stale extraction</p>' });
  await extracting;

  expect(state.openArticle()?.url).toBeUndefined();
  expect(state.openArticle()).not.toHaveProperty('extractedContent');
  expect(state.displayMode()).toBe('default');
  expect(ui.currentToast()).toBeNull();
});

it('does not let a stale extraction finally clear a newer extraction flag', async () => {
  const { state, solid } = ctx;
  const scope = { kind: 'feed', feedId: uuid(1001) } as const;
  await ctx.queueLoadedLibrary({
    scope,
    items: [
      makeItem({ id: uuid(1007), feedId: uuid(1001), read: true }),
      makeItem({ id: uuid(1008), feedId: uuid(1001), read: true }),
    ],
    feeds: [makeFeed({ id: uuid(1001) })],
  });

  vi.mocked(ctx.api.feedItemsApi.getById).mockResolvedValueOnce(
    makeItem({ id: uuid(1007), feedId: uuid(1001), read: true })
  );
  await state.openArticleByRoute(scope, uuid(1007));
  const extractA = deferResult(ctx.api.feedItemsApi.extract);
  const runningA = state.toggleExtractedMode();
  expect(state.extracting()).toBe(true);

  vi.mocked(ctx.api.feedItemsApi.getById).mockResolvedValueOnce(
    makeItem({ id: uuid(1008), feedId: uuid(1001), read: true })
  );
  await state.openArticleByRoute(scope, uuid(1008));
  const extractB = deferResult(ctx.api.feedItemsApi.extract);
  const runningB = state.toggleExtractedMode();
  expect(state.extracting()).toBe(true);

  extractA.resolve(makeExtractedItem(uuid(1007), '<p>extracted A</p>'));
  await runningA;
  solid.flush();
  expect(state.extracting()).toBe(true);
  expect(state.openArticleId()).toBe(uuid(1008));
  expect(state.displayMode()).toBe('extracted');

  extractB.resolve(makeExtractedItem(uuid(1008), '<p>extracted B</p>'));
  await runningB;
  solid.flush();
  expect(state.extracting()).toBe(false);
  expect(state.openArticleId()).toBe(uuid(1008));
  expect(state.displayMode()).toBe('extracted');
});

it('derives adjacent articles from the loaded list only', async () => {
  const { state, solid } = ctx;
  await ctx.queueLoadedLibrary({
    scope: { kind: 'later' },
    items: [
      makePage({ id: uuid(1018), read: true }),
      makePage({ id: uuid(1019), read: true }),
      makePage({ id: uuid(1020), read: true }),
    ],
  });

  vi.mocked(ctx.api.savedPagesApi.getById).mockResolvedValueOnce(
    makePage({ id: uuid(1019), read: true })
  );
  await state.openArticleByRoute({ kind: 'later' }, uuid(1019));
  solid.flush();
  expect(state.adjacentArticleIds()).toEqual({
    prevId: uuid(1018),
    nextId: uuid(1020),
  });

  vi.mocked(ctx.api.savedPagesApi.getById).mockResolvedValueOnce(
    makePage({ id: uuid(1021), read: true })
  );
  await state.openArticleByRoute({ kind: 'later' }, uuid(1021));
  solid.flush();
  expect(state.adjacentArticleIds()).toEqual({ prevId: null, nextId: null });
});

describe('record store sync and eviction', () => {
  it('keeps the open article in sync when toggling read state', async () => {
    const { state, solid } = ctx;
    vi.mocked(ctx.api.savedPagesApi.getById).mockResolvedValueOnce(
      makePage({ id: uuid(1021), read: true })
    );
    await state.openArticleByRoute({ kind: 'later' }, uuid(1021));
    solid.flush();
    expect(state.openArticle()?.read).toBe(true);

    vi.mocked(ctx.api.savedPagesApi.setRead).mockResolvedValueOnce(undefined);
    await state.toggleArticleRead(requireArticle(state, uuid(1021)), false);
    solid.flush();

    expect(state.openArticle()?.read).toBe(false);
    expect(state.savedUnreadCount()).toBe(1);
  });

  it('retains deep-linked records across list reloads and evicts them when closed', async () => {
    const { state, solid } = ctx;
    await ctx.queueLoadedLibrary({
      scope: { kind: 'later' },
      items: [makePage({ id: uuid(1018), read: true })],
    });

    vi.mocked(ctx.api.savedPagesApi.getById).mockResolvedValueOnce(
      makePage({ id: uuid(1021), read: true })
    );
    await state.openArticleByRoute({ kind: 'later' }, uuid(1021));
    solid.flush();
    expect(state.articleById(uuid(1021))?.id).toBe(uuid(1021));

    // Reloading list evicts p1 (old list row) while retaining deep-linked p9 for the reader.
    const items = [makePage({ id: uuid(1019), read: true })];
    vi.mocked(ctx.api.savedPagesApi.order).mockResolvedValueOnce(
      savedOrder(items, BOUNDARY)
    );
    vi.mocked(ctx.api.savedPagesApi.byIds).mockResolvedValueOnce({ items });
    await loadWindowedScope(state, { kind: 'later' }, false);
    solid.flush();
    expect(state.articleById(uuid(1018))).toBeNull();
    expect(state.articleById(uuid(1021))?.id).toBe(uuid(1021));
    expect(state.openArticle()?.id).toBe(uuid(1021));

    // Closing the reader evicts p9 since neither view needs it.
    await state.openArticleByRoute({ kind: 'later' }, null);
    solid.flush();
    expect(state.articleById(uuid(1021))).toBeNull();
    expect(state.articleById(uuid(1019))?.id).toBe(uuid(1019));
  });
});
