import { ApiError, type SavedPage, savedPagesApi } from '../api';
import { t } from '../i18n';
import { showToast } from '../ui';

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
