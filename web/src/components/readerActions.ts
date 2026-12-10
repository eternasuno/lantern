import { savedPagesApi } from '../api';
import { t } from '../i18n';
import {
  errorText,
  isLibraryMounted,
  type LibraryArticle,
  openArticleId,
  refreshSidebar,
  removeSavedPageLocal,
  saveFeedItemToLater,
} from '../state';
import { showToast } from '../ui';
import type { ReaderNav } from './readerNav';

/** `later.md:17` / `SP-ADD-1`: save the open feed item and stay on it. */
export const saveOpenArticle = async (
  article: LibraryArticle
): Promise<void> => {
  if (article.kind !== 'feed' || article.url === undefined) return;

  await saveFeedItemToLater(article.id);
};

/** `later.md:18`: deleting a saved page returns to `/later`. */
export const deleteOpenArticle = async (
  nav: ReaderNav,
  article: LibraryArticle
): Promise<void> => {
  if (article.kind !== 'later') return;
  if (!window.confirm(t('later.deleteConfirm'))) return;

  try {
    await savedPagesApi.remove(article.id);
  } catch (error) {
    showToast(errorText(error), 'error');

    return;
  }

  // The local unread adjustment lands before the refresh can publish the server count.
  await removeSavedPageLocal(article.id);
  void refreshSidebar();
  if (isLibraryMounted() && openArticleId() === article.id) {
    nav.onNavigate(nav.laterUrl());
  }
};
