// Call installHarnessLifecycle() once per suite. Inside tests, configure
// vi.mocked(harness.api.<api>.<method>) before mountApp(path), which returns
// { container, history }. settle(times?) flushes async work; modules exposes
// the matching app modules. notifyUnauthorized() delivers the client's 401 event.
import { afterEach, beforeEach, vi } from 'vitest';
import { loadApi, mockApiObjects, resetApiMocks } from './api-mock';

const { subscribeUnauthorized } = vi.hoisted(() => ({
  subscribeUnauthorized: vi.fn<typeof import('../../src/api').onUnauthorized>(),
}));

vi.mock(import('../../src/api/client'), async (importOriginal) => ({
  ...mockApiObjects(await importOriginal()),
  onUnauthorized: subscribeUnauthorized,
}));

const configureApiDefaults = (
  api: Awaited<ReturnType<typeof loadApi>>
): void => {
  const boundary = '019363b8-0000-7000-8000-000000000000';
  const {
    authApi,
    savedPagesApi,
    foldersApi,
    feedsApi,
    feedItemsApi,
    settingsApi,
    kindleApi,
  } = api;

  vi.mocked(authApi.getSession).mockResolvedValue({ authenticated: true });
  vi.mocked(feedsApi.list).mockResolvedValue([]);
  vi.mocked(foldersApi.list).mockResolvedValue([]);
  vi.mocked(feedsApi.unreadCounts).mockResolvedValue({ items: [], boundary });
  vi.mocked(savedPagesApi.unreadCount).mockResolvedValue({
    count: 0,
    boundary,
  });
  vi.mocked(savedPagesApi.order).mockResolvedValue({ ids: [], boundary });
  vi.mocked(feedItemsApi.order).mockResolvedValue({ groups: [], boundary });
  vi.mocked(feedsApi.itemsOrder).mockResolvedValue({ groups: [], boundary });
  vi.mocked(foldersApi.itemsOrder).mockResolvedValue({ groups: [], boundary });
  vi.mocked(savedPagesApi.byIds).mockResolvedValue({ items: [] });
  vi.mocked(feedItemsApi.byIds).mockResolvedValue({ items: [] });
  vi.mocked(savedPagesApi.getById).mockResolvedValue(null);
  vi.mocked(feedItemsApi.getById).mockResolvedValue(null);
  vi.mocked(settingsApi.get).mockResolvedValue({ retention: 100 });
  vi.mocked(kindleApi.listSends).mockResolvedValue({
    running: false,
    items: [],
  });
};

const load = async () => {
  vi.resetModules();
  const api = await loadApi();
  resetApiMocks(api);
  configureApiDefaults(api);
  subscribeUnauthorized.mockReset().mockReturnValue(() => undefined);

  return {
    api,
    solid: await import('solid-js'),
    web: await import('@solidjs/web'),
    router: await import('@solidjs/router'),
    state: await import('../../src/state'),
    i18n: await import('../../src/i18n'),
    ui: await import('../../src/ui'),
    routes: await import('../../src/routes'),
    app: await import('../../src/App'),
  };
};

class AppHarness {
  modules!: Awaited<ReturnType<typeof load>>;
  private readonly disposers: Array<() => void> = [];
  constructor(private readonly settleTimes: number) {}

  get api() {
    return this.modules.api;
  }

  notifyUnauthorized = (): void => {
    const [registration] = subscribeUnauthorized.mock.calls;
    if (!registration) throw new Error('Missing unauthorized listener');

    registration[0]();
  };

  settle = async (times = this.settleTimes): Promise<void> => {
    for (let i = 0; i < times; i += 1) {
      await new Promise((resolve) => setTimeout(resolve, 0));
      this.modules.solid.flush();
    }
  };

  click = (element: HTMLElement): void => {
    element.click();
    this.modules.solid.flush();
  };

  mountApp = (path: string) => {
    const h = this.modules;
    const history = h.router.memoryHistory(path);
    const router = h.routes.createAppRouter(history);
    const container = document.createElement('div');
    document.body.append(container);
    this.disposers.push(
      h.web.render(
        () => h.solid.createComponent(h.app.App, { router }),
        container
      )
    );
    h.solid.flush();
    return { container, history };
  };

  installHarnessLifecycle = () => {
    beforeEach(async () => {
      vi.spyOn(window, 'scrollTo').mockImplementation(() => {});
      localStorage.clear();
      this.modules = await load();
      this.modules.i18n.setLocale('zh-CN');
    });
    afterEach(() => {
      for (const dispose of this.disposers.splice(0)) dispose();
      this.modules?.ui.dismissToast();
      document.body.innerHTML = '';
      vi.restoreAllMocks();
    });
  };
}

export const createAppHarness = ({ settleTimes = 3 } = {}) =>
  new AppHarness(settleTimes);
