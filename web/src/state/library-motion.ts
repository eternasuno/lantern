/**
 * Animated list membership changes: local removals, folder moves, and in-place reloads run inside
 * `runListTransition`, so rows leave, enter, and move instead of jumping.
 */

import { flush } from 'solid-js';
import { errorCodeOf } from '../api';
import { runListTransition } from '../ui';
import type { FetchedSnapshot } from './library';
import {
  fetchSnapshot,
  keepsCurrentRoute,
  loadScopeFirstPage,
} from './library';
import * as store from './library-store';
import { abortWindow, refreshWindow, resetWindow } from './library-window';
import type { LibraryScope } from './scope';
import { isSameScope } from './scope';

/** Applies `apply` inside a list transition when it changes the visible rows, else directly. */
export const changeRows = (
  changes: boolean,
  apply: () => void
): Promise<void> => {
  if (changes) return runListTransition(apply);

  apply();
  return Promise.resolve();
};

const isCurrent = (generation: number): boolean =>
  store.requestState.generation === generation;

const showsList = (scope: LibraryScope, unreadOnly: boolean): boolean =>
  store.listBoundary() !== null &&
  store.rowIds().length > 0 &&
  isSameScope(scope, store.activeScope()) &&
  unreadOnly === store.activeUnreadOnly();

const commitReload = async (
  snapshot: FetchedSnapshot,
  unreadOnly: boolean,
  generation: number,
  revision: number
): Promise<boolean> => {
  const canCommit = (): boolean =>
    isCurrent(generation) &&
    store.listRevision() === revision &&
    keepsCurrentRoute(snapshot, unreadOnly);
  if (!canCommit()) return false;

  let committed = false;
  await changeRows(store.changesRows(snapshot), () => {
    if (!canCommit()) return;

    store.replaceSnapshot(snapshot);
    store.setSnapshotLoading(false);
    flush();
    committed = true;
  });

  if (committed && isCurrent(generation)) refreshWindow();

  return committed;
};

/** `LIB-RELOAD-1`: keeps the current rows on screen while fetching their replacement. */
export const reloadScopeInPlace = async (
  scope: LibraryScope,
  unreadOnly: boolean
): Promise<void> => {
  if (!showsList(scope, unreadOnly)) {
    await loadScopeFirstPage(scope, unreadOnly);
    return;
  }

  const generation = ++store.requestState.generation;
  const revision = store.listRevision();
  abortWindow();
  store.setSnapshotLoading(true);
  flush();

  const routedArticle = store.routeArticleId();
  let snapshot: FetchedSnapshot;
  try {
    snapshot = await fetchSnapshot(scope, unreadOnly);
  } catch (error) {
    if (!isCurrent(generation)) return;

    const routeChanged = unreadOnly && store.routeArticleId() !== routedArticle;
    if (routeChanged) return loadScopeFirstPage(scope, unreadOnly);

    resetWindow();
    store.clearRows();
    store.setWindowError(null);
    store.setSnapshotError(errorCodeOf(error));
    store.setSnapshotLoading(false);
    flush();

    return;
  }

  const committed = await commitReload(
    snapshot,
    unreadOnly,
    generation,
    revision
  );
  if (!committed && isCurrent(generation)) {
    await loadScopeFirstPage(scope, unreadOnly);
  }
};
