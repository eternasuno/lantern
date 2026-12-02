import { describe, expect, it, vi } from 'vitest';
import { createAppHarness } from './support/app-harness';
import { feedOrder, uuid } from './support/state-fixture';

const harness = createAppHarness({ settleTimes: 1 });
const { settle, mountApp: mount } = harness;
harness.installHarnessLifecycle();
const mountApp = async (path: string) => {
  const result = mount(path);
  await settle(4);
  return result;
};

const must = <T extends Element>(root: ParentNode, selector: string): T => {
  const found = root.querySelector<T>(selector);
  if (!found) throw new Error(`missing ${selector}`);
  return found;
};

const typeInto = (root: ParentNode, selector: string, value: string): void => {
  const input = must<HTMLInputElement>(root, selector);
  input.value = value;
  input.dispatchEvent(new Event('input', { bubbles: true }));
  harness.modules.solid.flush();
};

const submitForm = (root: ParentNode): void => {
  const form = must<HTMLFormElement>(root, 'form');
  form.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
  harness.modules.solid.flush();
};

const submitLogin = async (root: ParentNode, password?: string) => {
  if (password !== undefined)
    typeInto(root, 'input[type="password"]', password);
  submitForm(root);
  await settle(4);
};

describe('app entry', () => {
  it('renders the login route into the #app root', async () => {
    vi.mocked(harness.api.authApi.getSession).mockResolvedValue({
      authenticated: false,
    });
    window.history.replaceState({}, '', '/login');

    const root = document.createElement('div');
    root.id = 'app';
    document.body.append(root);

    await import('../src/main');
    await settle(4);

    expect(root.textContent).toContain('Lantern');
    expect(root.textContent).toContain('登录');
    expect(root.querySelector('input[type="password"]')).not.toBeNull();

    root.remove();
  });

  it('redirects the root route and unknown routes to /all', async () => {
    expect((await mountApp('/')).history.get()).toBe('/all');
    expect((await mountApp('/does-not-exist')).history.get()).toBe('/all');
  });

  it('shows only a skeleton on /login until the session check resolves', async () => {
    const session =
      Promise.withResolvers<
        Awaited<ReturnType<typeof harness.api.authApi.getSession>>
      >();
    vi.mocked(harness.api.authApi.getSession).mockReturnValue(session.promise);

    const { container } = mount('/login');
    await settle(2);
    expect(container.querySelector('input[type="password"]')).toBeNull();
    expect(
      container.querySelector(
        '[role="status"][aria-label="正在确认登录状态…"] .skeleton'
      )
    ).not.toBeNull();
    expect(container.textContent).not.toContain('正在确认登录状态');

    session.resolve({ authenticated: false });
    await settle(4);
    expect(container.querySelector('input[type="password"]')).not.toBeNull();
  });
});

describe('service worker registration', () => {
  it('catches service worker registration failures quietly in production', async () => {
    const env = import.meta.env as { PROD: boolean };
    const previousProd = env.PROD;
    const swDesc = Object.getOwnPropertyDescriptor(navigator, 'serviceWorker');
    const register = vi.fn().mockRejectedValue(new Error('sw rejected'));
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => undefined);
    const unhandled = vi.fn();
    window.addEventListener('unhandledrejection', unhandled);
    env.PROD = true;
    Object.defineProperty(navigator, 'serviceWorker', {
      configurable: true,
      value: { register },
    });
    try {
      vi.resetModules();
      await import('../src/main');
      window.dispatchEvent(new Event('load'));
      await settle(2);
      expect(register).toHaveBeenCalledExactlyOnceWith('/sw.js');
      expect(warn).toHaveBeenCalledOnce();
      expect(unhandled).not.toHaveBeenCalled();
    } finally {
      window.removeEventListener('unhandledrejection', unhandled);
      env.PROD = previousProd;
      if (swDesc) Object.defineProperty(navigator, 'serviceWorker', swDesc);
      else delete (navigator as { serviceWorker?: unknown }).serviceWorker;
    }
  });
});

describe('session guard redirect', () => {
  it('returns to /login when a request reports an expired session', async () => {
    const { ApiError, feedItemsApi } = harness.api;
    vi.mocked(feedItemsApi.setRead).mockImplementation(async () => {
      harness.notifyUnauthorized();
      throw new ApiError('Unauthorized', 401);
    });

    const { history } = await mountApp('/all?all');

    await harness.modules.state.toggleArticleRead('item-1', true);
    await settle(4);

    expect(feedItemsApi.setRead).toHaveBeenCalledExactlyOnceWith(
      'item-1',
      true
    );
    expect(history.get()).toBe('/login?next=%2Fall%3Fall');
  });
});

/** The first attempt fails with `InvalidCredentials`, the second one succeeds. */
const respondFailedThenSignedIn = (): void => {
  const { ApiError, authApi } = harness.api;
  let signedIn = false;
  vi.mocked(authApi.getSession).mockImplementation(async () => ({
    authenticated: signedIn,
  }));
  vi.mocked(authApi.login)
    .mockRejectedValueOnce(new ApiError('InvalidCredentials', 401))
    .mockImplementation(async () => {
      signedIn = true;
    });
};

const panel = (root: ParentNode, name: string): HTMLElement =>
  must<HTMLElement>(root, `[data-panel="${name}"]`);

describe('session guard sign in', () => {
  it('keeps quick-save fragment draft in memory across failed login and returns to /save', async () => {
    respondFailedThenSignedIn();
    const { container, history } = await mountApp(
      '/save#url=https%3A%2F%2Fexample.com%2Fpost%3Fa%3D1%26b%3D2'
    );
    expect(history.get()).toBe('/login?next=%2Fsave');

    await submitLogin(container, 'wrong-password');
    expect(container.textContent).toContain('密码不正确');
    expect(history.get()).toBe('/login?next=%2Fsave');

    await submitLogin(container);
    expect(history.get()).toBe('/save');
    expect(container.textContent).toContain('保存到稍后阅读');
    expect(must<HTMLInputElement>(container, 'input[type="url"]').value).toBe(
      'https://example.com/post?a=1&b=2'
    );
  });
});
describe('session guard login errors', () => {
  it('reports a rate-limited login inline', async () => {
    const { ApiError, authApi } = harness.api;
    vi.mocked(authApi.getSession).mockResolvedValue({ authenticated: false });
    vi.mocked(authApi.login).mockRejectedValue(
      new ApiError('TooManyRequests', 429)
    );

    const { container, history } = await mountApp('/login');
    await submitLogin(container, 'secret');

    expect(container.textContent).toContain('请求过于频繁，请稍后重试');
    expect(history.get()).toBe('/login');
  });

  it('requires a password before submitting', async () => {
    vi.mocked(harness.api.authApi.getSession).mockResolvedValue({
      authenticated: false,
    });

    const { container } = await mountApp('/login');
    await submitLogin(container);

    expect(container.textContent).toContain('请输入密码。');
    expect(harness.api.authApi.login).not.toHaveBeenCalled();
  });
});

describe('library layout', () => {
  it('renders the responsive three-panel layout and loads the route scope', async () => {
    const { container } = await mountApp('/all/item-1');

    for (const name of ['sidebar', 'list', 'reader']) panel(container, name);
    expect(
      must(container, '[aria-label="切换导航"]').closest('[data-panel="list"]')
    ).not.toBeNull();

    const { feedItemsApi, feedsApi, foldersApi } = harness.api;
    // A malformed article ID is never sent as `keep`, so the list still loads.
    expect(feedItemsApi.order).toHaveBeenCalledExactlyOnceWith({
      unread: true,
    });
    expect(feedItemsApi.getById).toHaveBeenCalledWith('item-1');
    expect(feedsApi.list).toHaveBeenCalledWith();
    expect(foldersApi.list).toHaveBeenCalledWith();
  });
});

describe('library panels', () => {
  it('moves focus out of a panel that the route change hid', async () => {
    const { container, history } = await mountApp('/all');
    const listPanel = panel(container, 'list');
    const readerPanel = panel(container, 'reader');
    listPanel.focus();
    listPanel.style.display = 'none';
    expect(document.activeElement).toBe(listPanel);

    history.set({ value: '/all/item-1' });
    await settle(4);
    expect(document.activeElement).toBe(readerPanel);
    expect(listPanel.style.display).toBe('none');
  });
});

describe('library reload', () => {
  it('does not reload the list when only the open article changes', async () => {
    const { history } = await mountApp('/all');
    const order = vi.mocked(harness.api.feedItemsApi.order);
    const before = order.mock.calls.length;
    history.set({ value: '/all/item-1' });
    await settle(4);
    expect(order).toHaveBeenCalledTimes(before);
  });

  it('keeps the library shell mounted when switching scope', async () => {
    const { container, history } = await mountApp('/all');
    const shell = must<HTMLElement>(container, 'aside');
    for (const path of ['/later', '/feed/feed-1', '/folder/folder-1', '/all']) {
      history.set({ value: path });
      await settle(4);
      expect(shell.isConnected).toBe(true);
    }
  });

  it('does not fetch content when the list has no measurable layout', async () => {
    const item = {
      id: uuid(1),
      feedId: uuid(100),
      url: 'https://example.com/item-1',
      title: 'Item 1',
      description: 'Summary',
      content: '<p>Body</p>',
      read: false,
    };
    const items = [
      item,
      ...Array.from({ length: 30 }, (_, index) => ({
        ...item,
        id: uuid(index + 2),
      })),
    ];
    const { feedItemsApi } = harness.api;
    vi.mocked(feedItemsApi.order).mockResolvedValue(feedOrder(items));
    vi.mocked(feedItemsApi.byIds).mockResolvedValue({ items });
    await mountApp('/all');
    expect(feedItemsApi.order).toHaveBeenCalledOnce();
    expect(feedItemsApi.byIds).not.toHaveBeenCalled();
  });
});
