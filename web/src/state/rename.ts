import { flush } from 'solid-js';
import { feedsApi, savedPagesApi } from '../api';
import { t } from '../i18n';
import { showToast } from '../ui';
import { reloadScopeInPlace } from './library-motion';
import {
  activeScope,
  activeUnreadOnly,
  isLibraryMounted,
  setArticleTitle,
} from './library-store';
import { sessionGeneration } from './session';
import * as sidebar from './sidebar';

/** `FD-TITLE-1`: feeds sort by title, so the sidebar and grouped lists reload in the new order. */
export const renameFeed = async (
  feedId: string,
  title: string
): Promise<void> => {
  const startSession = sessionGeneration();
  await feedsApi.setTitle(feedId, title);
  if (sessionGeneration() !== startSession) return;

  sidebar.updateFeedLocal(feedId, { title });
  flush();
  showToast(t('rename.savedToast'), 'success');
  void sidebar.invalidateSidebar();

  const scope = activeScope();
  if (isLibraryMounted() && (scope.kind === 'all' || scope.kind === 'folder')) {
    void reloadScopeInPlace(scope, activeUnreadOnly());
  }
};

/** `SP-TITLE-1` */
export const renameSavedPage = async (
  pageId: string,
  title: string
): Promise<void> => {
  const startSession = sessionGeneration();
  await savedPagesApi.setTitle(pageId, title);
  if (sessionGeneration() !== startSession) return;

  setArticleTitle(pageId, title);
  flush();
  showToast(t('rename.savedToast'), 'success');
};
