import { ApiError, type SavedPage, savedPagesApi } from '../api';
import { t } from '../i18n';
import { showToast } from '../ui';
import { sessionGeneration } from './session';

/**
 * `SP-ADD-1`: creates a saved page and reports the outcome in a toast without navigating.
 * Returns `null` when the session changes or the URL is already saved.
 */
export const saveLinkToLater = async (
  url: string
): Promise<SavedPage | null> => {
  const startSession = sessionGeneration();
  try {
    const page = await savedPagesApi.create(url);
    if (sessionGeneration() !== startSession) return null;

    showToast(t('later.addedToast'), 'success');

    return page;
  } catch (error) {
    if (sessionGeneration() !== startSession) return null;
    if (!(error instanceof ApiError) || error.code !== 'SavedPageAlreadyExists')
      throw error;

    showToast(t('errors.SavedPageAlreadyExists'), 'info');

    return null;
  }
};
