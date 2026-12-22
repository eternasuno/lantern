import { flush } from 'solid-js';
import { describe, expect, it, vi } from 'vitest';
import { feedItemsApi, feedsApi, foldersApi, savedPagesApi } from '../src/api';
import { ArticleListHeader } from '../src/components/ArticleListHeader';
import { FeedMoveSubpanel } from '../src/components/FeedMoveSubpanel';
import { FeedReaderModeSubpanel } from '../src/components/FeedReaderModeSubpanel';
import { ReaderMoreMenu } from '../src/components/ReaderMoreMenu';
import * as state from '../src/state';
import {
  ariaBtn,
  clickAria,
  clickButton,
  mount,
  setupInteractions,
} from './support/list-helpers';
import { makeFeed, mockSidebar } from './support/state-fixture';

setupInteractions();

const makeFeedArticle = (id: string): state.LibraryArticle => ({
  kind: 'feed',
  id,
  feedId: 'f1',
  url: `https://example.com/${id}`,
  title: 'Feed Post',
  content: '<p>Body</p>',
  read: false,
});

const mountHeader = (
  unreadOnly: boolean,
  scope: state.LibraryScope = { kind: 'all' }
) =>
  mount(() => (
    <ArticleListHeader
      scope={scope}
      unreadOnly={unreadOnly}
      drawerOpen={false}
      onToggleNav={vi.fn()}
      navToggleRef={() => undefined}
      onToggleUnread={vi.fn()}
      onRequestAddLink={vi.fn()}
      onRequestImportBookmarks={vi.fn()}
      onMoveFeed={vi.fn()}
      onRequestRenameFeed={vi.fn()}
      onRequestNewFolder={vi.fn()}
      onDeleteFeed={vi.fn()}
    />
  ));

describe('ArticleListHeader bookmark actions', () => {
  it('downloads bookmarks from the later menu without navigating', () => {
    const click = vi
      .spyOn(HTMLAnchorElement.prototype, 'click')
      .mockImplementation(() => undefined);
    const url = window.location.href;
    const container = mountHeader(false, { kind: 'later' });
    clickAria(container, '更多操作');
    expect(container.querySelector('[role="menu"]')?.textContent).toContain(
      '新增文章链接导入…导出…'
    );
    clickButton(container, '导出…');
    expect(click).toHaveBeenCalledOnce();
    const link = click.mock.contexts[0];
    expect(link).toBeInstanceOf(HTMLAnchorElement);
    expect(link).toMatchObject({
      href: new URL(savedPagesApi.exportBookmarksUrl, url).href,
      download: 'saved-pages.html',
    });
    expect(window.location.href).toBe(url);
  });

  it.each([
    { kind: 'all' },
    { kind: 'folder', folderId: 'folder' },
    { kind: 'feed', feedId: 'feed' },
  ] satisfies Array<state.LibraryScope>)(
    'omits bookmark actions from the $kind menu',
    (scope) => {
      const container = mountHeader(false, scope);
      clickAria(container, '更多操作');
      const menu = container.querySelector('[role="menu"]');
      expect(menu?.textContent).toContain('全部标记为已读');
      expect(menu?.textContent).not.toMatch(/导入…|导出…/);
    }
  );
});

describe('ArticleListHeader', () => {
  it.each([
    { kind: 'later' },
    { kind: 'folder', folderId: 'folder' },
  ] satisfies Array<state.LibraryScope>)(
    'omits the order toggle from the $kind menu',
    (scope) => {
      const container = mountHeader(false, scope);
      clickAria(container, '更多操作');
      const menu = container.querySelector('[role="menu"]');
      expect(menu?.textContent).toContain('全部标记为已读');
      expect(menu?.textContent).not.toContain('从旧到新');
    }
  );

  it('omits the order toggle from the all-feeds menu', () => {
    const container = mountHeader(true);
    clickAria(container, '更多操作');
    expect(container.querySelector('[role="menu"]')?.textContent).not.toContain(
      '只显示未读'
    );

    expect(container.textContent).not.toContain('从旧到新');
    expect(container.textContent).not.toContain('视图选项');
    expect(container.textContent).not.toContain('摘要行数');
    expect(container.textContent).not.toContain('刷新');
  });
});

const stubPendingMarkAll = () => {
  const boundary = '019363b8-0000-7000-8000-000000000001';
  const pendingReads: Array<() => void> = [];
  vi.mocked(feedItemsApi.markAllRead).mockImplementation(() => {
    const pending = Promise.withResolvers<void>();
    pendingReads.push(() => pending.resolve());

    return pending.promise;
  });
  mockSidebar({ feedsApi, foldersApi, savedPagesApi }, 0, boundary);

  return pendingReads;
};

it('ArticleListHeader shows a pending mark-all indicator, keeps controls enabled, and supports repeat clicks', async () => {
  const pendingReads = stubPendingMarkAll();
  const c = mountHeader(false);
  clickAria(c, '更多操作');
  clickButton(c, '全部标记为已读');
  await vi.waitFor(() => expect(pendingReads).toHaveLength(1));
  flush();

  const busySel = '[role="status"][aria-busy="true"].loading-spinner';
  expect(c.querySelector(busySel)).not.toBeNull();
  expect(ariaBtn(c, '将以上文章标为已读')?.disabled).toBe(false);

  clickAria(c, '更多操作');
  const markBtn = Array.from(c.querySelectorAll('button')).find((b) =>
    b.textContent?.includes('全部标记为已读')
  );
  expect(markBtn?.disabled).toBe(false);
  markBtn?.click();
  flush();

  pendingReads[0]?.();
  await vi.waitFor(() => expect(pendingReads).toHaveLength(2));
  flush();
  expect(c.querySelector(busySel)).not.toBeNull();

  pendingReads[1]?.();
  await vi.waitFor(() => expect(c.querySelector(busySel)).toBeNull());
});

describe('ReaderMoreMenu 视图选项 sub-panel', () => {
  const radioLabels = (c: HTMLElement): Array<string | null> =>
    Array.from(
      c.querySelectorAll<HTMLButtonElement>('[role="menuitemradio"]')
    ).map((r) => r.textContent);

  const pick = (c: HTMLElement, row: string, option: string): void => {
    clickButton(c, row);
    const radio = Array.from(
      c.querySelectorAll<HTMLButtonElement>('[role="menuitemradio"]')
    ).find((r) => r.textContent === option);
    radio?.click();
    clickButton(c, row);
  };

  it('picks tiered values, has no more-options item, and resets', () => {
    const container = mount(() => (
      <ReaderMoreMenu
        article={makeFeedArticle('i1')}
        onRename={vi.fn()}
        onDelete={vi.fn()}
      />
    ));
    clickAria(container, '更多操作');
    clickButton(container, '视图选项');
    expect(container.textContent).not.toContain('更多选项');

    clickButton(container, '字体大小');
    expect(radioLabels(container)).toEqual(['小', '中', '大', '特大']);
    clickButton(container, '字体大小');

    pick(container, '字体大小', '大');
    pick(container, '行高', '宽松');
    pick(container, '正文宽度', '适中');
    pick(container, '字体', '衬线');
    expect(state.readerAppearance()).toEqual({
      fontSize: 'lg',
      fontFamily: 'serif',
      lineHeight: 'relaxed',
      lineWidth: 'medium',
    });

    clickButton(container, '恢复默认');
    expect(state.isDefaultAppearance()).toBe(true);
  });
});

it('FeedMoveSubpanel goes back and opens the new-folder dialog', () => {
  const onBack = vi.fn();
  const onRequestNewFolder = vi.fn();
  const container = mount(() => (
    <FeedMoveSubpanel
      feed={makeFeed({ id: 'f1' })}
      onBack={onBack}
      onMove={vi.fn()}
      onRequestNewFolder={onRequestNewFolder}
    />
  ));

  expect(container.textContent).toContain('移动到');
  clickButton(container, '移动到');
  expect(onBack).toHaveBeenCalledTimes(1);
  clickButton(container, '新建目录');
  expect(onRequestNewFolder).toHaveBeenCalledTimes(1);
  expect(onRequestNewFolder).toHaveBeenCalledWith(
    expect.objectContaining({ id: 'f1' })
  );
});

it('FeedReaderModeSubpanel offers only the stored views, saves a new pick, and goes back', async () => {
  const setReaderMode = vi.mocked(feedsApi.setReaderMode);
  setReaderMode.mockResolvedValueOnce(undefined);
  const onBack = vi.fn();
  const feed = makeFeed({ id: 'f1' });
  const container = mount(() => (
    <FeedReaderModeSubpanel feed={feed} onBack={onBack} />
  ));

  const radios = Array.from(
    container.querySelectorAll<HTMLButtonElement>('[role="menuitemradio"]')
  );
  expect(radios.map((r) => r.textContent)).toEqual(['订阅源文本', '网页全文']);
  expect(radios[0]?.getAttribute('aria-checked')).toBe('true');

  radios[0]?.click();
  expect(setReaderMode).not.toHaveBeenCalled();

  radios[1]?.click();
  await vi.waitFor(() =>
    expect(setReaderMode).toHaveBeenCalledExactlyOnceWith('f1', 'extracted')
  );

  clickButton(container, '缺省视图');
  expect(onBack).toHaveBeenCalledTimes(1);
});
