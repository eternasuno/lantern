import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { ApiError, savedPagesApi } from '../src/api';
import { setLocale, translateErrorCode } from '../src/i18n';
import { saveLinkToLater } from '../src/state/saved-page-create';
import { markUnauthenticated } from '../src/state/session';
import { currentToast, dismissToast } from '../src/ui';
import { deferResult } from './support/d-state-mocks';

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
    new ApiError('SavedPageAlreadyExists', 409, page.url)
  );

  await expect(saveLinkToLater(page.url)).resolves.toBeNull();

  expect(savedPagesApi.getById).not.toHaveBeenCalled();
  expect(currentToast()).toMatchObject({ message: '该文章已在稍后阅读中' });
});

it.each(['success', 'duplicate', 'failure'])(
  'ignores a late create %s after logout',
  async (outcome) => {
    const create = deferResult(savedPagesApi.create);
    const saving = saveLinkToLater(page.url);
    markUnauthenticated();
    if (outcome === 'success') create.resolve(page);
    else if (outcome === 'duplicate')
      create.reject(new ApiError('SavedPageAlreadyExists', 409));
    else create.reject(new Error('offline'));

    await expect(saving).resolves.toBeNull();
    expect(currentToast()).toBeNull();
  }
);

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
