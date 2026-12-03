import { useLocation, useNavigate } from '@solidjs/router';
import type { Accessor } from 'solid-js';
import { createEffect, createMemo, createSignal } from 'solid-js';
import type { Feed, Folder, SavedPage } from '../api';
import type { LibraryScope, RouteState } from '../state';
import {
  buildLibraryUrl,
  insertSavedPageLocal,
  invalidateSidebar,
  isWide,
  loadScopeFirstPage,
  moveFeedToFolder,
  openArticle,
  openArticleByRoute,
  parseLibraryLocation,
  readerFullscreen,
  refreshSidebar,
  setRouteArticleId,
  startFirstRefreshWait,
} from '../state';
import { useOpmlImport } from './importOpml';

interface FolderDialogState {
  mode: 'create' | 'rename';
  folder: Folder | null;
  moveFeed?: Feed;
  opener?: HTMLElement;
}

export type LibraryController = ReturnType<typeof createLibraryController>;

const scopeKey = (scope: LibraryScope): string => {
  switch (scope.kind) {
    case 'later':
      return 'later';
    case 'all':
      return 'all';
    case 'feed':
      return `feed:${scope.feedId}`;
    case 'folder':
      return `folder:${scope.folderId}`;
  }
};

/** The URL is the source of truth for scope, open article, and the `?unread` filter. */
const useRouteScope = () => {
  const location = useLocation();
  const routeState = createMemo<RouteState | null>(() =>
    parseLibraryLocation(location.pathname, location.search)
  );
  const scope = createMemo<LibraryScope>(
    () => routeState()?.scope ?? { kind: 'later' }
  );
  const articleId = createMemo<string | null>(
    () => routeState()?.articleId ?? null
  );
  const unreadOnly = createMemo<boolean>(
    () => routeState()?.unreadOnly ?? false
  );

  const listShown = createMemo(
    () => articleId() === null || (!readerFullscreen() && isWide())
  );

  return { routeState, scope, articleId, unreadOnly, listShown };
};

/** `LIB-VIEW-1`: the narrow-screen drawer closes on navigation and restores focus on dismiss. */
const useDrawer = () => {
  const [drawerOpen, setOpen] = createSignal(false);
  let toggle: HTMLButtonElement | undefined;

  const dismissDrawer = (): void => {
    setOpen(false);
  };

  const closeDrawer = (): void => {
    dismissDrawer();
    toggle?.focus();
  };

  const navToggle = (element: HTMLButtonElement): void => {
    toggle = element;
  };

  const toggleDrawer = (): void => {
    setOpen((value) => !value);
  };

  return { drawerOpen, dismissDrawer, closeDrawer, navToggle, toggleDrawer };
};

/** `LIB-ADD-*`, `FD-MOVE-1`: the four library dialogs and their open flags. */
const useDialogs = () => {
  const [addLinkDialog, setAddLinkDialog] = createSignal<{
    opener?: HTMLElement;
  }>();
  const [addFeedOpen, setAddFeedOpen] = createSignal(false);
  const [folderDialog, setFolderDialog] =
    createSignal<FolderDialogState | null>(null);

  return {
    addLinkDialog,
    addFeedOpen,
    folderDialog,
    requestAddLink: (opener?: HTMLButtonElement | MouseEvent) =>
      setAddLinkDialog({
        opener: opener instanceof HTMLButtonElement ? opener : undefined,
      }),
    requestAddFeed: () => setAddFeedOpen(true),
    requestNewFolder: (moveFeed: Feed, opener?: HTMLElement) =>
      setFolderDialog({ mode: 'create', folder: null, moveFeed, opener }),
    requestRenameFolder: (folder: Folder, opener?: HTMLElement) =>
      setFolderDialog({ mode: 'rename', folder, opener }),
    closeAddLink: () => setAddLinkDialog(undefined),
    closeAddFeed: () => setAddFeedOpen(false),
    closeFolderDialog: () => setFolderDialog(null),
  };
};

/**
 * `LIB-RELOAD-1`: entering the library or changing scope / `?unread` reloads page 1 and the
 * sidebar summaries. `RD-ARTICLE-1`: scope or article changes drive the open reader; cached rows
 * render instantly. Neither effect re-runs for an unrelated route change.
 */
const useLibraryEffects = (routeState: () => RouteState | null): void => {
  let loadedKey: string | null = null;
  let openedKey: string | null = null;

  // `LIB-FILTER-1`: set before the queued snapshot loads below read it.
  createEffect(
    () => routeState()?.articleId ?? null,
    (articleId) => {
      setRouteArticleId(articleId);
    }
  );

  createEffect(
    () => routeState(),
    (state) => {
      if (state === null) return;

      const key = `${scopeKey(state.scope)}|${state.unreadOnly}`;
      if (key === loadedKey) return;

      loadedKey = key;

      queueMicrotask(() => {
        void refreshSidebar();
        void loadScopeFirstPage(state.scope, state.unreadOnly);
      });
    }
  );

  createEffect(
    () => routeState(),
    (state) => {
      if (state === null) return;

      const key = `${scopeKey(state.scope)}|${state.articleId ?? ''}`;
      if (key === openedKey) return;

      openedKey = key;

      queueMicrotask(() => {
        void openArticleByRoute(state.scope, state.articleId);
      });
    }
  );
};

const leaveMovedFolderArticle = (
  current: LibraryScope,
  unreadOnly: boolean,
  feedId: string,
  targetFolderId: string | null,
  navigate: (url: string) => void
): void => {
  if (current.kind !== 'folder' || current.folderId === targetFolderId) return;

  const open = openArticle();
  if (open === null || open.kind !== 'feed' || open.feedId !== feedId) return;

  navigate(buildLibraryUrl(current, { unreadOnly }));
};

/** Reads the scope after the move settles, so a scope switch during the request wins. */
const moveFeedAndCleanArticle = async (
  feed: Feed,
  targetFolderId: string | null,
  scope: Accessor<LibraryScope>,
  unreadOnly: Accessor<boolean>,
  navigate: (url: string) => void
): Promise<void> => {
  if (!(await moveFeedToFolder(feed, targetFolderId))) return;

  leaveMovedFolderArticle(
    scope(),
    unreadOnly(),
    feed.id,
    targetFolderId,
    navigate
  );
};

/** `SP-ADD-1`, `FD-MOVE-1`: navigation that keeps the sidebar summaries in sync. */
const useArticleActions = (
  scope: Accessor<LibraryScope>,
  unreadOnly: Accessor<boolean>,
  navigate: (url: string) => void
) => {
  const openScope = (target: LibraryScope, articleId?: string): void => {
    navigate(buildLibraryUrl(target, { articleId, unreadOnly: false }));
  };

  const openExistingPage = (page: SavedPage): void =>
    openScope({ kind: 'later' }, page.id);

  const openFeed = (feed: Feed): void =>
    openScope({ kind: 'feed', feedId: feed.id });

  /** `FD-SUB-2`: opens the new feed and waits for its first background refresh. */
  const openSubscribedFeed = (feed: Feed): void => {
    openFeed(feed);
    startFirstRefreshWait(feed.id);
  };

  const handleSavedPage = (page: SavedPage): void => {
    insertSavedPageLocal(page);
    openExistingPage(page);
  };

  const handleMoveFeed = (feed: Feed, folderId: string | null): Promise<void> =>
    moveFeedAndCleanArticle(feed, folderId, scope, unreadOnly, navigate);

  return {
    openExistingPage,
    openFeed,
    openSubscribedFeed,
    handleSavedPage,
    handleMoveFeed,
  };
};

export const createLibraryController = () => {
  const navigate = useNavigate();
  const route = useRouteScope();
  const drawer = useDrawer();
  const dialogs = useDialogs();
  const opml = useOpmlImport();
  const onNavigate = (url: string): void => {
    drawer.dismissDrawer();
    navigate(url);
  };
  const articles = useArticleActions(route.scope, route.unreadOnly, onNavigate);

  useLibraryEffects(route.routeState);

  const handleFolderSaved = (folder?: Folder, moveFeed?: Feed): void => {
    void invalidateSidebar();
    if (folder && moveFeed) void articles.handleMoveFeed(moveFeed, folder.id);
  };

  return {
    ...route,
    ...drawer,
    ...dialogs,
    ...articles,
    onNavigate,
    requestImportOpml: opml.openPicker,
    opmlInput: opml.inputRef,
    handleOpmlChange: opml.onChange,
    handleFolderSaved,
  };
};
