import { flush } from 'solid-js';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { ApiError, type SavedPage, savedPagesApi } from '../src/api';
import { setLocale, translateErrorCode } from '../src/i18n';
import { articleById, trackLibraryMount } from '../src/state/library';
import {
  bookmarkImport,
  importBookmarks,
  stopBookmarkImport,
} from '../src/state/saved-page-import';
import { markUnauthenticated } from '../src/state/session';
import { currentToast, dismissToast } from '../src/ui';

const page = {
  id: 'page-1',
  url: 'https://example.org/first',
  title: 'First',
  content: 'Body',
  read: false,
};

const second = 'https://example.org/second';

const pair = `<a href="${page.url}" TOREAD="0">First</a><a href="${second}">Second</a>`;

function bookmarks(html: string): File {
  return new File([html], 'bookmarks.html');
}

function unloadPrevented(): boolean {
  const event = new Event('beforeunload', { cancelable: true });
  window.dispatchEvent(event);

  return event.defaultPrevented;
}

beforeEach(() => {
  vi.useFakeTimers();
  setLocale('zh-CN');

  return trackLibraryMount();
});

afterEach(() => {
  markUnauthenticated();
  flush();
  dismissToast();
  vi.useRealTimers();
});

it('creates one page at a time, marks only read links and guards unloading during the run', async () => {
  const first = Promise.withResolvers<SavedPage>();
  const create = vi.mocked(savedPagesApi.create);
  create.mockReturnValueOnce(first.promise).mockResolvedValueOnce({
    ...page,
    id: 'page-2',
    url: second,
  });
  vi.mocked(savedPagesApi.setRead).mockResolvedValueOnce(undefined);
  expect(unloadPrevented()).toBe(false);

  const run = importBookmarks(bookmarks(pair));
  await vi.advanceTimersByTimeAsync(0);
  expect(create).toHaveBeenCalledExactlyOnceWith(page.url);
  expect(unloadPrevented()).toBe(true);
  await importBookmarks(
    bookmarks('<a href="https://example.org/other">Other</a>')
  );
  expect(create).toHaveBeenCalledTimes(1);

  first.resolve(page);
  await run;
  flush();
  expect(create.mock.calls).toEqual([[page.url], [second]]);
  expect(savedPagesApi.setRead).toHaveBeenCalledExactlyOnceWith(page.id, true);
  expect(bookmarkImport()).toMatchObject({ status: 'done', imported: 2 });
  expect(unloadPrevented()).toBe(false);
});

it('skips duplicates and continues through every recoverable link error', async () => {
  const errors = [
    ['InvalidPageUrl', 400],
    ['WebpageFetcherError', 422],
    ['ArticleExtractorError', 422],
    ['ArticleEmptyContent', 422],
    ['TooManyRequests', 429],
    ['RequestTimeout', 0],
  ] as const;
  const create = vi.mocked(savedPagesApi.create);
  create.mockRejectedValueOnce(new ApiError('SavedPageAlreadyExists', 409));
  for (const [code, status] of errors) {
    create.mockRejectedValueOnce(new ApiError(code, status));
  }

  create.mockResolvedValueOnce(page);
  const failed = errors.map(([code]) => `https://example.org/${code}`);
  const html = [second, ...failed, page.url]
    .map((url) => `<a href="${url}">${url}</a>`)
    .join('');
  await importBookmarks(bookmarks(html));
  flush();
  expect(create).toHaveBeenLastCalledWith(page.url);
  expect(bookmarkImport()).toEqual({
    status: 'done',
    imported: 1,
    skipped: 1,
    failed,
  });
  expect(currentToast()).toMatchObject({
    message: '已导入 1 篇，跳过 1 篇，失败 6 篇',
    variant: 'info',
  });
});

it.each([
  ['SavedPageLimitExceeded', 400],
  ['NetworkError', 0],
] as const)(
  'stops on %s with partial counts and an error toast',
  async (code, status) => {
    const create = vi.mocked(savedPagesApi.create);
    create
      .mockResolvedValueOnce(page)
      .mockRejectedValueOnce(new ApiError(code, status));
    vi.mocked(savedPagesApi.setRead).mockResolvedValueOnce(undefined);
    await importBookmarks(
      bookmarks(`${pair}<a href="https://example.org/last">Last</a>`)
    );
    flush();
    expect(create.mock.calls).toEqual([[page.url], [second]]);
    expect(bookmarkImport()).toEqual({
      status: 'done',
      imported: 1,
      skipped: 0,
      failed: [],
    });
    expect(currentToast()).toMatchObject({
      message: translateErrorCode(code),
      variant: 'error',
    });
    expect(unloadPrevented()).toBe(false);
  }
);

it('keeps the imported page unread and stops even on a timeout marking it read', async () => {
  vi.mocked(savedPagesApi.create).mockResolvedValueOnce(page);
  vi.mocked(savedPagesApi.setRead).mockRejectedValueOnce(
    new ApiError('RequestTimeout', 0)
  );
  await importBookmarks(bookmarks(pair));
  flush();
  expect(savedPagesApi.create).toHaveBeenCalledExactlyOnceWith(page.url);
  expect(savedPagesApi.setRead).toHaveBeenCalledExactlyOnceWith(page.id, true);
  expect(articleById(page.id)).toMatchObject({ read: false });
  expect(bookmarkImport()).toEqual({
    status: 'done',
    imported: 1,
    skipped: 0,
    failed: [],
  });
  expect(currentToast()).toMatchObject({
    message: translateErrorCode('RequestTimeout'),
    variant: 'error',
  });
});

it('finishes the current link including its read update before stopping', async () => {
  const first = Promise.withResolvers<SavedPage>();
  vi.mocked(savedPagesApi.create).mockReturnValueOnce(first.promise);
  vi.mocked(savedPagesApi.setRead).mockResolvedValueOnce(undefined);
  const run = importBookmarks(bookmarks(pair));
  await vi.advanceTimersByTimeAsync(0);
  stopBookmarkImport();
  first.resolve(page);
  await run;
  flush();
  expect(savedPagesApi.create).toHaveBeenCalledExactlyOnceWith(page.url);
  expect(savedPagesApi.setRead).toHaveBeenCalledExactlyOnceWith(page.id, true);
  expect(bookmarkImport()).toMatchObject({ status: 'done', imported: 1 });
});

it('clears the run silently on session loss and ignores a late create response', async () => {
  const first = Promise.withResolvers<SavedPage>();
  vi.mocked(savedPagesApi.create).mockReturnValueOnce(first.promise);
  const run = importBookmarks(bookmarks(pair));
  await vi.advanceTimersByTimeAsync(0);
  expect(savedPagesApi.create).toHaveBeenCalledExactlyOnceWith(page.url);
  markUnauthenticated();
  expect(unloadPrevented()).toBe(false);
  first.resolve(page);
  await run;
  flush();
  expect(savedPagesApi.create).toHaveBeenCalledTimes(1);
  expect(savedPagesApi.setRead).not.toHaveBeenCalled();
  expect(bookmarkImport()).toEqual({ status: 'none' });
  expect(currentToast()).toBeNull();
});

it('shows only an info toast for an empty file', async () => {
  await importBookmarks(bookmarks(''));
  flush();
  expect(savedPagesApi.create).not.toHaveBeenCalled();
  expect(bookmarkImport()).toEqual({ status: 'none' });
  expect(currentToast()).toMatchObject({
    message: '文件中没有可导入的链接',
    variant: 'info',
  });
});
