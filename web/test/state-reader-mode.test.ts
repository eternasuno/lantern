import { beforeEach, describe, expect, it, vi } from 'vitest';
import { deferSidebar } from './support/d-state-mocks';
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

describe('feed starting mode', () => {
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
    expect(
      firstRow.kind === 'feed' ? firstRow.extractedContent : undefined
    ).toBe('<p>x</p>');
    expect(ctx.api.feedItemsApi.extract).toHaveBeenCalledExactlyOnceWith(
      uuid(1007)
    );
    expect(state.extracting()).toBe(false);
  });
});

describe('cold deep link: resolves feed mode', () => {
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
});

describe('cold deep link: preserves manual mode', () => {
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
});

describe('saved and embedded modes', () => {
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
});

describe('extracted toggle', () => {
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
});
