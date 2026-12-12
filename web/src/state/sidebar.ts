/**
 * Sidebar state: feeds, folders, unread counts and persisted folder collapse state
 * (`LIB-COUNT-1`, `FD-FOLDER-*`, `FD-MOVE-1`).
 */

import { createMemo, createSignal, flush } from 'solid-js';
import type { Feed, Folder, SavedPageUnreadCount, UnreadCounts } from '../api';
import type { LibraryScope } from './scope';
import { onSessionCleared } from './session';
import {
  createSidebarRefresh,
  type SidebarSnapshotResults,
} from './sidebar-refresh';
import { getItem, setItem } from './storage';

/** `FD-FOLDER-2`: folder collapse state persists in `localStorage`. */
export const COLLAPSED_FOLDERS_STORAGE_KEY = 'lantern.collapsedFolders';
export const SIDEBAR_COLLAPSED_STORAGE_KEY = 'lantern.sidebarCollapsed';

const [feeds, setFeeds] = createSignal<ReadonlyArray<Feed>>([]);
const [folders, setFolders] = createSignal<ReadonlyArray<Folder>>([]);
const [savedUnreadCount, setSavedUnreadSignal] = createSignal(0);
const [savedCountBoundary, setSavedCountBoundary] = createSignal<string | null>(
  null
);
const [feedUnreadMap, setFeedUnreadMap] = createSignal<
  Readonly<Record<string, number>>
>({});
const [feedCountsBoundary, setFeedCountsBoundary] = createSignal<string | null>(
  null
);
const [collapsedFolders, setCollapsedFolders] = createSignal<
  ReadonlySet<string>
>(loadCollapsed());
const [sidebarCollapsed, setSidebarCollapsed] = createSignal<boolean>(
  loadSidebarCollapsed()
);

let feedsLoaded = false;

export {
  collapsedFolders,
  feedCountsBoundary,
  feeds,
  feedUnreadMap,
  folders,
  savedCountBoundary,
  savedUnreadCount,
  sidebarCollapsed,
};

function loadCollapsed(): ReadonlySet<string> {
  const raw = getItem(COLLAPSED_FOLDERS_STORAGE_KEY);
  if (raw === null) return new Set<string>();

  try {
    const parsed: unknown = JSON.parse(raw);
    if (!Array.isArray(parsed)) return new Set<string>();

    return new Set(
      parsed.filter((value): value is string => typeof value === 'string')
    );
  } catch {
    return new Set<string>();
  }
}

const applyCollapsed = (next: ReadonlySet<string>): void => {
  setCollapsedFolders(next);
  setItem(COLLAPSED_FOLDERS_STORAGE_KEY, JSON.stringify([...next]));
};

function loadSidebarCollapsed(): boolean {
  return getItem(SIDEBAR_COLLAPSED_STORAGE_KEY) === 'true';
}

export const toggleSidebarCollapse = (): void => {
  const collapsed = !sidebarCollapsed();
  setSidebarCollapsed(collapsed);
  setItem(SIDEBAR_COLLAPSED_STORAGE_KEY, String(collapsed));
  flush();
};

// Derived helpers stay plain accessors: they read the reactive signals and are recomputed only
// when a consumer (JSX or a memo) reads them.

export const feedUnreadCount = (feedId: string): number =>
  feedUnreadMap()[feedId] ?? 0;

const feedsByFolder = createMemo(
  () => {
    const groups = new Map<string | null, Array<Feed>>();
    for (const feed of feeds()) {
      const folderId = feed.folderId || null;
      const group = groups.get(folderId);
      if (group) group.push(feed);
      else groups.set(folderId, [feed]);
    }

    return groups;
  },
  { name: 'feedsByFolder' }
);

export const folderFeeds = (folderId: string): ReadonlyArray<Feed> =>
  feedsByFolder().get(folderId) ?? [];

export const topLevelFeeds = (): ReadonlyArray<Feed> =>
  feedsByFolder().get(null) ?? [];

/** `LIB-COUNT-1`: a folder's unread count is the sum of its feeds' counts. */
export const folderUnreadCount = (folderId: string): number =>
  folderFeeds(folderId).reduce(
    (sum, feed) => sum + feedUnreadCount(feed.id),
    0
  );

/** `LIB-COUNT-1`: the `All feeds` scope shows the sum of every feed's unread count. */
export const allFeedsUnreadCount = (): number =>
  feeds().reduce((sum, feed) => sum + feedUnreadCount(feed.id), 0);

export const scopeCountBoundary = (scope: LibraryScope): string | null =>
  scope.kind === 'later' ? savedCountBoundary() : feedCountsBoundary();

const applyCountsSnapshot = (
  countsResult: PromiseSettledResult<UnreadCounts>,
  savedResult: PromiseSettledResult<SavedPageUnreadCount>
): boolean => {
  if (countsResult.status === 'fulfilled') {
    setFeedUnreadMap(
      Object.fromEntries(
        countsResult.value.items.map((entry) => [entry.feedId, entry.count])
      )
    );
    setFeedCountsBoundary(countsResult.value.boundary);
  }

  if (savedResult.status === 'fulfilled') {
    setSavedUnreadSignal(Math.max(0, savedResult.value.count));
    setSavedCountBoundary(savedResult.value.boundary);
  }

  return (
    countsResult.status === 'fulfilled' || savedResult.status === 'fulfilled'
  );
};

const applySidebarSnapshot = (
  [
    feedsResult,
    foldersResult,
    countsResult,
    savedResult,
  ]: SidebarSnapshotResults,
  countsAllowed: boolean
): boolean => {
  if (feedsResult.status === 'fulfilled') {
    feedsLoaded = true;
    setFeeds(feedsResult.value);
  }

  if (foldersResult.status === 'fulfilled') {
    setFolders(foldersResult.value);
  }

  const countsApplied =
    countsAllowed && applyCountsSnapshot(countsResult, savedResult);
  flush();

  return countsApplied;
};

const refreshOwner = createSidebarRefresh(applySidebarSnapshot);

/** `LIB-RELOAD-1`: entering/switching a scope refreshes feeds, folders and unread counts. */
export const refreshSidebar = (): Promise<void> => refreshOwner.refresh();

/** Requests a fresh sidebar snapshot after a server-side write, scheduling at most one trailing
 * round if a pre-mutation refresh is already in flight.
 */
export const invalidateSidebar = (): Promise<void> => refreshOwner.invalidate();

/** Resolves once the feed list has been fetched (or joins any in-flight sidebar refresh). */
export const ensureFeeds = async (): Promise<void> => {
  const pending = refreshOwner.joinIfActive();
  if (pending !== null) {
    await pending;

    return;
  }

  if (feedsLoaded) return;

  await refreshSidebar();
};

export const toggleFolderCollapse = (folderId: string): void => {
  const next = new Set(collapsedFolders());
  if (next.has(folderId)) next.delete(folderId);
  else next.add(folderId);

  applyCollapsed(next);
  flush();
};

/** Selecting a feed inside a collapsed folder auto-expands it (`FD-FOLDER-2`). */
export const expandFolder = (folderId: string): void => {
  if (!collapsedFolders().has(folderId)) return;

  const next = new Set(collapsedFolders());
  next.delete(folderId);
  applyCollapsed(next);
  flush();
};

export const adjustSavedUnread = (delta: number): void => {
  refreshOwner.markStale();
  setSavedUnreadSignal((count) => Math.max(0, count + delta));
};

const updateUnreadMap = (
  update: (map: Readonly<Record<string, number>>) => Record<string, number>
) => {
  refreshOwner.markStale();
  setFeedUnreadMap((map) => update(map));
};

export const adjustFeedUnread = (feedId: string, delta: number): void => {
  updateUnreadMap((map) => {
    const next = Math.max(0, (map[feedId] ?? 0) + delta);
    const copy = { ...map };
    if (next === 0) delete copy[feedId];
    else copy[feedId] = next;
    return copy;
  });
};

export const updateFeedLocal = (feedId: string, patch: Partial<Feed>): void => {
  refreshOwner.markStale();
  setFeeds((current) =>
    current.map((feed) => (feed.id === feedId ? { ...feed, ...patch } : feed))
  );
};

export const removeFeedLocal = (feedId: string): void => {
  setFeeds((current) => current.filter((feed) => feed.id !== feedId));
  updateUnreadMap((map) => {
    const copy = { ...map };
    delete copy[feedId];

    return copy;
  });
};

/** `FD-FOLDER-4`: deleting a folder keeps its feeds and moves them to the top level. */
export const removeFolderLocal = (folderId: string): void => {
  refreshOwner.markStale();

  setFolders((current) => current.filter((folder) => folder.id !== folderId));
  setFeeds((current) =>
    current.map((feed) =>
      feed.folderId === folderId ? { ...feed, folderId: null } : feed
    )
  );
  if (collapsedFolders().has(folderId)) {
    const next = new Set(collapsedFolders());
    next.delete(folderId);
    applyCollapsed(next);
  }
};

export const clearSidebarState = (): void => {
  feedsLoaded = false;
  refreshOwner.clear();
  setFeeds([]);
  setFolders([]);
  setSavedUnreadSignal(0);
  setSavedCountBoundary(null);
  setFeedUnreadMap({});
  setFeedCountsBoundary(null);
  flush();
};

onSessionCleared(clearSidebarState);
