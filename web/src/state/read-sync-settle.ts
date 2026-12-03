import { flush } from 'solid-js';
import { articleById } from './library-store';
import type { ReadEntry } from './read-sync-state';
import {
  entries,
  queueState,
  resolveWaiters,
  setDisplay,
} from './read-sync-state';
import { isAmbiguousError } from './read-sync-transport';

export const settleSuccess = (
  ids: ReadonlyArray<string>,
  sentRead: boolean
): void => {
  queueState.readRevision += 1;
  for (const id of ids) {
    const entry = entries.get(id);
    if (entry === undefined) continue;
    entry.inflight = false;
    entry.confirmed = sentRead;
    resolveWaiters(id, entry);
  }
};

const settleFailedEntry = (
  id: string,
  entry: ReadEntry,
  ambiguous: boolean
): boolean => {
  entry.inflight = false;
  const unknownPrior = entry.confirmed === undefined;
  if (ambiguous) entry.confirmed = undefined;

  let lost = false;
  if (entry.queuedCount === 0) {
    lost =
      entry.confirmed === undefined || setDisplay(id, entry, entry.confirmed);
    if (unknownPrior && articleById(id) !== null) {
      queueState.refreshAfterDrain = true;
    }
  }

  resolveWaiters(id, entry);

  return lost;
};

export const settleFailure = (
  ids: ReadonlyArray<string>,
  error: unknown
): boolean => {
  queueState.readRevision += 1;
  const ambiguous = isAmbiguousError(error);
  if (ambiguous) queueState.refreshAfterDrain = true;

  let lostAny = false;
  for (const id of ids) {
    const entry = entries.get(id);
    if (entry !== undefined && settleFailedEntry(id, entry, ambiguous)) {
      lostAny = true;
    }
  }
  if (lostAny) flush();
  return lostAny;
};
