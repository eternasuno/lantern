import type { LibraryArticle } from './library-store';
import { requestRead, targetOf } from './read-sync';

/**
 * `LIB-FILTER-1` / `LIB-READ-1`: shows `nextRead` immediately and syncs it in the background. Rows
 * never leave the loaded list, and the action is never gated by in-flight state. Resolves once the
 * article's request queue is idle, with whether the server-confirmed state equals `nextRead`.
 */
export const toggleArticleRead = async (
  article: LibraryArticle,
  nextRead: boolean
): Promise<boolean> =>
  (await requestRead(targetOf(article), nextRead)) === nextRead;
