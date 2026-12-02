import { flush } from 'solid-js';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  type FeedItem,
  feedItemsApi,
  feedsApi,
  foldersApi,
  type SavedPage,
  savedPagesApi,
} from '../src/api';
import { ArticleBody } from '../src/components/ArticleBody';
import { FONT_FAMILIES } from '../src/components/articleTypography';
import { ReaderStoredBody } from '../src/components/ReaderArticle';
import { ReaderPane } from '../src/components/ReaderPane';
import {
  deleteOpenArticle,
  saveOpenArticle,
} from '../src/components/readerActions';
import { setLocale } from '../src/i18n';
import * as state from '../src/state';
import { mount, setupInteractions } from './support/list-helpers';
import { makeItem, makePage, uuid } from './support/state-fixture';

setupInteractions();

const bodyOf = (root: ParentNode): HTMLElement =>
  root.querySelector('.article-body') as HTMLElement;

const typography = (body: HTMLElement) => ({
  size: body.style.getPropertyValue('--article-font-size'),
  family: body.style.getPropertyValue('--article-font-family'),
  lineHeight: body.style.getPropertyValue('--article-line-height'),
});

const makeFeedArticle = (id: string): state.LibraryArticle => ({
  ...makeItem({ id, feedId: 'f1', read: true }),
  kind: 'feed',
});

const makeSavedArticle = (id: string): state.LibraryArticle => ({
  ...makePage({ id, read: true }),
  kind: 'later',
});

const makeNav = () => ({
  listUrl: () => '/later',
  laterUrl: () => '/later',
  articleUrl: (id: string) => `/later/${id}`,
  onNavigate: vi.fn(),
});

beforeEach(() => {
  state.clearReaderState();
  state.clearLibraryState();
  state.clearSidebarState();
  const boundary = uuid(2000);
  vi.mocked(feedsApi.list).mockResolvedValue([]);
  vi.mocked(foldersApi.list).mockResolvedValue([]);
  vi.mocked(feedsApi.unreadCounts).mockResolvedValue({ items: [], boundary });
  vi.mocked(savedPagesApi.unreadCount).mockResolvedValue({
    count: 0,
    boundary,
  });
});

afterEach(() => {
  state.clearReaderState();
  vi.unstubAllGlobals();
});

describe('ArticleBody typography', () => {
  it('updates the typography CSS variables when appearance changes', () => {
    const body = bodyOf(mount(() => <ArticleBody html="<p>Post</p>" />));
    expect(typography(body)).toEqual({
      size: '1rem',
      family: FONT_FAMILIES.sans,
      lineHeight: '1.8',
    });

    state.updateReaderAppearance({ fontSize: 'lg' });
    expect(typography(body).size).toBe('1.125rem');

    state.updateReaderAppearance({ fontFamily: 'serif' });
    expect(typography(body).family).toBe(FONT_FAMILIES.serif);

    state.updateReaderAppearance({ lineHeight: 'relaxed' });
    expect(typography(body)).toEqual({
      size: '1.125rem',
      family: FONT_FAMILIES.serif,
      lineHeight: '2',
    });

    state.resetReaderAppearance();
    expect(typography(body)).toEqual({
      size: '1rem',
      family: FONT_FAMILIES.sans,
      lineHeight: '1.8',
    });
  });

  it('does not rebuild article nodes or typography when lineWidth changes', () => {
    const body = bodyOf(mount(() => <ArticleBody html="<p>Post</p>" />));
    const paragraph = body.querySelector('p');
    const before = typography(body);

    state.updateReaderAppearance({ lineWidth: 'narrow' });
    expect(body.querySelector('p')).toBe(paragraph);
    expect(typography(body)).toEqual(before);

    state.updateReaderAppearance({ fontSize: 'lg' });
    expect(body.querySelector('p')).toBe(paragraph);
    expect(typography(body).size).toBe('1.125rem');
  });
});

describe('ArticleBody image label', () => {
  it('localizes the image label and only adds aria-label when alt is blank', () => {
    const body = bodyOf(
      mount(() => (
        <ArticleBody
          html={
            '<img src="https://example.com/a.png">' +
            '<img src="https://example.com/b.png" alt="Described">'
          }
        />
      ))
    );
    const labels = () =>
      Array.from(body.querySelectorAll('img')).map((img) =>
        img.getAttribute('aria-label')
      );
    expect(labels()).toEqual(['图片预览', null]);

    setLocale('en');
    flush();
    expect(labels()).toEqual(['Image preview', null]);
  });
});

describe('ReaderStoredBody extraction', () => {
  it('keeps the original body without a spinner while extraction is in flight', async () => {
    vi.mocked(feedItemsApi.getById).mockResolvedValueOnce(
      makeItem({ id: 'i1', feedId: 'f1', read: true })
    );
    await state.openArticleByRoute({ kind: 'feed', feedId: 'f1' }, 'i1');
    const pending = Promise.withResolvers<FeedItem>();
    vi.mocked(feedItemsApi.extract).mockReturnValueOnce(pending.promise);

    const container = mount(() => (
      <ReaderStoredBody article={makeFeedArticle('i1')} />
    ));
    const running = state.toggleExtractedMode();
    flush();
    expect(state.extracting()).toBe(true);
    expect(container.querySelector('[role="status"]')).toBeNull();
    expect(bodyOf(container)).not.toBeNull();
    expect(container.querySelector('iframe')).toBeNull();

    pending.resolve(
      makeItem({
        id: 'i1',
        feedId: 'f1',
        read: true,
        extractedContent: '<p>Extracted</p>',
      })
    );
    await running;
  });
});

describe('shared Read-Later saving guard: button', () => {
  it('deduplicates repeated ReaderPane button clicks', async () => {
    const saveA = Promise.withResolvers<SavedPage>();
    vi.mocked(feedItemsApi.getById).mockResolvedValueOnce(
      makeItem({ id: 'i1', feedId: 'f1', read: true })
    );
    vi.mocked(savedPagesApi.saveFeedItem).mockReturnValueOnce(saveA.promise);

    await state.openArticleByRoute({ kind: 'feed', feedId: 'f1' }, 'i1');
    const container = mount(() => {
      return (
        <ReaderPane
          scope={{ kind: 'feed', feedId: 'f1' }}
          unreadOnly={false}
          onNavigate={vi.fn()}
        />
      );
    });

    const saveBtn = container.querySelector<HTMLButtonElement>(
      'button[aria-label="保存到稍后阅读"]'
    );
    saveBtn?.click();
    saveBtn?.click();
    expect(savedPagesApi.saveFeedItem).toHaveBeenCalledExactlyOnceWith('i1');

    saveA.resolve(makePage({ id: 'p1' }));
    await new Promise((resolve) => setTimeout(resolve, 0));
  });
});

describe('shared Read-Later saving guard: per-article isolation', () => {
  it('does not let article A finally clear article B saving guard', async () => {
    const saveA = Promise.withResolvers<SavedPage>();
    const saveB = Promise.withResolvers<SavedPage>();
    const save = vi.mocked(savedPagesApi.saveFeedItem);
    save.mockReturnValueOnce(saveA.promise).mockReturnValueOnce(saveB.promise);

    const reqA = saveOpenArticle(makeFeedArticle('i1'));
    const reqB1 = saveOpenArticle(makeFeedArticle('i2'));
    const reqB2 = saveOpenArticle(makeFeedArticle('i2'));
    expect(save.mock.calls).toEqual([['i1'], ['i2']]);

    saveA.resolve(makePage({ id: 'p1' }));
    await reqA;

    const reqB3 = saveOpenArticle(makeFeedArticle('i2'));
    expect(save.mock.calls).toEqual([['i1'], ['i2']]);

    saveB.resolve(makePage({ id: 'p2' }));
    await Promise.all([reqB1, reqB2, reqB3]);
  });
});

describe('deleteOpenArticle navigation', () => {
  it('sends DELETE and navigates to /later when mounted on the deleted article', async () => {
    vi.stubGlobal('confirm', () => true);
    const nav = makeNav();
    const stopMount = state.trackLibraryMount();
    vi.mocked(savedPagesApi.getById).mockResolvedValueOnce(
      makePage({ id: 'p1', read: true })
    );
    vi.mocked(savedPagesApi.remove).mockResolvedValueOnce(undefined);
    await state.openArticleByRoute({ kind: 'later' }, 'p1');
    await deleteOpenArticle(nav, makeSavedArticle('p1'));
    stopMount();

    expect(savedPagesApi.remove).toHaveBeenCalledWith('p1');
    expect(nav.onNavigate).toHaveBeenCalledWith('/later');
  });
});

describe('deleteOpenArticle guard', () => {
  it('sends DELETE but skips navigating to /later when library unmounted during delete', async () => {
    vi.stubGlobal('confirm', () => true);
    const nav = makeNav();
    const stopMount = state.trackLibraryMount();
    vi.mocked(savedPagesApi.getById).mockResolvedValueOnce(
      makePage({ id: 'p1', read: true })
    );
    vi.mocked(savedPagesApi.remove).mockResolvedValueOnce(undefined);
    await state.openArticleByRoute({ kind: 'later' }, 'p1');
    stopMount();
    await deleteOpenArticle(nav, makeSavedArticle('p1'));

    expect(savedPagesApi.remove).toHaveBeenCalledWith('p1');
    expect(nav.onNavigate).not.toHaveBeenCalled();
  });

  it('sends DELETE but skips navigating to /later when another article opened during delete', async () => {
    vi.stubGlobal('confirm', () => true);
    const nav = makeNav();
    const stopMount = state.trackLibraryMount();
    const delPending = Promise.withResolvers<void>();
    vi.mocked(savedPagesApi.getById)
      .mockResolvedValueOnce(makePage({ id: 'p1', read: true }))
      .mockResolvedValueOnce(makePage({ id: 'p2', read: true }));
    vi.mocked(savedPagesApi.remove).mockReturnValueOnce(delPending.promise);
    await state.openArticleByRoute({ kind: 'later' }, 'p1');
    const deleting = deleteOpenArticle(nav, makeSavedArticle('p1'));
    await state.openArticleByRoute({ kind: 'later' }, 'p2');
    delPending.resolve();
    await deleting;
    stopMount();

    expect(savedPagesApi.remove).toHaveBeenCalledWith('p1');
    expect(nav.onNavigate).not.toHaveBeenCalled();
  });
});
