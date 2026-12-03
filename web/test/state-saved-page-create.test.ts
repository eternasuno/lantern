import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { ApiError, savedPagesApi } from '../src/api';
import { setLocale, translateErrorCode } from '../src/i18n';
import { saveLinkToLater } from '../src/state/saved-page-create';
import { currentToast, dismissToast } from '../src/ui';

const page = {
  id: 'page-42',
  url: 'https://example.com/private',
  title: 'Private Post',
  content: '<p>Body</p>',
  read: false,
};

beforeEach(() => {
  setLocale('zh-CN');
});

afterEach(() => {
  dismissToast();
});

it('saveLinkToLater returns the created page with a success toast', async () => {
  vi.mocked(savedPagesApi.create).mockResolvedValueOnce(page);

  await expect(saveLinkToLater(page.url)).resolves.toEqual(page);

  expect(savedPagesApi.create).toHaveBeenCalledExactlyOnceWith(page.url);
  expect(currentToast()).toMatchObject({ message: '文章已添加' });
});

it('saveLinkToLater resolves a duplicate to null with an info toast', async () => {
  vi.mocked(savedPagesApi.create).mockRejectedValueOnce(
    new ApiError('SavedPageAlreadyExists', 409, page.url, page.id)
  );

  await expect(saveLinkToLater(page.url)).resolves.toBeNull();

  expect(savedPagesApi.getById).not.toHaveBeenCalled();
  expect(currentToast()).toMatchObject({ message: '该文章已在稍后阅读中' });
});

it('propagates other errors with their translated copy', async () => {
  vi.mocked(savedPagesApi.create).mockRejectedValueOnce(
    new ApiError('SavedPageLimitExceeded', 400)
  );
  await expect(saveLinkToLater(page.url)).rejects.toMatchObject({
    code: 'SavedPageLimitExceeded',
    status: 400,
  });
  expect(currentToast()).toBeNull();
  setLocale('en');
  expect(translateErrorCode('SavedPageLimitExceeded')).toBe(
    'Read Later can hold at most 10,000 pages'
  );
  setLocale('zh-CN');
  expect(translateErrorCode('SavedPageLimitExceeded')).toBe(
    '稍后阅读最多保存 10000 篇'
  );
});
