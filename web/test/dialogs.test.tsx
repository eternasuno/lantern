import { describe, expect, it, vi } from 'vitest';
import { ApiError, feedsApi, foldersApi, savedPagesApi } from '../src/api';
import { currentToast } from '../src/ui';
import {
  addLink,
  FEED_URL,
  feed,
  folder,
  folderName,
  POST_URL,
  PREVIEW,
  reset,
  savedPage,
  selectOption,
  submitAndSettle,
  subscribe,
  text,
  textsOf,
} from './support/dialog-helpers';

it('AddLinkDialog saves or reports duplicates with a toast and closes', async () => {
  const created = savedPage({ id: 'created' });
  vi.mocked(savedPagesApi.create).mockResolvedValueOnce(created);
  const out = await addLink(`  ${POST_URL}  `);

  expect(savedPagesApi.create).toHaveBeenCalledWith(POST_URL);
  expect(out.onSaved).toHaveBeenCalledWith(created);
  expect(out.onClose).toHaveBeenCalledOnce();

  reset();
  vi.mocked(savedPagesApi.create).mockRejectedValueOnce(
    new ApiError('SavedPageAlreadyExists', 409, undefined)
  );
  const found = await addLink(POST_URL);

  expect(found.onSaved).not.toHaveBeenCalled();
  expect(found.onClose).toHaveBeenCalledOnce();
});

describe('SubscribeFeedDialog preview', () => {
  it('previews the feed, then subscribes into the chosen folder', async () => {
    const subscribed = feed({ folderId: 'folder-2' });
    vi.mocked(feedsApi.preview).mockResolvedValueOnce(PREVIEW);
    vi.mocked(feedsApi.create).mockResolvedValueOnce(subscribed);
    const out = await subscribe(`  ${FEED_URL}  `, []);

    expect(feedsApi.preview).toHaveBeenCalledWith(FEED_URL);
    expect(textsOf('option')).toEqual(['不放入目录', 'Tech', 'News']);

    selectOption('folder-2');
    await submitAndSettle();

    expect(feedsApi.create).toHaveBeenCalledWith({
      url: FEED_URL,
      title: 'Go Blog',
      folderId: 'folder-2',
    });
    expect(out.onSubscribed).toHaveBeenCalledWith(subscribed);
  });

  it('subscribes without a folder and keeps private-feed credentials', async () => {
    vi.mocked(feedsApi.preview).mockResolvedValue(PREVIEW);
    vi.mocked(feedsApi.create).mockResolvedValue(feed());
    await subscribe(FEED_URL, []);
    await submitAndSettle();

    expect(feedsApi.create).toHaveBeenCalledWith(
      expect.objectContaining({ folderId: null })
    );

    reset();
    const privateUrl = 'https://user:secret@example.com/feed.xml';
    await subscribe(privateUrl, []);

    expect(text()).toContain(FEED_URL);
    expect(text()).not.toContain('user:secret');
    expect(feedsApi.preview).toHaveBeenLastCalledWith(privateUrl);
    await submitAndSettle();
    expect(feedsApi.create).toHaveBeenLastCalledWith({
      url: privateUrl,
      title: 'Go Blog',
      folderId: null,
    });
  });
});

it('SubscribeFeedDialog reuses a known duplicate and reloads for unknown ones', async () => {
  const existing = feed({ id: 'existing' });
  vi.mocked(feedsApi.preview).mockResolvedValue(PREVIEW);
  vi.mocked(feedsApi.create).mockRejectedValue(
    new ApiError('FeedAlreadyExists', 409)
  );
  const known = await subscribe(FEED_URL, [existing]);
  await submitAndSettle();

  expect(known.onDuplicateFound).toHaveBeenCalledWith(existing);
  expect(currentToast()).toMatchObject({ message: '该订阅已存在' });

  reset();
  vi.mocked(feedsApi.list).mockResolvedValueOnce([
    feed({ id: 'other', url: 'https://b.example/f' }),
  ]);
  const unknown = await subscribe(FEED_URL, []);
  await submitAndSettle();

  expect(feedsApi.list).toHaveBeenCalledWith();
  expect(unknown.onDuplicateFound).not.toHaveBeenCalled();
});

describe('FolderNameDialog', () => {
  it('creates a folder with the trimmed name and rejects empty ones', async () => {
    const created = folder('folder-1', 'Tech');
    vi.mocked(foldersApi.create).mockResolvedValueOnce(created);
    await folderName({ mode: 'create' }, '  Tech  ');

    expect(foldersApi.create).toHaveBeenCalledWith('Tech');

    reset();
    await folderName({ mode: 'create' }, '   ');

    expect(text()).toContain('请输入目录名称');
  });

  it('renames a folder without a folder payload', async () => {
    vi.mocked(foldersApi.rename).mockResolvedValueOnce(undefined);
    await folderName(
      { mode: 'rename', initialName: 'Tech', folderId: 'folder-1' },
      'Tech Blog'
    );

    expect(foldersApi.rename).toHaveBeenCalledWith('folder-1', 'Tech Blog');
  });
});
