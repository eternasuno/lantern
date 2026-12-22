import { createSignal } from 'solid-js';
import { ApiError, type SavedPage, savedPagesApi } from '../api';
import { t } from '../i18n';
import { showToast } from '../ui';
import { type Bookmark, parseBookmarks } from './bookmark-file';
import { errorText } from './errorText';
import {
  activeScope,
  activeUnreadOnly,
  insertSavedPageLocal,
  isLibraryMounted,
} from './library';
import { onSessionCleared } from './session';
import { invalidateSidebar } from './sidebar';

interface ImportResult {
  status: 'done';
  imported: number;
  skipped: number;
  failed: Array<string>;
}

type BookmarkImport =
  | { status: 'none' }
  | { status: 'running'; current: number; total: number; stopping: boolean }
  | ImportResult;

const linkErrors = new Set([
  'InvalidPageUrl',
  'WebpageFetcherError',
  'ArticleExtractorError',
  'ArticleEmptyContent',
  'TooManyRequests',
  'RequestTimeout',
]);

export { bookmarkImport };

const [bookmarkImport, setBookmarkImport] = createSignal<BookmarkImport>({
  status: 'none',
});

// Signal writes are batched. Claim the run synchronously, including file reading.
interface ImportRun {
  stopping: boolean;
}

let activeRun: ImportRun | undefined;

function guardUnload(event: BeforeUnloadEvent): void {
  event.preventDefault();
  const unloadEvent = event;
  unloadEvent.returnValue = '';
}

function releaseRun(): void {
  activeRun = undefined;
  window.removeEventListener('beforeunload', guardUnload);
}

onSessionCleared(() => {
  releaseRun();
  setBookmarkImport({ status: 'none' });
});

export function stopBookmarkImport(): void {
  if (!activeRun) return;

  activeRun.stopping = true;
  setBookmarkImport((state) =>
    state.status === 'running' ? { ...state, stopping: true } : state
  );
}

export function bookmarkImportSummary(result: ImportResult): string {
  return t('settings.bookmarksResult', {
    imported: result.imported,
    skipped: result.skipped,
    failed: result.failed.length,
  });
}

function publishPage(page: SavedPage): void {
  // Entering the library reloads the list and sidebar (`LIB-RELOAD-1`).
  if (!isLibraryMounted()) return;

  if (activeScope().kind === 'later' && !(page.read && activeUnreadOnly())) {
    insertSavedPageLocal(page);

    return;
  }

  void invalidateSidebar();
}

function recordError(result: ImportResult, url: string, error: unknown): void {
  if (!(error instanceof ApiError)) throw error;

  if (error.code === 'SavedPageAlreadyExists') {
    result.skipped++;

    return;
  }

  if (!linkErrors.has(error.code)) throw error;

  result.failed.push(url);
}

async function importLink(
  run: ImportRun,
  result: ImportResult,
  { url, read }: Bookmark
): Promise<void> {
  let page: SavedPage;
  try {
    page = await savedPagesApi.create(url);
  } catch (error) {
    if (activeRun === run) recordError(result, url, error);

    return;
  }

  if (activeRun !== run) return;

  result.imported++;
  try {
    if (read) {
      await savedPagesApi.setRead(page.id, true);
      page = { ...page, read };
    }
  } finally {
    if (activeRun === run) publishPage(page);
  }
}

async function importLinks(
  run: ImportRun,
  links: Array<Bookmark>,
  result: ImportResult
): Promise<void> {
  for (const [index, link] of links.entries()) {
    if (run.stopping || activeRun !== run) break;

    setBookmarkImport({
      status: 'running',
      current: index + 1,
      total: links.length,
      stopping: false,
    });
    await importLink(run, result, link);
  }
}

export async function importBookmarks(file: File): Promise<void> {
  if (activeRun) return;

  const run = { stopping: false };
  activeRun = run;
  const result: ImportResult = {
    status: 'done',
    imported: 0,
    skipped: 0,
    failed: [],
  };
  try {
    const html = await file.text();
    if (activeRun !== run) return;

    const links = parseBookmarks(html);
    if (!links.length) {
      showToast(t('settings.bookmarksEmpty'), 'info');

      return;
    }

    window.addEventListener('beforeunload', guardUnload);
    await importLinks(run, links, result);

    if (activeRun !== run) return;

    setBookmarkImport(result);
    showToast(
      bookmarkImportSummary(result),
      result.failed.length > 0 ? 'info' : 'success'
    );
  } catch (error) {
    if (activeRun !== run) return;

    setBookmarkImport(result);
    showToast(errorText(error), 'error');
  } finally {
    if (activeRun === run) releaseRun();
  }
}
