/**
 * Reader pane state: open article derived from the shared record store, display mode and
 * extraction (`RD-ARTICLE-1`, `RD-CONTENT-1`, `RD-EXTRACT-1`, `RD-MODE-1`, `RD-READ-1`,
 * `RD-NAV-1`, `RD-WEBPAGE-1`).
 */

import { createMemo, createSignal, flush } from 'solid-js';
import { type FeedItem, feedItemsApi, type ReaderMode } from '../api';
import { showToast } from '../ui';
import { errorText } from './errorText';
import * as library from './library';
import { refreshArticleSnapshot } from './library-mark-all';
import { articleKindOf, recordSnapshot } from './library-store';
import { type ReadTarget, targetOf } from './read-sync';
import { readRevision } from './read-sync-state';
import { fetchArticle } from './read-sync-transport';
import { clearReaderSaveState } from './reader-save';
import type { LibraryScope } from './scope';
import { onSessionCleared } from './session';
import * as sidebar from './sidebar';

const [openArticleId, setOpenArticleId] = createSignal<string | null>(null);
const [articleMissing, setArticleMissing] = createSignal(false);
const [loadingArticle, setLoadingArticle] = createSignal(false);
type DisplayMode = ReaderMode | 'embedded';

const [requestedMode, setRequestedMode] = createSignal<{
  mode: DisplayMode;
  url: string | undefined;
}>({ mode: 'default', url: undefined }, { name: 'readerRequestedMode' });
const [extracting, setExtracting] = createSignal(false);

export { saveFeedItemToLater } from './reader-save';
export { displayMode, extracting, loadingArticle, openArticleId };

/** Derived from the single article record store; no separate copy or cross-store listener. */
export const openArticle = (): library.LibraryArticle | null => {
  const id = openArticleId();
  if (id === null || articleMissing()) return null;

  return library.articleById(id);
};

const activeMode = createMemo<{
  request: ReturnType<typeof requestedMode>;
  mode: DisplayMode;
}>(
  (previous) => {
    const request = requestedMode();
    const url = openArticle()?.url;
    // Once invalidated, a request stays inactive even if its URL returns.
    const mode = previous?.request === request ? previous.mode : request.mode;

    return {
      request,
      mode: url !== undefined && url === request.url ? mode : 'default',
    };
  },
  { name: 'readerActiveMode' }
);

const displayMode = (): DisplayMode => activeMode().mode;

const setDisplayMode = (mode: DisplayMode, article = openArticle()): void => {
  setRequestedMode({ mode, url: article?.url });
};

/** `RD-ARTICLE-1`: latest navigation always wins; stale responses are discarded. */
let generation = 0;
/** Preserves manual mode changes made while initial feed preferences are still resolving. */
let modeTouched = false;
let extractToken = 0;
let inFlightExtract: {
  articleId: string;
  generation: number;
  token: number;
} | null = null;

const isStale = (requestGeneration: number): boolean =>
  requestGeneration !== generation;

const isLinklessFeedItem = (article: library.LibraryArticle | null): boolean =>
  article?.kind === 'feed' && article.url === undefined;

/** `RD-MODE-1`: only feed items with a URL use their feed's stored mode. */
const startingMode = (
  scope: LibraryScope,
  article: library.LibraryArticle | null
): ReaderMode => {
  if (scope.kind === 'later') return 'default';
  if (article?.kind !== 'feed' || article.url === undefined) return 'default';

  return (
    sidebar.feeds().find((feed) => feed.id === article.feedId)?.readerMode ??
    'default'
  );
};

const clearOpenArticle = (): void => {
  modeTouched = false;
  inFlightExtract = null;
  setOpenArticleId(null);
  setArticleMissing(false);
  setLoadingArticle(false);
  setExtracting(false);
  setDisplayMode('default');
  library.retainReaderArticle(null);
  flush();
};

const loadArticle = async (
  scope: LibraryScope,
  articleId: string,
  requestGeneration: number
): Promise<library.LibraryArticle | null | undefined> => {
  const wasCached = library.articleById(articleId) !== null;
  for (;;) {
    const snapshot = recordSnapshot();
    const loaded = await fetchArticle(articleKindOf(scope), articleId);
    if (isStale(requestGeneration)) return undefined;
    if (loaded === null) return null;

    // A batch may have cached a stale bit while this uncached opening was in flight.
    const hasCachedRead = wasCached && library.articleById(articleId) !== null;
    if (!hasCachedRead && snapshot.readRevision !== readRevision()) continue;

    library.upsertArticle(loaded, snapshot);

    return loaded;
  }
};

const loadOpeningArticle = async (
  scope: LibraryScope,
  articleId: string,
  requestGeneration: number
): Promise<library.LibraryArticle | null | undefined> => {
  try {
    return await loadArticle(scope, articleId, requestGeneration);
  } catch (error) {
    if (isStale(requestGeneration)) return undefined;

    setLoadingArticle(false);
    flush();
    showToast(errorText(error), 'error');

    return undefined;
  }
};

export const toggleOpenArticleRead = async (
  article: library.LibraryArticle,
  nextRead: boolean
): Promise<void> => {
  await library.toggleArticleRead(article, nextRead);
};

const markOpenedRead = async (
  article: library.LibraryArticle
): Promise<void> => {
  if (!article.read) await toggleOpenArticleRead(article, true);
};

const resolveInitialMode = async (
  scope: LibraryScope,
  article: library.LibraryArticle,
  requestGeneration: number
): Promise<void> => {
  if (modeTouched) return;

  if (
    scope.kind !== 'later' &&
    article.kind === 'feed' &&
    article.url !== undefined &&
    !sidebar.feeds().some((feed) => feed.id === article.feedId)
  ) {
    await sidebar.ensureFeeds();
    if (isStale(requestGeneration) || modeTouched) return;
  }

  setDisplayMode(startingMode(scope, article), article);
  flush();
};

export const openArticleByRoute = async (
  scope: LibraryScope,
  articleId: string | null
): Promise<void> => {
  generation += 1;
  const requestGeneration = generation;
  modeTouched = false;

  if (articleId === null) {
    clearOpenArticle();
    return;
  }

  library.retainReaderArticle(articleId);
  const cached = library.articleById(articleId);
  inFlightExtract = null;
  setOpenArticleId(articleId);
  setArticleMissing(false);
  setExtracting(false);
  setDisplayMode(startingMode(scope, cached), cached);
  setLoadingArticle(true);
  flush();
  const cachedRead = cached === null ? undefined : markOpenedRead(cached);

  const loaded = await loadOpeningArticle(scope, articleId, requestGeneration);
  if (loaded === undefined) return;

  if (loaded === null) {
    // `RD-ARTICLE-1`: an unknown/deleted id renders the empty reader without an error toast.
    setArticleMissing(true);
    setLoadingArticle(false);
    library.retainReaderArticle(null);
    flush();
    return;
  }

  setLoadingArticle(false);
  flush();

  const current = library.articleById(loaded.id) ?? loaded;
  const readPromise = cachedRead ?? markOpenedRead(current);
  await resolveInitialMode(scope, current, requestGeneration);
  await readPromise;
  if (isStale(requestGeneration) || modeTouched) return;

  if (displayMode() === 'extracted') await extractCurrentFeedItem();
};

/** `RD-EXTRACT-1`: toggles the extracted view, extracting the open feed item when needed. */
export const toggleExtractedMode = async (): Promise<void> => {
  if (isLinklessFeedItem(openArticle())) return;

  modeTouched = true;
  if (displayMode() === 'extracted') {
    setDisplayMode('default');
    flush();

    return;
  }

  setDisplayMode('extracted');
  flush();

  await extractCurrentFeedItem();
};

/** `RD-WEBPAGE-1`: toggles the embedded external-page view. */
export const toggleEmbeddedMode = (): void => {
  if (isLinklessFeedItem(openArticle())) return;

  modeTouched = true;
  setDisplayMode(displayMode() === 'embedded' ? 'default' : 'embedded');
  flush();
};

const isActiveExtraction = (
  requestGeneration: number,
  token: number
): boolean =>
  requestGeneration === generation && inFlightExtract?.token === token;

const beginExtraction = (articleId: string): number | null => {
  if (
    inFlightExtract?.articleId === articleId &&
    inFlightExtract.generation === generation
  ) {
    return null;
  }

  extractToken += 1;
  inFlightExtract = { articleId, generation, token: extractToken };
  setExtracting(true);
  flush();

  return extractToken;
};

const finishExtraction = (requestGeneration: number, token: number): void => {
  if (inFlightExtract?.token !== token) return;

  inFlightExtract = null;
  if (requestGeneration === generation) {
    setExtracting(false);
    flush();
  }
};

const applyExtractionResult = (articleId: string, updated: FeedItem): void => {
  const record = library.articleById(articleId);
  const { extractedContent, url } = updated;
  const canPatch =
    url !== undefined &&
    record?.url === url &&
    typeof extractedContent === 'string';
  if (canPatch) {
    library.patchArticleLocal(articleId, { extractedContent });
  } else if (requestedMode().mode === 'extracted') {
    setDisplayMode('default');
  }
};

const extractCurrentFeedItem = async (): Promise<void> => {
  const article = openArticle();
  const needsExtraction =
    article?.kind === 'feed' &&
    article.url !== undefined &&
    !article.extractedContent;
  if (!needsExtraction) return;

  const requestGeneration = generation;
  const token = beginExtraction(article.id);
  if (token === null) return;

  try {
    const updated = await feedItemsApi.extract(article.id);
    if (!isActiveExtraction(requestGeneration, token)) return;

    applyExtractionResult(article.id, updated);
  } catch (error) {
    if (!isActiveExtraction(requestGeneration, token)) return;

    if (requestedMode().mode === 'extracted') setDisplayMode('default');
    showToast(errorText(error), 'error');
  } finally {
    finishExtraction(requestGeneration, token);
  }
};

/** `RD-NAV-1`: prev/next step through the snapshot IDs. */
export const adjacentArticleIds = (): {
  prevId: string | null;
  nextId: string | null;
} => {
  const ids = library.rowIds();
  const id = openArticleId();
  const index = id === null ? -1 : ids.indexOf(id);
  if (index < 0) return { prevId: null, nextId: null };

  return {
    prevId: ids[index - 1] ?? null,
    nextId: ids[index + 1] ?? null,
  };
};

/** Refreshes the selected record without marking it read. */
export const refreshOpenArticle = async (
  covers: (target: ReadTarget) => boolean
): Promise<void> => {
  const current = openArticle();
  if (current === null || !covers(targetOf(current))) return;

  const reqGen = generation;
  await refreshArticleSnapshot(current.kind, current.id, (loaded, snapshot) => {
    const stale =
      isStale(reqGen) || openArticleId() !== current.id || articleMissing();
    if (stale) return;

    if (loaded !== null) library.upsertArticle(loaded, snapshot);
    else {
      setArticleMissing(true);
      library.retainReaderArticle(null);
    }
    flush();
  });
};

export const clearReaderState = (): void => {
  generation += 1;
  clearReaderSaveState();
  clearOpenArticle();
};

onSessionCleared(clearReaderState);
