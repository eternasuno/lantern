import { ApiError, type SavedPage, savedPagesApi } from '../api';
import { t } from '../i18n';
import { showToast } from '../ui';

let quickSaveDraft: string | null = null;

export const peekQuickSaveDraft = (): string | null => quickSaveDraft;

export const setQuickSaveDraft = (value: string): void => {
  quickSaveDraft = value;
};

export const clearQuickSaveDraft = (): void => {
  quickSaveDraft = null;
};

/**
 * `later.md`: consumes `/save#url=...` into tab-scoped in-memory state and returns the
 * stripped path so the URL never remains in the address bar or `/login?next=`.
 */
export const consumeQuickSaveLocation = (
  pathname: string,
  search: string,
  hash: string
): string | null => {
  if (pathname !== '/save') return null;

  const params = new URLSearchParams(
    hash.startsWith('#') ? hash.slice(1) : hash
  );
  const url = params.get('url');
  if (url === null) return null;

  quickSaveDraft = url;
  params.delete('url');
  const rest = params.toString();
  const nextHash = rest.length > 0 ? `#${rest}` : '';

  return `${pathname}${search}${nextHash}`;
};

/**
 * `SP-ADD-1`: creates a saved page and reports the outcome in a toast without navigating.
 * Returns `null` when the URL is already saved (`409 SavedPageAlreadyExists`).
 */
export const saveLinkToLater = async (
  url: string
): Promise<SavedPage | null> => {
  try {
    const page = await savedPagesApi.create(url);
    showToast(t('later.addedToast'), 'success');
    return page;
  } catch (error) {
    if (!(error instanceof ApiError) || error.code !== 'SavedPageAlreadyExists')
      throw error;

    showToast(t('errors.SavedPageAlreadyExists'), 'info');
    return null;
  }
};
