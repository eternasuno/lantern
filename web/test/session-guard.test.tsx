import { describe, expect, it, vi } from 'vitest';
import { createAppHarness } from './support/app-harness';

const harness = createAppHarness({ settleTimes: 3 });
const { settle, mountApp } = harness;
harness.installHarnessLifecycle();

describe('SessionGuard cross-tab revalidation', () => {
  it('validates session on protected route entry before revealing contents', async () => {
    const { authApi, settingsApi } = harness.api;
    vi.mocked(authApi.getSession)
      .mockResolvedValueOnce({ authenticated: true })
      .mockResolvedValue({ authenticated: false });

    const { history } = mountApp('/later');
    await settle(4);
    expect(history.get()).toBe('/later');

    history.set({ value: '/settings?tab=services' });
    harness.modules.solid.flush();
    await settle(4);

    expect(settingsApi.get).not.toHaveBeenCalled();
    expect(history.get()).toBe(
      `/login?next=${encodeURIComponent('/settings?tab=services')}`
    );
  });
});

describe('SessionGuard offline navigation', () => {
  it('shows a retryable error instead of redirecting on transport failure', async () => {
    const { ApiError, authApi, feedsApi, foldersApi, savedPagesApi } =
      harness.api;
    vi.mocked(authApi.getSession).mockRejectedValue(
      new ApiError('NetworkError', 0)
    );

    const { container, history } = mountApp('/later');
    await settle(4);

    expect(history.get()).toBe('/later');
    expect(container.querySelector('[role="alert"]')?.textContent).toContain(
      '网络连接失败'
    );
    expect(savedPagesApi.order).not.toHaveBeenCalled();
    expect(savedPagesApi.unreadCount).not.toHaveBeenCalled();
    expect(feedsApi.list).not.toHaveBeenCalled();
    expect(feedsApi.unreadCounts).not.toHaveBeenCalled();
    expect(foldersApi.list).not.toHaveBeenCalled();

    vi.mocked(authApi.getSession).mockResolvedValue({ authenticated: true });
    const retryBtn = Array.from(container.querySelectorAll('button')).find(
      (b) => b.textContent?.includes('重试')
    );
    retryBtn?.click();
    await settle(4);

    expect(history.get()).toBe('/later');
    expect(container.querySelector('[role="alert"]')).toBeNull();
    expect(authApi.getSession).toHaveBeenCalledTimes(2);
    expect(savedPagesApi.order).toHaveBeenCalledWith({ unread: true });
  });
});

describe('LoginPage authenticated redirect', () => {
  it('redirects an already signed-in visitor on /login to sanitized ?next', async () => {
    const { history } = mountApp('/login?next=%2Fall%3Funread');
    await settle(4);

    expect(history.get()).toBe('/all?unread');
  });
});
