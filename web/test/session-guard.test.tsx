import { expect, it, vi } from 'vitest';
import { createAppHarness } from './support/app-harness';

const harness = createAppHarness({ settleTimes: 3 });
const { settle, mountApp } = harness;

it('SessionGuard rechecks an expired session on route entry and returns to /login', async () => {
  const { authApi } = harness.api;
  vi.mocked(authApi.getSession)
    .mockResolvedValueOnce({ authenticated: true })
    .mockResolvedValue({ authenticated: false });

  const { history } = mountApp('/later');
  await settle(4);
  expect(history.get()).toBe('/later');

  history.set({ value: '/settings?tab=services' });
  harness.modules.solid.flush();
  await settle(4);

  expect(history.get()).toBe(
    `/login?next=${encodeURIComponent('/settings?tab=services')}`
  );
});

it('SessionGuard opens settings at once after sign-in and keeps it when the recheck fails', async () => {
  const { ApiError, authApi } = harness.api;
  const recheck =
    Promise.withResolvers<Awaited<ReturnType<typeof authApi.getSession>>>();
  vi.mocked(authApi.getSession)
    .mockResolvedValueOnce({ authenticated: true })
    .mockReturnValueOnce(recheck.promise);

  const { container, history } = mountApp('/later');
  await settle(4);
  history.set({ value: '/settings' });
  harness.modules.solid.flush();
  await settle(4);

  expect(authApi.getSession).toHaveBeenCalledTimes(2);
  const heading = container.querySelector('h1');
  expect(heading?.textContent).toBe('设置');
  expect(
    container.querySelector('[aria-label="正在确认登录状态…"]')
  ).toBeNull();

  recheck.reject(new ApiError('NetworkError', 0));
  await settle(4);

  expect(history.get()).toBe('/settings');
  expect(container.querySelector('h1')).toBe(heading);
});

it('SessionGuard shows a settings-shaped skeleton until the first check resolves', async () => {
  const { authApi, settingsApi } = harness.api;
  const session =
    Promise.withResolvers<Awaited<ReturnType<typeof authApi.getSession>>>();
  vi.mocked(authApi.getSession).mockReturnValue(session.promise);

  const { container } = mountApp('/settings');
  await settle(4);

  const status = container.querySelector(
    '[role="status"][aria-label="正在确认登录状态…"]'
  );
  expect(status?.querySelector('.skeleton')).not.toBeNull();
  expect(status?.querySelector('[aria-busy="true"]')).toBeNull();
  expect(settingsApi.get).not.toHaveBeenCalled();

  session.resolve({ authenticated: true });
  await settle(4);
  expect(container.querySelector('h1')?.textContent).toBe('设置');
});

it('SessionGuard shows a retryable error on transport failure and stays on the route', async () => {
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
  const retryBtn = Array.from(container.querySelectorAll('button')).find((b) =>
    b.textContent?.includes('重试')
  );
  retryBtn?.click();
  await settle(4);

  expect(history.get()).toBe('/later');
  expect(container.querySelector('[role="alert"]')).toBeNull();
  expect(authApi.getSession).toHaveBeenCalledTimes(2);
  expect(savedPagesApi.order).toHaveBeenCalledWith({ unread: true });
});

it('LoginPage redirects an already signed-in visitor to sanitized ?next', async () => {
  const { history } = mountApp('/login?next=%2Fall%3Funread');
  await settle(4);

  expect(history.get()).toBe('/all?unread');
});
