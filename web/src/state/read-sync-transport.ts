import type { FeedItem, SavedPage } from '../api';
import { ApiError, feedItemsApi, savedPagesApi } from '../api';
import type { LibraryArticle } from './library-store';
import { toLibraryArticle } from './library-store';

export const isAmbiguousError = (error: unknown): boolean =>
  !(error instanceof ApiError && error.status > 0);

export const sendSetRead = (
  kind: LibraryArticle['kind'],
  id: string,
  read: boolean
): Promise<void> =>
  kind === 'later'
    ? savedPagesApi.setRead(id, read)
    : feedItemsApi.setRead(id, read);

export const sendMarkIdsRead = (
  kind: LibraryArticle['kind'],
  ids: ReadonlyArray<string>
): Promise<void> =>
  kind === 'later'
    ? savedPagesApi.markIdsRead(ids)
    : feedItemsApi.markIdsRead(ids);

/** Fetches one article detail; `null` when it no longer exists. */
export const fetchArticle = async (
  kind: LibraryArticle['kind'],
  id: string
): Promise<LibraryArticle | null> => {
  const remote: SavedPage | FeedItem | null =
    kind === 'later'
      ? await savedPagesApi.getById(id)
      : await feedItemsApi.getById(id);
  return remote === null ? null : toLibraryArticle(kind, remote);
};
