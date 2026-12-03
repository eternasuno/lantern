/**
 * Sidebar refresh owner (`LIB-RELOAD-1`), queue-aware count gating, drain sync,
 * 60 s periodic polling, and visibility recovery.
 */

import type { Feed, Folder, SavedPageUnreadCount, UnreadCounts } from '../api';
import { feedsApi, foldersApi, savedPagesApi } from '../api';
import { onQueueDrained, queueEpoch, queueIdle } from './read-sync';
import { onSessionCleared } from './session';

const SIDEBAR_REFRESH_INTERVAL_MS = 60_000;

export type SidebarSnapshotResults = [
  PromiseSettledResult<Array<Feed>>,
  PromiseSettledResult<Array<Folder>>,
  PromiseSettledResult<UnreadCounts>,
  PromiseSettledResult<SavedPageUnreadCount>,
];

type ApplySnapshot = (
  results: SidebarSnapshotResults,
  countsAllowed: boolean
) => boolean;

interface SidebarRefreshOwner {
  refresh: () => Promise<void>;
  invalidate: () => Promise<void>;
  joinIfActive: () => Promise<void> | null;
  markStale: () => void;
  clear: () => void;
}

interface ActiveRefresh {
  promise: Promise<void>;
  resume?: () => void;
}

let applySnapshot: ApplySnapshot | null = null;
let activeRefresh: ActiveRefresh | null = null;
let revision = 0;
let refreshOnDrain = false;

type LibraryTickListener = (reason: 'periodic' | 'visible') => void;

const libraryTickListeners = new Set<LibraryTickListener>();
const activeMounts = new Set<symbol>();
let pollingTimer: ReturnType<typeof setTimeout> | null = null;
let stopDrainListener: (() => void) | null = null;
let visibilityBound = false;

export const onLibraryTick = (listener: LibraryTickListener): (() => void) => {
  libraryTickListeners.add(listener);
  return () => {
    libraryTickListeners.delete(listener);
  };
};

const isPollingMounted = (): boolean => activeMounts.size > 0;

const clearPollingTimer = (): void => {
  if (pollingTimer === null) return;
  clearTimeout(pollingTimer);
  pollingTimer = null;
};

const schedulePollingTimer = (): void => {
  clearPollingTimer();
  if (!isPollingMounted() || document.hidden) return;
  pollingTimer = setTimeout(onPollingTick, SIDEBAR_REFRESH_INTERVAL_MS);
};

function onPollingTick(): void {
  pollingTimer = null;
  if (!isPollingMounted() || document.hidden) return;
  schedulePollingTimer();
  if (!queueIdle()) return;

  for (const listener of libraryTickListeners) listener('periodic');
  void startOrJoinRefresh();
}

const onVisibilityChange = (): void => {
  if (!isPollingMounted()) return;
  if (document.hidden) {
    clearPollingTimer();
    return;
  }
  schedulePollingTimer();
  for (const listener of libraryTickListeners) listener('visible');
  void startOrJoinRefresh();
};

const onDrain = (): void => {
  activeRefresh?.resume?.();
  if (isPollingMounted() || refreshOnDrain) void startOrJoinRefresh();
};

const finishRound = (
  apply: ApplySnapshot,
  results: SidebarSnapshotResults,
  startRevision: number,
  startQueueEpoch: number | null
): boolean => {
  const idle = queueIdle();
  const countsAllowed = idle && startQueueEpoch === queueEpoch();
  refreshOnDrain = !idle;
  if (revision === startRevision && apply(results, countsAllowed)) {
    schedulePollingTimer();
  }

  const superseded = revision !== startRevision;

  return superseded || (idle && !countsAllowed);
};

const runRefresh = async (
  owner: ActiveRefresh,
  apply: ApplySnapshot
): Promise<void> => {
  try {
    while (activeRefresh === owner) {
      const startRevision = revision;
      const startQueueEpoch = queueIdle() ? queueEpoch() : null;
      const results: SidebarSnapshotResults = await Promise.allSettled([
        feedsApi.list(),
        foldersApi.list(),
        feedsApi.unreadCounts(),
        savedPagesApi.unreadCount(),
      ]);

      if (
        activeRefresh !== owner ||
        !finishRound(apply, results, startRevision, startQueueEpoch)
      ) {
        return;
      }

      if (!queueIdle()) {
        await new Promise<void>((resolve) => {
          owner.resume = resolve;
        });
        delete owner.resume;
      }
    }
  } finally {
    if (activeRefresh === owner) activeRefresh = null;
  }
};

const startOrJoinRefresh = (): Promise<void> => {
  if (applySnapshot === null) return Promise.resolve();
  if (activeRefresh !== null) return activeRefresh.promise;

  stopDrainListener ??= onQueueDrained(onDrain);
  const owner: ActiveRefresh = { promise: Promise.resolve() };
  activeRefresh = owner;
  owner.promise = runRefresh(owner, applySnapshot);

  return owner.promise;
};

const markStale = (): void => {
  revision += 1;
};

export const createSidebarRefresh = (
  apply: ApplySnapshot
): SidebarRefreshOwner => {
  applySnapshot = apply;

  return {
    refresh: startOrJoinRefresh,
    invalidate: () => {
      markStale();

      return startOrJoinRefresh();
    },
    joinIfActive: () => activeRefresh?.promise ?? null,
    markStale,
    clear: () => {
      activeRefresh?.resume?.();
      activeRefresh = null;
      refreshOnDrain = false;
    },
  };
};

const stopPolling = (): void => {
  clearPollingTimer();
  if (visibilityBound) {
    document.removeEventListener('visibilitychange', onVisibilityChange);
    visibilityBound = false;
  }
};

const clearSidebarRefresh = (): void => {
  activeMounts.clear();
  libraryTickListeners.clear();
  stopPolling();
  stopDrainListener?.();
  stopDrainListener = null;
};

export const mountSidebarRefresh = (): (() => void) => {
  const token = Symbol('sidebar-refresh');
  const wasEmpty = activeMounts.size === 0;
  activeMounts.add(token);

  if (wasEmpty) {
    stopDrainListener ??= onQueueDrained(onDrain);
    document.addEventListener('visibilitychange', onVisibilityChange);
    visibilityBound = true;
    schedulePollingTimer();
  }

  return () => {
    if (!activeMounts.delete(token)) return;
    if (activeMounts.size === 0) stopPolling();
  };
};

onSessionCleared(clearSidebarRefresh);
