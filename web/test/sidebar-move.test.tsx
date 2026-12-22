import { expect, it, vi } from 'vitest';
import type { Feed } from '../src/api';
import { button, must, typeInto } from './support/a2-dom';
import { createAppHarness } from './support/app-harness';

import { feedOrder, makeItem } from './support/state-fixture';

const harness = createAppHarness({ settleTimes: 1 });
const { settle } = harness;

if (!HTMLElement.prototype.showPopover)
  HTMLElement.prototype.showPopover = () => undefined;

const feed: Feed = {
  id: 'feed-1',
  title: 'Example feed',
  url: 'https://example.com/feed',
  folderId: null,
  failureCount: 0,
  readerMode: 'default',
  order: 'newest',
};

const feedRow = () => must(document, `[data-feed-id="${feed.id}"]`);

const openMovePanel = (): void => {
  harness.click(button('更多操作', feedRow()));
  harness.click(button('移动到'));
};

const checkedFolders = (): Array<string | null> =>
  Array.from(
    document.querySelectorAll('[role="menuitemcheckbox"][aria-checked="true"]'),
    (item) => item.textContent
  );

it('keeps the move panel open and moves the row once the menu closes', async () => {
  const { feedsApi, foldersApi } = harness.api;
  vi.mocked(feedsApi.list).mockResolvedValue([{ ...feed, folderId: 'A' }]);
  vi.mocked(foldersApi.list).mockResolvedValue([
    { id: 'A', name: 'Alpha' },
    { id: 'B', name: 'Beta' },
  ]);
  vi.mocked(feedsApi.moveToFolder).mockResolvedValue(undefined);
  harness.mountApp('/later');
  await settle(4);
  openMovePanel();
  const row = feedRow();
  const menu = must(document, '[role="menu"]');
  expect(checkedFolders()).toEqual(['Alpha']);

  for (const expected of [['Beta'], []]) {
    harness.click(button('Beta', menu));
    await settle(3);
    expect(checkedFolders()).toEqual(expected);
    expect(menu.isConnected).toBe(true);
    expect(feedRow()).toBe(row);
  }

  document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
  await settle(1);
  expect(row.isConnected).toBe(false);
  expect(feedRow().contains(document.activeElement)).toBe(true);
  const alpha = button('收起 Alpha').getAttribute('aria-controls') ?? '';
  expect(document.getElementById(alpha)?.contains(feedRow())).toBe(false);
});

it('focuses the folder row after moving a feed into a collapsed folder', async () => {
  const { feedsApi, foldersApi } = harness.api;
  vi.mocked(feedsApi.list).mockResolvedValue([feed]);
  vi.mocked(foldersApi.list).mockResolvedValue([{ id: 'A', name: 'Alpha' }]);
  vi.mocked(feedsApi.moveToFolder).mockResolvedValue(undefined);
  harness.mountApp('/later');
  await settle(4);
  harness.click(button('收起 Alpha'));
  openMovePanel();
  harness.click(button('Alpha', must(document, '[role="menu"]')));
  await settle(3);
  document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
  await settle(1);

  expect(document.querySelector(`[data-feed-id="${feed.id}"]`)).toBeNull();
  const folderRow = must(document, '[data-folder-id="A"]');
  expect(document.activeElement).toBe(button('更多操作', folderRow));
});

it('keeps an article open when a superseded move succeeds last', async () => {
  const { feedsApi, foldersApi, feedItemsApi } = harness.api;
  const item = makeItem({ id: 'story', feedId: feed.id, read: true });
  vi.mocked(feedsApi.list).mockResolvedValue([{ ...feed, folderId: 'A' }]);
  vi.mocked(foldersApi.list).mockResolvedValue([
    { id: 'A', name: 'Alpha' },
    { id: 'B', name: 'Beta' },
  ]);
  vi.mocked(foldersApi.itemsOrder).mockResolvedValue(feedOrder([item]));
  vi.mocked(feedItemsApi.byIds).mockResolvedValue({ items: [item] });
  vi.mocked(feedItemsApi.getById).mockResolvedValue(item);
  const first = Promise.withResolvers<void>();
  vi.mocked(feedsApi.moveToFolder)
    .mockReturnValueOnce(first.promise)
    .mockResolvedValue(undefined);
  const path = '/folder/A/story?all';
  const { history } = harness.mountApp(path);
  await settle(4);
  openMovePanel();
  for (const name of ['Beta', 'Alpha']) {
    harness.click(button(name, must(document, '[role="menu"]')));
    await settle(3);
  }

  expect(vi.mocked(feedsApi.moveToFolder).mock.calls).toEqual([
    [feed.id, 'B'],
    [feed.id, 'A'],
  ]);
  expect(harness.modules.state.openArticle()?.id).toBe(item.id);
  first.resolve();
  await settle(4);
  expect(history.get()).toBe(path);
});

it('expands the existing feed folder on duplicate navigation', async () => {
  const { feedsApi, foldersApi, ApiError } = harness.api;
  vi.mocked(feedsApi.list).mockResolvedValue([{ ...feed, folderId: 'A' }]);
  vi.mocked(foldersApi.list).mockResolvedValue([{ id: 'A', name: 'Alpha' }]);
  vi.mocked(feedsApi.preview).mockResolvedValue({
    url: feed.url,
    title: feed.title,
    titles: [],
  });
  vi.mocked(feedsApi.create).mockRejectedValue(
    new ApiError('FeedAlreadyExists', 409)
  );
  const { history } = harness.mountApp('/later');
  await settle(4);
  harness.click(button('收起 Alpha'));
  harness.click(button('新增 RSS 订阅'));
  typeInto(document, '[role="dialog"] input', feed.url);
  harness.modules.solid.flush();
  for (let step = 0; step < 2; step++) {
    must(document, '[role="dialog"] form').dispatchEvent(
      new Event('submit', { bubbles: true, cancelable: true })
    );
    await settle(3);
  }

  expect(history.get()).toBe('/feed/feed-1?all');
  expect(button('收起 Alpha').getAttribute('aria-expanded')).toBe('true');
});

it('moves a feed to a newly created folder', async () => {
  const { feedsApi, foldersApi } = harness.api;
  vi.mocked(feedsApi.list).mockResolvedValue([feed]);
  vi.mocked(foldersApi.create).mockResolvedValue({
    id: 'new-folder',
    name: 'New folder',
  });
  vi.mocked(feedsApi.moveToFolder).mockResolvedValue(undefined);
  harness.mountApp('/later');
  await settle();
  await settle();
  const row = button('Example feed').parentElement;
  const menu = row?.querySelector<HTMLButtonElement>(
    'button[aria-label="更多操作"]'
  );
  expect(menu).toBeTruthy();
  menu?.click();
  harness.modules.solid.flush();
  button('移动到').click();
  harness.modules.solid.flush();
  button('新建目录').click();
  harness.modules.solid.flush();
  const input = document.querySelector<HTMLInputElement>(
    '[role="dialog"] input'
  );
  expect(input).toBeTruthy();
  if (!input) throw new Error('Missing folder input');
  input.value = 'New folder';
  input.dispatchEvent(new Event('input', { bubbles: true }));
  harness.modules.solid.flush();
  input.form?.dispatchEvent(
    new Event('submit', { bubbles: true, cancelable: true })
  );
  await settle();
  await settle();
  expect(foldersApi.create).toHaveBeenCalledWith('New folder');
  expect(feedsApi.moveToFolder).toHaveBeenCalledWith(feed.id, 'new-folder');
});
