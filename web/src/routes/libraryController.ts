import { useLocation, useNavigate } from '@solidjs/router';
import type { Accessor } from 'solid-js';
import { createEffect, createMemo, createSignal } from 'solid-js';
import type { Feed, Folder, SavedPage } from '../api';
import type { RenameTarget } from '../components';
import { t } from '../i18n';
import type { LibraryScope, RouteState } from '../state';
import {
  buildLibraryUrl,
  displayMode,
  expandFolder,
  feeds,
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
  scopeBasePath,
  setRouteArticleId,
  startFirstRefreshWait,
} from '../state';
import { importBookmarks } from '../state/saved-page-import';
import { showToast } from '../ui';
import { useOpmlImport } from './importOpml';
import { historyStep } from './libraryHistory';

type FolderDialogState = { opener?: HTMLElement } & (
  | { mode: 'create'; moveFeed: Feed }
  | { mode: 'rename'; folder: Folder }
);

export type LibraryController = ReturnType<typeof createLibraryController>;

/** The URL is the source of truth for scope, open article, and the `?all` filter flag. */
const useRouteScope = (location: ReturnType<typeof useLocation>) => {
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

/** `LIB-ADD-*`, `FD-MOVE-1`: the library dialogs and their open flags. */
const useDialogs = () => {
  const [addLinkDialog, setAddLinkDialog] = createSignal<{
    opener?: HTMLElement;
  }>();
  const [addFeedOpen, setAddFeedOpen] = createSignal(false);
  const [folderDialog, setFolderDialog] =
    createSignal<FolderDialogState | null>(null);
  const [renameDialog, setRenameDialog] = createSignal<{
    target: RenameTarget;
    opener?: HTMLElement;
  } | null>(null);
  const requestRename = (target: RenameTarget, opener?: HTMLElement) =>
    setRenameDialog({ target, opener });

  return {
    addLinkDialog,
    addFeedOpen,
    folderDialog,
    renameDialog,
    requestRename,
    requestRenameFeed: ({ id, title }: Feed, opener?: HTMLElement) =>
      requestRename({ kind: 'feed', id, title }, opener),
    closeRename: () => setRenameDialog(null),
    requestAddLink: (opener?: HTMLButtonElement | MouseEvent) =>
      setAddLinkDialog({
        opener: opener instanceof HTMLButtonElement ? opener : undefined,
      }),
    requestAddFeed: () => setAddFeedOpen(true),
    requestNewFolder: (moveFeed: Feed, opener?: HTMLElement) =>
      setFolderDialog({ mode: 'create', moveFeed, opener }),
    requestRenameFolder: (folder: Folder, opener?: HTMLElement) =>
      setFolderDialog({ mode: 'rename', folder, opener }),
    closeAddLink: () => setAddLinkDialog(undefined),
    closeAddFeed: () => setAddFeedOpen(false),
    closeFolderDialog: () => setFolderDialog(null),
  };
};

/**
 * `LIB-RELOAD-1`: entering the library or changing scope / `?all` reloads page 1 and the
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

      const key = `${scopeBasePath(state.scope)}|${state.unreadOnly}`;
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

      const key = `${scopeBasePath(state.scope)}|${state.articleId ?? ''}`;
      if (key === openedKey) return;

      openedKey = key;

      queueMicrotask(() => {
        void openArticleByRoute(state.scope, state.articleId);
      });
    }
  );
};

/** `SP-ADD-1`, `FD-MOVE-1`: list updates and navigation that keep the sidebar summaries in sync. */
const useArticleActions = (
  scope: Accessor<LibraryScope>,
  unreadOnly: Accessor<boolean>,
  navigate: (url: string) => void
) => {
  const openFeed = (feed: Feed): void => {
    if (feed.folderId != null) expandFolder(feed.folderId);
    navigate(
      buildLibraryUrl({ kind: 'feed', feedId: feed.id }, { unreadOnly: false })
    );
  };

  /** `FD-SUB-2`: opens the new feed and waits for its first background refresh. */
  const openSubscribedFeed = (feed: Feed): void => {
    openFeed(feed);
    startFirstRefreshWait(feed.id);
  };

  const handleSavedPage = (page: SavedPage): void => {
    insertSavedPageLocal(page);
    void invalidateSidebar();
  };

  const handleMoveFeed = async (
    feed: Feed,
    folderId: string | null
  ): Promise<void> => {
    if (!(await moveFeedToFolder(feed, folderId))) return;

    const current = scope();
    if (current.kind !== 'folder') return;
    const moved = feeds().find((entry) => entry.id === feed.id);
    if (current.folderId === moved?.folderId) return;

    const open = openArticle();
    if (open === null || open.kind !== 'feed' || open.feedId !== feed.id)
      return;

    navigate(buildLibraryUrl(current, { unreadOnly: unreadOnly() }));
  };

  return {
    openFeed,
    openSubscribedFeed,
    handleSavedPage,
    handleMoveFeed,
  };
};

const useLibraryNavigate = (
  location: ReturnType<typeof useLocation>,
  routeState: Accessor<RouteState | null>,
  dismissDrawer: () => void
) => {
  const navigate = useNavigate();
  let framed = false;

  createEffect(
    () => ({ articleId: routeState()?.articleId, mode: displayMode() }),
    ({ articleId, mode }) => {
      if (articleId == null) framed = false;
      else if (mode === 'embedded') framed = true;
    },
    { name: 'libraryEmbeddedHistory' }
  );

  return (url: string): void => {
    dismissDrawer();
    const { pathname, search } = new URL(url, window.location.origin);
    const step = historyStep(
      routeState(),
      parseLibraryLocation(pathname, search),
      location.state,
      location.pathname + location.search,
      framed
    );
    switch (step.kind) {
      case 'replace':
        navigate(url, { replace: true, state: step.state });
        break;
      case 'back':
        navigate(-1);
        break;
      case 'push':
        if (step.state) navigate(url, { state: step.state });
        else navigate(url);
        break;
    }
  };
};

function handleBookmarksChange(input: HTMLInputElement): void {
  const file = input.files?.[0];
  input.value = '';
  if (!file) return;

  showToast(t('later.bookmarksImportToast'), 'info');
  void importBookmarks(file);
}

export const createLibraryController = () => {
  const location = useLocation();
  const route = useRouteScope(location);
  const drawer = useDrawer();
  const dialogs = useDialogs();
  const opml = useOpmlImport();
  let bookmarksInput: HTMLInputElement | undefined;
  const onNavigate = useLibraryNavigate(
    location,
    route.routeState,
    drawer.dismissDrawer
  );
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
    bookmarksInput: (element: HTMLInputElement) => {
      bookmarksInput = element;
    },
    requestImportBookmarks: () => bookmarksInput?.click(),
    handleBookmarksChange,
    handleFolderSaved,
  };
};
