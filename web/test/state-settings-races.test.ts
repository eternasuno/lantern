import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { KindleSends, Settings } from '../src/api';
import type { SettingsDrafts } from '../src/state';

import { createStateTestContext } from './support/state-fixture';

const ctx = createStateTestContext();
const disposers: Array<() => void> = [];

const createDraftStore = () =>
  ctx.solid.createRoot((dispose) => {
    disposers.push(dispose);
    const [store, setStore] = ctx.solid.createStore<SettingsDrafts>(
      ctx.state.draftsFromSettings(null)
    );
    return { store, setStore };
  });

afterEach(() => {
  for (const dispose of disposers.splice(0)) dispose();
});

beforeEach(async () => {
  await ctx.reset();
});

const makeSettings = (overrides: Partial<Settings> = {}): Settings => ({
  retention: 100,
  ...overrides,
});

describe('stale settings GET after remount', () => {
  it('ignores an earlier visit GET resolving after remount and edits', async () => {
    ctx.state.markAuthenticated();
    const visit1 = createDraftStore();
    let visit1Active = true;
    const visit1Get = Promise.withResolvers<Settings>();
    vi.mocked(ctx.api.settingsApi.get).mockReturnValueOnce(visit1Get.promise);
    const firstLoad = ctx.state.loadSettings((loaded) => {
      if (visit1Active)
        visit1.setStore(() => ctx.state.draftsFromSettings(loaded));
    });

    visit1Active = false;
    const visit2 = createDraftStore();
    vi.mocked(ctx.api.settingsApi.get).mockResolvedValueOnce(makeSettings());
    vi.mocked(ctx.api.kindleApi.listSends).mockResolvedValueOnce({
      running: false,
      items: [],
    });
    await ctx.state.loadSettings((loaded) => {
      visit2.setStore(() => ctx.state.draftsFromSettings(loaded));
    });
    ctx.solid.flush();

    visit2.setStore((d) => ({
      ...d,
      retention: '42',
      browserlessToken: 'new-secret',
      smtpPassword: 'smtp-secret',
    }));
    ctx.solid.flush();

    visit1Get.resolve(makeSettings({ retention: 25 }));
    await firstLoad;
    ctx.solid.flush();

    expect(ctx.state.settings()?.retention).toBe(100);
    expect(visit2.store.retention).toBe('42');
    expect(visit2.store.browserlessToken).toBe('new-secret');
    expect(visit2.store.smtpPassword).toBe('smtp-secret');
    expect(ctx.api.settingsApi.get).toHaveBeenCalledTimes(2);
    expect(ctx.api.kindleApi.listSends).toHaveBeenCalledTimes(1);
  });
});

const runningSends = (id: string): KindleSends => ({
  running: true,
  items: [
    {
      id,
      trigger: 'manual',
      status: 'running',
      articleCount: 0,
      bookCount: 0,
      startedAt: '2026-11-20T08:00:00Z',
    },
  ],
});

describe('delayed Kindle history after logout', () => {
  it('ignores loadSettings sends resolving after markUnauthenticated', async () => {
    ctx.state.markAuthenticated();
    vi.mocked(ctx.api.settingsApi.get).mockResolvedValueOnce(makeSettings());
    const sendsSlot = Promise.withResolvers<KindleSends>();
    vi.mocked(ctx.api.kindleApi.listSends).mockReturnValueOnce(
      sendsSlot.promise
    );
    const loading = ctx.state.loadSettings();
    await vi.waitFor(() => {
      expect(ctx.api.settingsApi.get).toHaveBeenCalledTimes(1);
      expect(ctx.api.kindleApi.listSends).toHaveBeenCalledTimes(1);
    });

    ctx.state.markUnauthenticated();
    ctx.state.markAuthenticated();
    sendsSlot.resolve(runningSends('s1'));
    await loading;
    ctx.solid.flush();

    expect(ctx.state.kindleSends()).toEqual([]);
    expect(ctx.state.kindleRunning()).toBe(false);
  });

  it('ignores refreshKindleSends resolving after markUnauthenticated', async () => {
    ctx.state.markAuthenticated();
    const sendsSlot = Promise.withResolvers<KindleSends>();
    vi.mocked(ctx.api.kindleApi.listSends).mockReturnValueOnce(
      sendsSlot.promise
    );
    const refreshing = ctx.state.refreshKindleSends();

    ctx.state.markUnauthenticated();
    ctx.state.markAuthenticated();
    sendsSlot.resolve(runningSends('s2'));
    await refreshing;
    ctx.solid.flush();

    expect(ctx.state.kindleSends()).toEqual([]);
    expect(ctx.state.kindleRunning()).toBe(false);
  });
});
