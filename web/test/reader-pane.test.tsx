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
import { ReaderToolbar } from '../src/components/ReaderToolbar';
import { deleteOpenArticle } from '../src/components/readerActions';
import { setLocale } from '../src/i18n';
import * as state from '../src/state';
import { deferResult } from './support/d-state-mocks';
import {
  ariaBtn,
  clickAria,
  mount,
  setupInteractions,
} from './support/list-helpers';
import { makeItem, makePage, mockSidebar, uuid } from './support/state-fixture';

setupInteractions();

const bodyOf = (root: ParentNode): HTMLElement =>
  root.querySelector('.article-body') as HTMLElement;

const typography = (body: HTMLElement) => ({
  size: body.style.getPropertyValue('--article-font-size'),
  family: body.style.getPropertyValue('--article-font-family'),
  lineHeight: body.style.getPropertyValue('--article-line-height'),
});

const makeFeedArticle = (id: string): FeedItem & { kind: 'feed' } => ({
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
  mockSidebar({ feedsApi, foldersApi, savedPagesApi }, 0, boundary);
});

afterEach(() => {
  state.clearReaderState();
  vi.unstubAllGlobals();
});

it('changes the wide reader close icon to back in fullscreen', () => {
  const root = mount(() => (
    <ReaderToolbar
      article={makeFeedArticle('i1')}
      nav={makeNav()}
      onRename={vi.fn()}
      onDelete={vi.fn()}
    />
  ));
  const back = ariaBtn(root, '返回文章列表');
  expect(back?.querySelector('path[d="M18 6 6 18"]')).not.toBeNull();
  state.toggleReaderFullscreen();
  flush();
  expect(back?.querySelector('path[d="M18 6 6 18"]')).toBeNull();
  expect(back?.querySelector('path[d="M19 12H5"]')).not.toBeNull();
  state.toggleReaderFullscreen();
  flush();
});

it('keeps the URL-dependent toolbar and menu actions visible and disabled', () => {
  const article = { ...makeFeedArticle('i1'), url: undefined };
  const root = mount(() => (
    <ReaderToolbar
      article={article}
      nav={makeNav()}
      onRename={vi.fn()}
      onDelete={vi.fn()}
    />
  ));

  expect(ariaBtn(root, '提取正文')?.disabled).toBe(true);
  expect(ariaBtn(root, '保存到稍后阅读')?.disabled).toBe(true);
  clickAria(root, '更多操作');

  const menu = root.querySelector('[role="menu"]');
  expect(menu?.getAttribute('aria-label')).toBe('更多操作');
  for (const [role, name] of [
    ['menuitem', '在新页面打开源网页'],
    ['menuitemcheckbox', '内嵌网页视图'],
  ]) {
    const action = Array.from(
      menu?.querySelectorAll<HTMLButtonElement>(`[role="${role}"]`) ?? []
    ).find((button) => button.textContent?.trim() === name);
    expect(action?.disabled).toBe(true);
  }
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

it('ArticleBody localizes the image label and only adds aria-label when alt is blank', () => {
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

it('ReaderStoredBody keeps the original body without a spinner while extraction is in flight', async () => {
  vi.mocked(feedItemsApi.getById).mockResolvedValueOnce(
    makeItem({ id: 'i1', feedId: 'f1', read: true })
  );
  await state.openArticleByRoute({ kind: 'feed', feedId: 'f1' }, 'i1');
  const pending = deferResult(feedItemsApi.extract);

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

it('The Read-Later saving guard deduplicates repeated ReaderPane button clicks', async () => {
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
        onRequestRename={vi.fn()}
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

it('The Read-Later saving guard for one article survives another article finishing', async () => {
  const saveA = Promise.withResolvers<SavedPage>();
  const saveB = Promise.withResolvers<SavedPage>();
  const save = vi.mocked(savedPagesApi.saveFeedItem);
  save.mockReturnValueOnce(saveA.promise).mockReturnValueOnce(saveB.promise);

  const reqA = state.saveFeedItemToLater('i1');
  const reqB1 = state.saveFeedItemToLater('i2');
  const reqB2 = state.saveFeedItemToLater('i2');
  expect(save.mock.calls).toEqual([['i1'], ['i2']]);

  saveA.resolve(makePage({ id: 'p1' }));
  await reqA;

  const reqB3 = state.saveFeedItemToLater('i2');
  expect(save.mock.calls).toEqual([['i1'], ['i2']]);

  saveB.resolve(makePage({ id: 'p2' }));
  await Promise.all([reqB1, reqB2, reqB3]);
});

it('deleteOpenArticle sends DELETE and navigates to /later when mounted on the deleted article', async () => {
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
