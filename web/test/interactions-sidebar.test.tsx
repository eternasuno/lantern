import { flush } from 'solid-js';
import { expect, it, vi } from 'vitest';
import {
  ApiError,
  authApi,
  type Feed,
  feedsApi,
  foldersApi,
  savedPagesApi,
} from '../src/api';
import { SidebarBrand } from '../src/components/SidebarBrand';
import { SidebarFeedTree } from '../src/components/SidebarFeedTree';
import { SidebarScopes } from '../src/components/SidebarScopes';
import type { SidebarProps } from '../src/components/sidebarProps';
import * as state from '../src/state';
import { deferResult } from './support/d-state-mocks';
import {
  ariaBtn,
  clickAria,
  clickButton,
  mount,
  setupInteractions,
} from './support/list-helpers';

setupInteractions();

const sidebarProps = (overrides: Partial<SidebarProps> = {}): SidebarProps => ({
  scope: { kind: 'all' },
  unreadOnly: false,
  onNavigate: vi.fn(),
  onRequestAddFeed: vi.fn(),
  onRequestNewFolder: vi.fn(),
  onRequestRenameFolder: vi.fn(),
  onMoveFeed: vi.fn(),
  onRequestImportOpml: vi.fn(),
  onRequestAddLink: vi.fn(),
  onRequestImportBookmarks: vi.fn(),
  ...overrides,
});

it('opens the bookmark picker only from the later scope row', () => {
  const props = sidebarProps();
  const container = mount(() => <SidebarScopes state={props} />);
  const [all, later] = container.querySelectorAll<HTMLButtonElement>(
    'button[aria-label="更多操作"]'
  );
  later?.click();
  flush();
  expect(container.querySelector('[role="menu"]')?.textContent).toContain(
    '新增文章链接导入…导出…'
  );
  clickButton(container, '导入…');
  expect(props.onRequestImportBookmarks).toHaveBeenCalledOnce();
  expect(container.querySelector('[role="menu"]')).toBeNull();

  all?.click();
  flush();
  const menu = container.querySelector('[role="menu"]');
  expect(menu?.textContent).toContain('全部标记为已读');
  expect(menu?.textContent).not.toMatch(/导入…|导出…/);
});

const SEEDED_FEEDS: Array<Feed> = [
  {
    id: 'f-top',
    url: 'https://example.com/top.xml',
    title: 'Top Feed',
    folderId: null,
    failureCount: 0,
    readerMode: 'default',
    order: 'newest',
  },
  {
    id: 'f-nested',
    url: 'https://example.com/nested.xml',
    title: 'Nested Feed',
    folderId: 'dir-1',
    failureCount: 3,
    lastError: 'Upstream 502',
    readerMode: 'default',
    order: 'newest',
  },
];

const SEEDED_FOLDERS = [{ id: 'dir-1', name: 'Tech' }];

const boundary = '019363b8-0000-7000-8000-000000000001';

const seedTree = async (): Promise<void> => {
  // Later sidebar refreshes see the same server-side feed tree.
  vi.mocked(feedsApi.list).mockResolvedValue(SEEDED_FEEDS);
  vi.mocked(foldersApi.list).mockResolvedValue(SEEDED_FOLDERS);
  vi.mocked(feedsApi.unreadCounts).mockResolvedValue({ items: [], boundary });
  vi.mocked(savedPagesApi.unreadCount).mockResolvedValue({
    count: 0,
    boundary,
  });
  await state.refreshSidebar();
  flush();
};

it('keeps feed row menu open when toggling order and omits order from the folder menu', async () => {
  await seedTree();
  vi.mocked(feedsApi.setOrder).mockResolvedValueOnce(undefined);

  const props = sidebarProps();
  const container = mount(() => <SidebarFeedTree state={props} />);
  const moreButtons = Array.from(
    container.querySelectorAll<HTMLButtonElement>(
      'button[aria-label="更多操作"]'
    )
  );
  expect(moreButtons).toHaveLength(4);
  moreButtons[3]?.click();
  flush();
  expect(container.querySelector('[role="menu"]')).not.toBeNull();
  expect(container.textContent).toContain('删除 RSS 源');

  clickButton(container, '从旧到新');
  await Promise.resolve();
  flush();
  expect(container.querySelector('[role="menu"]')).not.toBeNull();

  expect(container.querySelector('[role="menu"]')?.textContent).not.toContain(
    '只显示未读'
  );

  const folder = Array.from(container.querySelectorAll('button')).find(
    (button) =>
      button.textContent?.includes('Tech') &&
      !button.hasAttribute('aria-controls')
  );
  const folderMore = folder?.parentElement?.querySelector<HTMLButtonElement>(
    'button[aria-label="更多操作"]'
  );
  expect(folderMore).toBeTruthy();
  folderMore?.click();
  flush();
  expect(container.querySelector('[role="menu"]')?.textContent).toContain(
    '全部标记为已读'
  );
  expect(container.querySelector('[role="menu"]')?.textContent).not.toContain(
    '从旧到新'
  );
});

it('exposes folder collapse label with aria-controls, failure title, and OPML menu labels', async () => {
  await seedTree();
  const container = mount(() => <SidebarFeedTree state={sidebarProps()} />);

  const collapseBtn = ariaBtn(container, '收起 Tech');
  expect(collapseBtn?.getAttribute('aria-expanded')).toBe('true');
  const controlsId = collapseBtn?.getAttribute('aria-controls');
  expect(controlsId).toBeTruthy();
  expect(
    container.querySelector(`#${CSS.escape(controlsId ?? '')}`)
  ).not.toBeNull();

  collapseBtn?.click();
  flush();
  expect(ariaBtn(container, '展开 Tech')).not.toBeNull();

  const failTrigger = ariaBtn(container, '重试刷新');
  expect(failTrigger?.querySelector('[title="Upstream 502"]')).not.toBeNull();

  const headerMore = container.querySelector<HTMLButtonElement>(
    'button[aria-label="更多操作"]'
  );
  headerMore?.click();
  flush();
  expect(container.textContent).toContain('导入…');
  expect(container.textContent).toContain('导出…');
});

it('opens the shared view options panel from the app menu', () => {
  const container = mount(() => <SidebarBrand onNavigate={vi.fn()} />);
  clickAria(container, '应用菜单');
  expect(container.textContent).not.toContain('主题');
  clickButton(container, '视图选项');
  for (const row of ['主题', '字体', '字体大小', '行高', '正文宽度']) {
    expect(container.textContent).toContain(row);
  }
  expect(container.textContent).not.toContain('更多选项');

  clickButton(container, '视图选项');
  expect(container.textContent).toContain('退出登录');
});

it('renders a single role="alert" on sign-out failure', async () => {
  vi.mocked(authApi.logout).mockRejectedValueOnce(
    new ApiError('RequestFailed', 500)
  );
  const container = mount(() => <SidebarBrand onNavigate={vi.fn()} />);
  clickAria(container, '应用菜单');
  clickButton(container, '退出登录');
  await new Promise((resolve) => setTimeout(resolve, 0));
  flush();

  const alerts = container.querySelectorAll('[role="alert"]');
  expect(alerts).toHaveLength(1);
  expect(alerts[0]?.textContent).toContain('退出失败，请重试');
});

it('shows and clears the mark-all spinner on the marked sidebar ScopeRow and FeedRow', async () => {
  await seedTree();
  const laterMark = deferResult(savedPagesApi.markAllRead);
  const feedMark = deferResult(feedsApi.markAllRead);
  const container = mount(() => (
    <div>
      <SidebarScopes state={sidebarProps()} />
      <SidebarFeedTree state={sidebarProps()} />
    </div>
  ));
  const laterMenu = container.querySelectorAll<HTMLButtonElement>(
    'button[aria-label="更多操作"]'
  )[1];
  const busySel = '[role="status"][aria-busy="true"].loading-spinner';
  laterMenu?.click();
  flush();
  clickButton(container, '全部标记为已读');
  await vi.waitFor(() =>
    expect(savedPagesApi.markAllRead).toHaveBeenCalledWith(boundary)
  );
  expect(container.querySelector(busySel)).not.toBeNull();
  expect(
    container.querySelector(busySel)?.closest('div.group')?.textContent
  ).toContain('稍后阅读');

  laterMark.resolve();
  await vi.waitFor(() => expect(container.querySelector(busySel)).toBeNull());

  const topFeedRow = (): HTMLElement | undefined =>
    Array.from(container.querySelectorAll<HTMLElement>('div.group')).find(
      (row) => row.querySelector('button')?.textContent?.includes('Top Feed')
    );
  const row = topFeedRow();
  expect(row).toBeDefined();
  if (row === undefined) throw new Error('missing top feed row');
  clickAria(row, '更多操作');
  clickButton(container, '全部标记为已读');
  await vi.waitFor(() =>
    expect(topFeedRow()?.querySelector(busySel)).toBeTruthy()
  );
  state.markUnauthenticated();
  flush();
  expect(container.querySelector(busySel)).toBeNull();
  feedMark.resolve();
});
