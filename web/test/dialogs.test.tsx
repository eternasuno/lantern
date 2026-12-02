import { describe, expect, it, vi } from 'vitest';
import { ApiError, feedsApi, foldersApi, savedPagesApi } from '../src/api';
import { currentToast, dismissToast } from '../src/ui';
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

describe('AddLinkDialog', () => {
  it('creates saved pages and reports duplicates inline', async () => {
    const created = savedPage({ id: 'created' });
    vi.mocked(savedPagesApi.create).mockResolvedValueOnce(created);
    const out = await addLink(`  ${POST_URL}  `);

    expect(savedPagesApi.create).toHaveBeenCalledWith(POST_URL);
    expect(out.onSaved).toHaveBeenCalledWith(created);

    reset();
    dismissToast();
    const existing = savedPage({ id: 'existing' });
    vi.mocked(savedPagesApi.create).mockRejectedValueOnce(
      new ApiError('SavedPageAlreadyExists', 409, undefined, existing.id)
    );
    vi.mocked(savedPagesApi.getById).mockResolvedValueOnce(existing);
    const found = await addLink(POST_URL);

    expect(savedPagesApi.getById).toHaveBeenCalledWith(existing.id);
    expect(found.onDuplicateFound).toHaveBeenCalledWith(existing);
    expect(currentToast()).toBeNull();
  });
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
    expect(feedsApi.preview).toHaveBeenLastCalledWith(privateUrl);
  });
});

describe('SubscribeFeedDialog duplicates', () => {
  it('reuses a known duplicate and reloads for unknown ones', async () => {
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
});

describe('FolderNameDialog', () => {
  it('creates a folder with the trimmed name and rejects empty ones', async () => {
    const created = folder('folder-1', 'Tech');
    vi.mocked(foldersApi.create).mockResolvedValueOnce(created);
    await folderName('create', '  Tech  ');

    expect(foldersApi.create).toHaveBeenCalledWith('Tech');

    reset();
    await folderName('create', '   ');

    expect(text()).toContain('请输入目录名称');
  });

  it('renames a folder without a folder payload', async () => {
    vi.mocked(foldersApi.rename).mockResolvedValueOnce(undefined);
    await folderName('rename', 'Tech Blog', {
      initialName: 'Tech',
      folderId: 'folder-1',
    });

    expect(foldersApi.rename).toHaveBeenCalledWith('folder-1', 'Tech Blog');
  });
});
