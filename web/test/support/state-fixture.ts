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
type I18nModule = typeof import('../../src/i18n');
export type UiModule = typeof import('../../src/ui');
type SolidModule = typeof import('solid-js');

export interface SidebarSnapshotOptions {
  feeds?: Array<Feed>;
  folders?: Array<Folder>;
  counts?: Array<FeedUnreadCount>;
  saved?: number;
}

interface LoadedLibraryOptions {
  scope: Parameters<StateModule['loadScopeFirstPage']>[0];
  items: Array<SavedPage | FeedItem>;
  unreadOnly?: boolean;
  feeds?: Array<Feed>;
  counts?: Array<FeedUnreadCount>;
  saved?: number;
}

export const makeSettings = (overrides: Partial<Settings> = {}): Settings => ({
  retention: 100,
  ...overrides,
});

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

const loadFreshModules = async () => {
  vi.resetModules();
  const api = await loadApi();
  resetApiMocks(api);
  const solid: SolidModule = await import('solid-js');
  const i18n: I18nModule = await import('../../src/i18n');
  const ui = await import('../../src/ui');
  const state = await import('../../src/state');

  return { api, solid, i18n, ui, state };
};

type SidebarApi = Pick<
  Awaited<ReturnType<typeof loadApi>>,
  'feedsApi' | 'foldersApi' | 'savedPagesApi'
>;

export const mockSidebar = (
  api: SidebarApi,
  saved = 0,
  boundary = uuid(2)
): void => {
  vi.mocked(api.feedsApi.list).mockResolvedValue([]);
  vi.mocked(api.foldersApi.list).mockResolvedValue([]);
  vi.mocked(api.feedsApi.unreadCounts).mockResolvedValue({
    items: [],
    boundary,
  });
  vi.mocked(api.savedPagesApi.unreadCount).mockResolvedValue({
    count: saved,
    boundary,
  });
};

export const queueSidebar = (
  api: SidebarApi,
  boundary: string,
  options: SidebarSnapshotOptions = {}
): void => {
  vi.mocked(api.feedsApi.list).mockResolvedValueOnce(options.feeds ?? []);
  vi.mocked(api.foldersApi.list).mockResolvedValueOnce(options.folders ?? []);
  vi.mocked(api.feedsApi.unreadCounts).mockResolvedValueOnce({
    items: options.counts ?? [],
    boundary,
  });
  vi.mocked(api.savedPagesApi.unreadCount).mockResolvedValueOnce({
    count: options.saved ?? 0,
    boundary,
  });
};

const createLibraryMount = (state: () => StateModule) => {
  let releaseMount: (() => void) | undefined;

  return {
    mountLibrary(): void {
      releaseMount = state().trackLibraryMount();
    },
    unmountLibrary(): void {
      releaseMount?.();
      releaseMount = undefined;
    },
  };
};

export const createStateTestContext = () => {
  let modules: Awaited<ReturnType<typeof loadFreshModules>>;

  const fresh = async (): Promise<void> => {
    modules = await loadFreshModules();
  };

  const reset = async (): Promise<void> => {
    localStorage.clear();
    await fresh();
  };

  const queueContextSidebar = (options?: SidebarSnapshotOptions): void => {
    queueSidebar(modules.api, DEFAULT_BOUNDARY, options);
  };

  const queueLoadedLibrary = async (
    options: LoadedLibraryOptions
  ): Promise<void> => {
    const { api, state, solid } = modules;
    if (options.feeds !== undefined) {
      queueContextSidebar(options);
      await state.refreshSidebar();
      solid.flush();
    }

    const { items, scope } = options;
    queueLibrary(api, scope, items);

    await loadWindowedScope(state, scope, options.unreadOnly ?? false);
    solid.flush();
  };

  return {
    get state() {
      return modules.state;
    },
    get solid() {
      return modules.solid;
    },
    get i18n() {
      return modules.i18n;
    },
    get ui() {
      return modules.ui;
    },
    get api() {
      return modules.api;
    },
    fresh,
    reset,
    ...createLibraryMount(() => modules.state),
    queueSidebar: queueContextSidebar,
    queueLoadedLibrary,
  };
};
