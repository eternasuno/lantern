import type { LibraryArticle } from './library-store';
import {
  articleById,
  markCachedArticlesRead,
  patchArticle,
} from './library-store';
import * as sidebar from './sidebar';

export type ReadTarget = BarrierTarget & { read: boolean };

export type UnknownReadTarget = BarrierTarget & { read?: never };

export interface BarrierTarget {
  id: string;
  kind: LibraryArticle['kind'];
  feedId: string | null;
}

export type BarrierOutcome = 'ok' | 'failed' | 'ambiguous';
export type EnqueueBarrierResult = BarrierOutcome | 'cleared';

export interface ReadBarrier {
  affects: (entry: BarrierTarget) => boolean;
  execute: () => Promise<BarrierOutcome>;
}

export interface ReadEntry {
  kind: LibraryArticle['kind'];
  feedId: string | null;
  /** Last server-confirmed value, or undefined if unknown or invalidated by an ambiguous write. */
  confirmed: boolean | undefined;
  /** Latest queued intent, else the last display value. */
  display: boolean;
  /** Unknown-prior intents leave count reconciliation to the post-drain refresh. */
  adjustsUnread: boolean;
  inflight: boolean;
  queuedCount: number;
  /** Resolved with confirmed value once the article has no queued/in-flight intent, or `null`. */
  waiters: Array<(confirmed: boolean | null) => void>;
}

interface IntentItem {
  type: 'intent';
  id: string;
  read: boolean;
}

export interface BarrierItem {
  type: 'barrier';
  barrier: ReadBarrier;
  resolve: (result: EnqueueBarrierResult) => void;
}

type QueueItem = IntentItem | BarrierItem;

export const entries = new Map<string, ReadEntry>();

export const queue: Array<QueueItem> = [];
export const drainListeners = new Set<() => void>();

export const queueState = {
  epoch: 0,
  readRevision: 0,
  mutationEpoch: 0,
  dispatching: false,
  refreshAfterDrain: false,
  activeBarrier: null as BarrierItem | null,
};

export const readRevision = (): number => queueState.readRevision;

export const isEntryIdle = (entry: ReadEntry): boolean =>
  !entry.inflight && entry.queuedCount === 0;

export const hasActiveEntry = (id: string): boolean => {
  const entry = entries.get(id);
  return entry !== undefined && !isEntryIdle(entry);
};

export const dropIdleUnknownEntry = (id: string): void => {
  const entry = entries.get(id);
  if (
    entry !== undefined &&
    entry.confirmed === undefined &&
    isEntryIdle(entry)
  )
    entries.delete(id);
};

export const resolveWaiters = (id: string, entry: ReadEntry): void => {
  if (!isEntryIdle(entry)) return;

  const value = entry.confirmed ?? null;
  for (const resolve of entry.waiters.splice(0)) resolve(value);
  if (entry.confirmed !== undefined) entries.delete(id);
};

export const targetOf = (article: LibraryArticle): ReadTarget => ({
  id: article.id,
  kind: article.kind,
  feedId: article.kind === 'feed' ? article.feedId : null,
  read: article.read,
});

export const mergeSnapshotRead = (
  id: string,
  read: boolean,
  current: boolean
): boolean => {
  const entry = entries.get(id);
  if (entry === undefined) return read;
  if (!entry.inflight && current) {
    entry.confirmed = read;
    if (entry.queuedCount === 0) entry.display = read;
  }

  return isEntryIdle(entry) ? read : entry.display;
};

export const ensureEntry = (
  target: ReadTarget | UnknownReadTarget
): ReadEntry => {
  const existing = entries.get(target.id);
  if (existing !== undefined) return existing;

  const entry: ReadEntry = {
    kind: target.kind,
    feedId: target.feedId,
    confirmed: target.read,
    display: target.read ?? true,
    adjustsUnread: target.read !== undefined,
    inflight: false,
    queuedCount: 0,
    waiters: [],
  };
  entries.set(target.id, entry);
  return entry;
};

const adjustUnread = (entry: ReadEntry, read: boolean): void => {
  const delta = read ? -1 : 1;
  if (entry.kind === 'later') sidebar.adjustSavedUnread(delta);
  else if (entry.feedId !== null) sidebar.adjustFeedUnread(entry.feedId, delta);
};

export const setDisplay = (
  id: string,
  entry: ReadEntry,
  read: boolean
): boolean => {
  if (entry.display === read) return false;

  entry.display = read;
  if (entry.adjustsUnread || articleById(id) !== null)
    patchArticle(id, { read });
  if (entry.adjustsUnread) adjustUnread(entry, read);

  return true;
};

const settleCoveredEntry = (
  id: string,
  entry: ReadEntry,
  outcome: 'ok' | 'ambiguous'
): void => {
  if (outcome === 'ambiguous') {
    entry.confirmed = undefined;
    return;
  }

  entry.confirmed = true;
  // Badges are left to the post-drain count refresh, which already excludes these rows.
  if (entry.queuedCount === 0 && !entry.display) {
    entry.display = true;
    patchArticle(id, { read: true });
  }
};

export const applyBarrierSettlement = (
  barrier: ReadBarrier,
  outcome: 'ok' | 'ambiguous'
): void => {
  for (const [id, entry] of entries) {
    if (barrier.affects({ id, kind: entry.kind, feedId: entry.feedId }))
      settleCoveredEntry(id, entry, outcome);
  }

  if (outcome === 'ok') markCachedArticlesRead(barrier.affects);
};
