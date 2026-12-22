import { createSignal, flush } from 'solid-js';
import type { Feed } from '../api';
import { feeds, folderFeeds, folders, topLevelFeeds } from '../state';

export interface FeedRowPlacement {
  /** Feeds to render under a folder, or at the top level for `null`. */
  rows: (folderId: string | null) => ReadonlyArray<Feed>;
  hold: (feed: Feed) => void;
  release: (feedId: string, row: HTMLElement | undefined) => void;
}

/**
 * `FD-MOVE-1`: moving a row would unmount its open menu, so a feed moved from that menu keeps
 * its row in place until the menu closes.
 */
export const createFeedRowPlacement = (
  tree: () => HTMLElement | undefined
): FeedRowPlacement => {
  const [held, setHeld] = createSignal<{
    feedId: string;
    folderId: string | null;
  } | null>(null);

  const rows = (folderId: string | null): ReadonlyArray<Feed> => {
    const row = held();
    if (
      row === null ||
      (row.folderId !== null &&
        !folders().some((folder) => folder.id === row.folderId))
    ) {
      return folderId === null ? topLevelFeeds() : folderFeeds(folderId);
    }

    return feeds().filter(
      (feed) =>
        (feed.id === row.feedId ? row.folderId : feed.folderId || null) ===
        folderId
    );
  };

  const hold = (feed: Feed): void => {
    if (held()?.feedId === feed.id) return;

    setHeld({ feedId: feed.id, folderId: feed.folderId || null });
  };

  const release = (feedId: string, row: HTMLElement | undefined): void => {
    if (held()?.feedId !== feedId) return;

    const hadFocus = row?.contains(document.activeElement);
    setHeld(null);
    flush();
    if (!hadFocus || row?.isConnected) return;

    // Each row ends with its scope menu button. A collapsed folder hides the feed's row.
    const folderId = feeds().find((feed) => feed.id === feedId)?.folderId;
    const target =
      tree()?.querySelector(`[data-feed-id="${feedId}"]`) ??
      tree()?.querySelector(`[data-folder-id="${folderId}"]`);
    if (target) [...target.querySelectorAll('button')].at(-1)?.focus();
  };

  return { rows, hold, release };
};
