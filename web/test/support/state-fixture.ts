import { createEffect, createRoot, flush } from 'solid-js';
import { vi } from 'vitest';
import type {
  Feed,
  FeedItem,
  FeedUnreadCount,
  Folder,
  SavedPage,
  Settings,
} from '../../src/api';
import { loadApi, resetApiMocks } from './api-mock';

export type StateModule = typeof import('../../src/state');
export type I18nModule = typeof import('../../src/i18n');
export type UiModule = typeof import('../../src/ui');
export type SolidModule = typeof import('solid-js');

export interface SidebarSnapshotOptions {
  feeds?: Array<Feed>;
  folders?: Array<Folder>;
  counts?: Array<FeedUnreadCount>;
  saved?: number;
}

export interface LoadedLibraryOptions {
  scope: Parameters<StateModule['loadScopeFirstPage']>[0];
  items: Array<SavedPage | FeedItem>;
  unreadOnly?: boolean;
  feeds?: Array<Feed>;
  counts?: Array<FeedUnreadCount>;
  saved?: number;
}

export const makeKindleSettings = (
  overrides: Partial<Settings> = {}
): Settings => ({
  retention: 100,
  smtp: {
    senderEmail: 'sender@example.com',
    host: 'smtp.example.com',
    port: 587,
    security: 'starttls',
    user: 'smtp-user',
    passwordConfigured: true,
  },
  kindle: {
    kindleEmail: 'kindle@example.com',
    language: 'zh',
    schedule: { hour: 8, minute: 0, timezone: 'Asia/Shanghai' },
    nextSendAt: '2026-11-20T00:00:00Z',
  },
  ...overrides,
});

export const makeFeed = (overrides: Partial<Feed> & { id: string }): Feed => ({
  url: `https://example.com/${overrides.id}/feed.xml`,
  title: `Feed ${overrides.id}`,
  folderId: null,
  failureCount: 0,
  readerMode: 'default',
  order: 'newest',
  ...overrides,
});

export const makeFolder = (id: string, name = `Folder ${id}`): Folder => ({
  id,
  name,
});

export const makePage = (
  overrides: Partial<SavedPage> & { id: string }
): SavedPage => ({
  url: `https://example.com/${overrides.id}`,
  title: `Page ${overrides.id}`,
  content: '<p>content</p>',
  read: false,
  ...overrides,
});

export const makeItem = (
  overrides: Partial<FeedItem> & { id: string; feedId: string }
): FeedItem => ({
  url: `https://example.com/${overrides.id}`,
  title: `Item ${overrides.id}`,
  description: '<p>summary</p>',
  content: '<p>content</p>',
  read: false,
  ...overrides,
});

export const uuid = (n: number): string =>
  `019363b8-0000-7000-8000-${n.toString(16).padStart(12, '0')}`;

const DEFAULT_BOUNDARY = '019363b8-0000-7000-8000-000000000000';

export const savedOrder = (
  items: ReadonlyArray<SavedPage>,
  boundary = DEFAULT_BOUNDARY
) => ({ ids: items.map(({ id }) => id), boundary });

export const feedOrder = (
  items: ReadonlyArray<FeedItem | SavedPage>,
  boundary = DEFAULT_BOUNDARY
) => {
  const idsByFeed = new Map<string, Array<string>>();
  for (const item of items) {
    if (!('feedId' in item)) throw new Error('Expected a feed item');
    const ids = idsByFeed.get(item.feedId) ?? [];
    ids.push(item.id);
    idsByFeed.set(item.feedId, ids);
  }
  return {
    groups: Array.from(idsByFeed, ([feedId, ids]) => ({ feedId, ids })),
    boundary,
  };
};

const queueLibrary = (
  api: Awaited<ReturnType<typeof loadApi>>,
  scope: LoadedLibraryOptions['scope'],
  items: LoadedLibraryOptions['items']
): void => {
  if (scope.kind === 'later') {
    const pages = items.filter(
      (item): item is SavedPage => !('feedId' in item)
    );
    if (pages.length !== items.length) throw new Error('Expected saved pages');

    vi.mocked(api.savedPagesApi.order).mockResolvedValueOnce(savedOrder(pages));
    vi.mocked(api.savedPagesApi.byIds).mockResolvedValueOnce({ items: pages });
  } else {
    const snapshot = feedOrder(items);
    switch (scope.kind) {
      case 'all':
        vi.mocked(api.feedItemsApi.order).mockResolvedValueOnce(snapshot);
        break;
      case 'feed':
        vi.mocked(api.feedsApi.itemsOrder).mockResolvedValueOnce(snapshot);
        break;
      case 'folder':
        vi.mocked(api.foldersApi.itemsOrder).mockResolvedValueOnce(snapshot);
        break;
    }
    const feedItems = items.filter((item) => 'feedId' in item);
    vi.mocked(api.feedItemsApi.byIds).mockResolvedValueOnce({
      items: feedItems,
    });
  }
};

const createSidebarHelpers = (
  getModules: () => {
    api: Awaited<ReturnType<typeof loadApi>>;
    state: StateModule;
    solid: SolidModule;
  }
) => {
  const queueSidebar = (options: SidebarSnapshotOptions = {}): void => {
    const { api } = getModules();
    vi.mocked(api.feedsApi.list).mockResolvedValueOnce(options.feeds ?? []);
    vi.mocked(api.foldersApi.list).mockResolvedValueOnce(options.folders ?? []);
    vi.mocked(api.feedsApi.unreadCounts).mockResolvedValueOnce({
      items: options.counts ?? [],
      boundary: DEFAULT_BOUNDARY,
    });
    vi.mocked(api.savedPagesApi.unreadCount).mockResolvedValueOnce({
      count: options.saved ?? 0,
      boundary: DEFAULT_BOUNDARY,
    });
  };

  const queueLoadedLibrary = async (
    options: LoadedLibraryOptions
  ): Promise<void> => {
    const { api, state, solid } = getModules();
    if (options.feeds !== undefined) {
      queueSidebar(options);
      await state.refreshSidebar();
      solid.flush();
    }

    const { items, scope } = options;
    queueLibrary(api, scope, items);

    await loadWindowedScope(state, scope, options.unreadOnly ?? false);
    solid.flush();
  };

  return { queueSidebar, queueLoadedLibrary };
};

export const requireArticle = (state: StateModule, id: string) => {
  const article = state.articleById(id);
  if (article === null) throw new Error(`Missing cached article ${id}`);

  return article;
};

/** Simulates a mounted viewport requesting content after each snapshot is accepted. */
export const mountTestWindow = (state: StateModule): (() => void) =>
  createRoot((dispose) => {
    let mounted = true;
    createEffect(
      () => state.rowIds().length,
      (length) => {
        if (length === 0) return;

        queueMicrotask(() => {
          if (!mounted) return;

          state.setVisibleRange({ first: 0, last: length - 1 });
          state.requestWindow({ start: 0, end: length - 1 });
        });
      }
    );
    flush();
    return () => {
      mounted = false;
      dispose();
    };
  });

export const mountLibraryViewport = (state: StateModule): (() => void) => {
  const release = state.trackLibraryMount();
  const unmount = mountTestWindow(state);
  return () => {
    unmount();
    release();
  };
};

export const waitForWindow = async (state: StateModule): Promise<void> => {
  await vi.waitFor(() => {
    flush();
    const error = state.windowError();
    if (error !== null) throw new Error(error);

    for (const id of state.rowIds()) requireArticle(state, id);
  });
};

export const loadWindowedScope = async (
  state: StateModule,
  scope: Parameters<StateModule['loadScopeFirstPage']>[0],
  unreadOnly: boolean
): Promise<void> => {
  await state.loadScopeFirstPage(scope, unreadOnly);
  const ids = state.rowIds();
  if (ids.length === 0) return;

  state.setVisibleRange({ first: 0, last: ids.length - 1 });
  state.requestWindow({ start: 0, end: ids.length - 1 });
  await waitForWindow(state);
};

export const createStateTestContext = () => {
  let api!: Awaited<ReturnType<typeof loadApi>>;
  let state!: StateModule;
  let solid!: SolidModule;
  let i18n!: I18nModule;
  let ui!: UiModule;

  const fresh = async (): Promise<void> => {
    vi.resetModules();
    api = await loadApi();
    resetApiMocks(api);
    solid = await import('solid-js');
    i18n = await import('../../src/i18n');
    ui = await import('../../src/ui');
    state = await import('../../src/state');
  };

  const reset = async (): Promise<void> => {
    localStorage.clear();
    await fresh();
  };

  const sidebar = createSidebarHelpers(() => ({ api, state, solid }));

  return {
    get state() {
      return state;
    },
    get solid() {
      return solid;
    },
    get i18n() {
      return i18n;
    },
    get ui() {
      return ui;
    },
    get api() {
      return api;
    },
    fresh,
    reset,
    ...sidebar,
  };
};
