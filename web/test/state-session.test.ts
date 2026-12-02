import { beforeEach, describe, expect, it, vi } from 'vitest';

import { mockApiObjects } from './support/api-mock';
import { createStateTestContext } from './support/state-fixture';

const { subscribe } = vi.hoisted(() => ({
  subscribe: vi.fn<typeof import('../src/api').onUnauthorized>(),
}));

vi.mock(import('../src/api/client'), async (importOriginal) => ({
  ...mockApiObjects(await importOriginal()),
  onUnauthorized: subscribe,
}));

const ctx = createStateTestContext();

beforeEach(async () => {
  subscribe.mockClear();
  await ctx.reset();
});

describe('session checks', () => {
  it('checks an authenticated session', async () => {
    const { api, state, solid } = ctx;
    vi.mocked(api.authApi.getSession).mockResolvedValueOnce({
      authenticated: true,
    });

    await expect(state.checkSession()).resolves.toBe(true);
    solid.flush();
    expect(state.sessionStatus()).toBe('authenticated');
    expect(api.authApi.getSession).toHaveBeenCalledWith();
  });

  it('clears session only on false or 401', async () => {
    const { api, state } = ctx;
    const cleared = vi.fn();
    const unsub = state.onSessionCleared(cleared);

    vi.mocked(api.authApi.getSession).mockResolvedValueOnce({
      authenticated: false,
    });
    await expect(state.checkSession()).resolves.toBe(false);
    expect(state.sessionStatus()).toBe('unauthenticated');
    expect(cleared).toHaveBeenCalledTimes(1);

    state.markAuthenticated();
    vi.mocked(api.authApi.getSession).mockRejectedValueOnce(
      new api.ApiError('Unauthorized', 401)
    );
    await expect(state.checkSession()).resolves.toBe(false);
    expect(state.sessionStatus()).toBe('unauthenticated');
    expect(cleared).toHaveBeenCalledTimes(2);
    unsub();
  });

  it('coalesces concurrent checkSession calls into one in-flight request', async () => {
    const { api, state, solid } = ctx;
    const session =
      Promise.withResolvers<
        Awaited<ReturnType<typeof api.authApi.getSession>>
      >();
    vi.mocked(api.authApi.getSession).mockReturnValueOnce(session.promise);

    const first = state.checkSession();
    const second = state.checkSession();
    expect(api.authApi.getSession).toHaveBeenCalledTimes(1);

    session.resolve({ authenticated: true });
    await expect(Promise.all([first, second])).resolves.toEqual([true, true]);
    solid.flush();
    expect(state.sessionStatus()).toBe('authenticated');
  });
});

describe('session probe error handling', () => {
  it('moves to error without clearing session on 500 or NetworkError and recovers on retry', async () => {
    const { api, state } = ctx;
    const cleared = vi.fn();
    const unsub = state.onSessionCleared(cleared);
    state.markAuthenticated();

    vi.mocked(api.authApi.getSession).mockRejectedValueOnce(
      new api.ApiError('RequestFailed', 500)
    );
    await expect(state.checkSession()).resolves.toBe(false);
    expect(state.sessionStatus()).toBe('error');
    expect(state.sessionErrorCode()).toBe('RequestFailed');
    expect(cleared).not.toHaveBeenCalled();

    vi.mocked(api.authApi.getSession).mockRejectedValueOnce(
      new api.ApiError('NetworkError', 0)
    );
    await expect(state.checkSession()).resolves.toBe(false);
    expect(state.sessionStatus()).toBe('error');
    expect(state.sessionErrorCode()).toBe('NetworkError');
    expect(cleared).not.toHaveBeenCalled();

    vi.mocked(api.authApi.getSession).mockResolvedValueOnce({
      authenticated: true,
    });
    await expect(state.checkSession()).resolves.toBe(true);
    expect(state.sessionStatus()).toBe('authenticated');
    expect(state.sessionErrorCode()).toBeNull();
    unsub();
  });
});

const seedSettings = async (): Promise<void> => {
  const { api, state, solid } = ctx;
  vi.mocked(api.settingsApi.get).mockResolvedValueOnce({ retention: 50 });
  vi.mocked(api.kindleApi.listSends).mockResolvedValueOnce({
    running: true,
    items: [],
  });
  await state.loadSettings();
  solid.flush();
};

describe('session signOut', () => {
  it('signs out and clears local session state', async () => {
    const { api, state, solid } = ctx;
    const cleared = vi.fn();
    const unsub = state.onSessionCleared(cleared);
    state.markAuthenticated();
    await seedSettings();
    expect(state.settings()).not.toBeNull();
    expect(state.kindleRunning()).toBe(true);

    vi.mocked(api.authApi.logout).mockResolvedValueOnce(undefined);
    await state.signOut();
    solid.flush();

    expect(api.authApi.logout).toHaveBeenCalledWith();
    expect(state.sessionStatus()).toBe('unauthenticated');
    expect(cleared).toHaveBeenCalledTimes(1);
    expect(state.settings()).toBeNull();
    expect(state.kindleRunning()).toBe(false);
    unsub();
  });
});

describe('session 401 handling', () => {
  it('ignores a delayed session-probe 401 after re-login', async () => {
    const { api, state, solid } = ctx;
    state.markAuthenticated();
    const stale =
      Promise.withResolvers<
        Awaited<ReturnType<typeof api.authApi.getSession>>
      >();
    vi.mocked(api.authApi.getSession).mockReturnValueOnce(stale.promise);
    const check = state.checkSession();

    state.markUnauthenticated();
    state.markAuthenticated();
    await seedSettings();

    const cleared = vi.fn();
    const unsub = state.onSessionCleared(cleared);
    stale.reject(new api.ApiError('Unauthorized', 401));
    await expect(check).resolves.toBe(true);
    solid.flush();

    expect(state.sessionStatus()).toBe('authenticated');
    expect(state.settings()).not.toBeNull();
    expect(cleared).not.toHaveBeenCalled();
    unsub();
  });

  it('flips to unauthenticated and clears session state on an API unauthorized notification', async () => {
    const { api, state, solid } = ctx;
    const cleared = vi.fn();
    const unsub = state.onSessionCleared(cleared);
    state.markAuthenticated();
    await seedSettings();

    expect(api.onUnauthorized).toHaveBeenCalledTimes(1);
    const [[notifyUnauthorized]] = vi.mocked(api.onUnauthorized).mock.calls;
    notifyUnauthorized();
    solid.flush();

    expect(state.sessionStatus()).toBe('unauthenticated');
    expect(cleared).toHaveBeenCalledTimes(1);
    expect(state.settings()).toBeNull();
    unsub();
  });
});
