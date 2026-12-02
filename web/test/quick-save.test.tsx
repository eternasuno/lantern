import { describe, expect, it, vi } from 'vitest';
import { createAppHarness } from './support/app-harness';

const SAVE_PATH = '/save#url=https%3A%2F%2Fexample.com%2Fpost';
const harness = createAppHarness({ settleTimes: 4 });
const { settle, mountApp } = harness;
harness.installHarnessLifecycle();

const setField = (root: ParentNode, selector: string, value: string): void => {
  const el = root.querySelector<HTMLInputElement>(selector);
  if (el === null) throw new Error(`missing ${selector}`);
  el.value = value;
  el.dispatchEvent(new Event('input', { bubbles: true }));
  harness.modules.solid.flush();
};

const submitForm = (root: ParentNode): void => {
  const form = root.querySelector<HTMLFormElement>('form');
  if (form === null) throw new Error('missing form');
  form.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
  harness.modules.solid.flush();
};

const savedPage = () => ({
  id: 'page-1',
  url: 'https://example.com/post',
  title: 'Post',
  content: 'Body',
  read: false,
});

describe('settings bookmarklet', () => {
  it('uses #url= fragment instead of ?url= query parameter', async () => {
    vi.mocked(harness.api.settingsApi.get).mockResolvedValue({ retention: 50 });
    const { container } = mountApp('/settings');
    await settle();
    const link = container.querySelector<HTMLAnchorElement>(
      'section[aria-label="文章与订阅"] a[draggable="true"]'
    );
    expect(link?.href).toContain('/save#url=');
    expect(link?.href).not.toContain('/save?url=');
  });
});

describe('legacy ?url= quick-save links', () => {
  it('consumes ?url= into memory, strips it from the address bar, and posts on confirm', async () => {
    const { create } = harness.api.savedPagesApi;
    vi.mocked(create).mockResolvedValue(savedPage());

    const { container, history } = mountApp(
      '/save?url=https%3A%2F%2Fexample.com%2Fpost'
    );
    await settle();

    expect(history.get()).toBe('/save');
    expect(
      container.querySelector<HTMLInputElement>('input[type="url"]')?.value
    ).toBe('https://example.com/post');
    expect(create).not.toHaveBeenCalled();

    submitForm(container);
    await settle();
    expect(create).toHaveBeenCalledExactlyOnceWith('https://example.com/post');
    expect(history.get()).toBe('/later/page-1');
  });
});

describe('legacy ?url= login redirect', () => {
  it('strips legacy ?url= before redirecting unauthenticated visitors to /login', async () => {
    vi.mocked(harness.api.authApi.getSession).mockResolvedValue({
      authenticated: false,
    });

    const { history } = mountApp(
      '/save?url=https%3A%2F%2Fexample.com%2Flegacy%3Ftoken%3D1'
    );
    await settle();

    expect(history.get()).toBe('/login?next=%2Fsave');
  });
});

describe('QuickSavePage 401 expiry recovery', () => {
  it('keeps edited draft in memory across 401 -> /login -> /save without leaking URL in ?next', async () => {
    const { ApiError, authApi, savedPagesApi } = harness.api;
    vi.mocked(authApi.login).mockImplementation(async () => {
      vi.mocked(authApi.getSession).mockResolvedValue({ authenticated: true });
    });
    vi.mocked(savedPagesApi.create).mockImplementation(async () => {
      vi.mocked(authApi.getSession).mockResolvedValue({ authenticated: false });
      harness.notifyUnauthorized();
      throw new ApiError('Unauthorized', 401);
    });

    const { container, history } = mountApp(
      '/save#url=https%3A%2F%2Fexample.com%2Fsecret%3Ftoken%3Dabc'
    );
    await settle();
    expect(history.get()).toBe('/save');

    setField(
      container,
      'input[type="url"]',
      'https://example.com/edited?token=xyz'
    );
    submitForm(container);
    await settle();
    expect(history.get()).toBe('/login?next=%2Fsave');

    setField(container, 'input[type="password"]', 'secret');
    submitForm(container);
    await settle();
    expect(history.get()).toBe('/save');
    expect(
      container.querySelector<HTMLInputElement>('input[type="url"]')?.value
    ).toBe('https://example.com/edited?token=xyz');
  });
});

describe('quick save errors and cancel cleanup', () => {
  it('shows a translated error inline so the URL can be fixed', async () => {
    const { ApiError, savedPagesApi } = harness.api;
    vi.mocked(savedPagesApi.create).mockRejectedValue(
      new ApiError('InvalidPageUrl', 400)
    );

    const { container, history } = mountApp('/save#url=not-a-url');
    await settle();
    expect(history.get()).toBe('/save');

    setField(container, 'input[type="url"]', 'ftp://example.com/post');
    submitForm(container);
    await settle();

    expect(container.textContent).toContain('请输入有效的 http 或 https 链接');
    expect(history.get()).toBe('/save');
  });

  it('clears the in-memory draft when leaving /save while authenticated', async () => {
    const { container, history } = mountApp(
      '/save#url=https%3A%2F%2Fexample.com%2Fsecret'
    );
    await settle();
    expect(history.get()).toBe('/save');

    container.querySelector<HTMLAnchorElement>('a[href="/all"]')?.click();
    await settle();
    expect(history.get()).toBe('/all');

    history.set({ value: '/save' });
    await settle();
    expect(
      container.querySelector<HTMLInputElement>('input[type="url"]')?.value
    ).toBe('');
  });
});

const must = <T extends Element>(root: ParentNode, selector: string): T => {
  const found = root.querySelector<T>(selector);
  if (found === null) throw new Error(`missing ${selector}`);

  return found;
};

const inputValue = (root: ParentNode, selector: string): string =>
  must<HTMLInputElement>(root, selector).value;

describe('quick save page', () => {
  it('never mutates on GET and posts once from the focused form', async () => {
    const { create } = harness.api.savedPagesApi;
    vi.mocked(create).mockResolvedValue(savedPage());

    const { container, history } = mountApp(SAVE_PATH);
    await settle(4);

    expect(create).not.toHaveBeenCalled();
    expect(history.get()).toBe('/save');
    expect(inputValue(container, 'input[type="url"]')).toBe(
      'https://example.com/post'
    );
    expect(document.activeElement).toBe(
      must(container, 'button[type="submit"]')
    );

    submitForm(container);
    await settle(4);

    expect(create).toHaveBeenCalledExactlyOnceWith('https://example.com/post');
    expect(history.get()).toBe('/later/page-1');
  });

  it('opens the existing page by conflict id when the URL is already saved', async () => {
    const { ApiError, savedPagesApi } = harness.api;
    vi.mocked(savedPagesApi.create).mockRejectedValue(
      new ApiError('SavedPageAlreadyExists', 409, undefined, 'page-1')
    );
    vi.mocked(savedPagesApi.getById).mockResolvedValue(savedPage());

    const { container, history } = mountApp(SAVE_PATH);
    await settle(4);
    submitForm(container);
    await settle(4);

    expect(savedPagesApi.getById).toHaveBeenCalledWith('page-1');
    expect(history.get()).toBe('/later/page-1');
    expect(harness.modules.ui.currentToast()).toBeNull();
  });
});
