import { describe, expect, it, vi } from 'vitest';
import { ApiError, savedPagesApi } from '../src/api';
import { createOrFindSavedPage } from '../src/state/saved-page-create';

const page = {
  id: 'page-42',
  url: 'https://example.com/private',
  title: 'Private Post',
  content: '<p>Body</p>',
  read: false,
};

describe('createOrFindSavedPage create and conflict lookup', () => {
  it('resolves 409 SavedPageAlreadyExists by id instead of redacted URL lookup', async () => {
    const privateUrl = 'https://user:pass@example.com/private';
    vi.mocked(savedPagesApi.create).mockRejectedValueOnce(
      new ApiError(
        'SavedPageAlreadyExists',
        409,
        'https://[redacted]@example.com/private',
        page.id
      )
    );
    vi.mocked(savedPagesApi.getById).mockResolvedValueOnce(page);

    await expect(createOrFindSavedPage(privateUrl)).resolves.toEqual({
      page,
      created: false,
    });

    expect(savedPagesApi.create).toHaveBeenCalledExactlyOnceWith(privateUrl);
    expect(savedPagesApi.getById).toHaveBeenCalledExactlyOnceWith(page.id);
    expect(
      vi.mocked(savedPagesApi.create).mock.invocationCallOrder[0]
    ).toBeLessThan(
      vi.mocked(savedPagesApi.getById).mock.invocationCallOrder[0]
    );
  });
});

it('propagates the saved-page limit error with its translated copy', async () => {
  const { setLocale, translateErrorCode } = await import('../src/i18n');
  vi.mocked(savedPagesApi.create).mockRejectedValueOnce(
    new ApiError('SavedPageLimitExceeded', 400)
  );
  await expect(createOrFindSavedPage(page.url)).rejects.toMatchObject({
    code: 'SavedPageLimitExceeded',
    status: 400,
  });
  expect(savedPagesApi.create).toHaveBeenCalledExactlyOnceWith(page.url);
  expect(savedPagesApi.getById).not.toHaveBeenCalled();
  setLocale('en');
  expect(translateErrorCode('SavedPageLimitExceeded')).toBe(
    'Read Later can hold at most 10,000 pages'
  );
  setLocale('zh-CN');
  expect(translateErrorCode('SavedPageLimitExceeded')).toBe(
    '稍后阅读最多保存 10000 篇'
  );
});

it('throws when 409 SavedPageAlreadyExists lacks an id', async () => {
  vi.mocked(savedPagesApi.create).mockRejectedValueOnce(
    new ApiError('SavedPageAlreadyExists', 409, page.url)
  );

  await expect(createOrFindSavedPage(page.url)).rejects.toMatchObject({
    code: 'SavedPageAlreadyExists',
    status: 409,
  });
  expect(savedPagesApi.create).toHaveBeenCalledExactlyOnceWith(page.url);
  expect(savedPagesApi.getById).not.toHaveBeenCalled();
});

it('throws when getById returns null or non-duplicate errors occur', async () => {
  vi.mocked(savedPagesApi.create).mockRejectedValueOnce(
    new ApiError('SavedPageAlreadyExists', 409, undefined, page.id)
  );
  vi.mocked(savedPagesApi.getById).mockResolvedValueOnce(null);

  await expect(createOrFindSavedPage(page.url)).rejects.toBeInstanceOf(
    ApiError
  );

  vi.mocked(savedPagesApi.create).mockRejectedValueOnce(
    new ApiError('InvalidPageUrl', 400)
  );
  await expect(createOrFindSavedPage('bad')).rejects.toMatchObject({
    code: 'InvalidPageUrl',
    status: 400,
  });
});
