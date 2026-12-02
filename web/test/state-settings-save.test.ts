import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Settings } from '../src/api';
import type { SettingsDrafts } from '../src/state';

import { createStateTestContext } from './support/state-fixture';

type StoreSetter = import('solid-js').StoreSetter<SettingsDrafts>;

const ctx = createStateTestContext();
let drafts: SettingsDrafts;
let setDrafts: StoreSetter;
let disposeRoot: (() => void) | undefined;

beforeEach(async () => {
  await ctx.reset();
  const { solid, state } = ctx;
  disposeRoot = solid.createRoot((dispose) => {
    const [store, setStore] = solid.createStore<SettingsDrafts>(
      state.draftsFromSettings(null)
    );
    drafts = store;
    setDrafts = setStore;
    return dispose;
  });
});

afterEach(() => {
  disposeRoot?.();
  disposeRoot = undefined;
});

const makeSettings = (overrides: Partial<Settings> = {}): Settings => ({
  retention: 100,
  ...overrides,
});

const load = async (loaded: Settings = makeSettings()): Promise<void> => {
  const { api, solid, state } = ctx;
  vi.mocked(api.settingsApi.get).mockResolvedValueOnce(loaded);
  vi.mocked(api.kindleApi.listSends).mockResolvedValueOnce({
    running: false,
    items: [],
  });
  await state.loadSettings((next) => {
    setDrafts(() => state.draftsFromSettings(next));
  });
  solid.flush();
};

describe('retention save', () => {
  it('saves retention and clears the dirty state', async () => {
    const { api, state, solid, i18n, ui } = ctx;
    await load();
    setDrafts((d) => ({ ...d, retention: '50' }));
    solid.flush();

    vi.mocked(api.settingsApi.updateRetention).mockResolvedValueOnce(undefined);
    await expect(state.saveRetention(drafts)).resolves.toBe(true);
    solid.flush();

    expect(api.settingsApi.updateRetention).toHaveBeenCalledWith(50);
    expect(state.settings()?.retention).toBe(50);
    expect(state.isSectionDirty('articles', drafts)).toBe(false);
    expect(state.isSaving()).toBe(false);
    expect(ui.currentToast()?.message).toBe(
      String(i18n.t('settings.retentionSavedToast'))
    );
  });
});

describe('retention failure', () => {
  it('rejects an invalid draft before sending a request', async () => {
    const { api, state, solid } = ctx;
    await load();
    setDrafts((d) => ({ ...d, retention: '1e3' }));
    solid.flush();

    await expect(state.saveRetention(drafts)).resolves.toBe(false);
    expect(api.settingsApi.updateRetention).not.toHaveBeenCalled();
    expect(state.settings()?.retention).toBe(100);
  });

  it('reports retention save failures', async () => {
    const { api, state, solid, i18n, ui } = ctx;
    await load();
    setDrafts((d) => ({ ...d, retention: '50' }));
    solid.flush();

    vi.mocked(api.settingsApi.updateRetention).mockRejectedValueOnce(
      new api.ApiError('FeedItemBudgetExceeded', 400)
    );
    await expect(state.saveRetention(drafts)).resolves.toBe(false);
    solid.flush();

    expect(state.settings()?.retention).toBe(100);
    expect(state.isSaving()).toBe(false);
    expect(api.settingsApi.updateRetention).toHaveBeenCalledWith(50);
    expect(ui.currentToast()?.message).toBe(
      i18n.translateErrorCode('FeedItemBudgetExceeded')
    );
  });
});

describe('Browserless save failure', () => {
  it('reports an invalid Browserless URL and keeps the saved settings', async () => {
    const { api, state, solid, i18n, ui } = ctx;
    await load();
    setDrafts((d) => ({ ...d, browserlessUrl: 'ftp://invalid.example.com' }));
    solid.flush();

    vi.mocked(api.settingsApi.saveBrowserless).mockRejectedValueOnce(
      new api.ApiError('InvalidBrowserlessSetting', 400)
    );
    await expect(state.saveBrowserless(drafts, setDrafts)).resolves.toBe(false);
    solid.flush();

    expect(api.settingsApi.saveBrowserless).toHaveBeenCalledWith({
      url: 'ftp://invalid.example.com',
      token: undefined,
      residentialProxy: false,
    });
    expect(state.settings()?.browserless).toBeUndefined();
    expect(drafts.browserlessUrl).toBe('ftp://invalid.example.com');
    expect(state.isSaving()).toBe(false);
    expect(ui.currentToast()?.message).toBe(
      i18n.translateErrorCode('InvalidBrowserlessSetting')
    );
  });
});

describe('save lock ownership across sessions', () => {
  it('prevents an old in-flight save from releasing a newer session lock', async () => {
    const { api, state, solid } = ctx;
    state.markAuthenticated();
    await load();
    setDrafts((d) => ({ ...d, retention: '50' }));
    solid.flush();

    const oldRequest = Promise.withResolvers<void>();
    vi.mocked(api.settingsApi.updateRetention).mockReturnValueOnce(
      oldRequest.promise
    );
    const oldSave = state.saveRetention(drafts);
    solid.flush();
    expect(state.savingAction()).toBe('retention');

    state.markUnauthenticated();
    state.markAuthenticated();
    await load();
    setDrafts((d) => ({
      ...d,
      browserlessUrl: 'https://browserless.example.com',
    }));
    solid.flush();

    const newRequest = Promise.withResolvers<void>();
    vi.mocked(api.settingsApi.saveBrowserless).mockReturnValueOnce(
      newRequest.promise
    );
    const newSave = state.saveBrowserless(drafts, setDrafts);
    solid.flush();
    expect(state.savingAction()).toBe('browserless');

    oldRequest.resolve();
    await expect(oldSave).resolves.toBe(false);
    solid.flush();
    expect(state.isSaving()).toBe(true);
    expect(state.savingAction()).toBe('browserless');
    expect(state.settings()?.retention).toBe(100);

    newRequest.resolve();
    await expect(newSave).resolves.toBe(true);
    solid.flush();
    expect(state.isSaving()).toBe(false);
    expect(state.savingAction()).toBeNull();
  });
});
