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

const takeUrlParam = (raw: string): { value: string | null; rest: string } => {
  const params = new URLSearchParams(raw);
  if (!params.has('url')) return { value: null, rest: raw };

  const value = params.get('url') ?? '';
  params.delete('url');
  return { value, rest: params.toString() };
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

  const fromHash = takeUrlParam(hash.startsWith('#') ? hash.slice(1) : hash);
  if (fromHash.value === null) return null;

  quickSaveDraft = fromHash.value;
  const nextHash = fromHash.rest.length > 0 ? `#${fromHash.rest}` : '';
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
