import { beforeEach, describe, expect, it, onTestFinished, vi } from 'vitest';
import type { Settings } from '../src/api';
import type { SettingsDrafts } from '../src/state';

import { createStateTestContext } from './support/state-fixture';

type StoreSetter = import('solid-js').StoreSetter<SettingsDrafts>;

const ctx = createStateTestContext();
let drafts: SettingsDrafts;
let setDrafts: StoreSetter;

const createDraftStore = (initial: Settings | null = null) =>
  ctx.solid.createRoot((dispose) => {
    const [store, setStore] = ctx.solid.createStore<SettingsDrafts>(
      ctx.state.draftsFromSettings(initial)
    );
    return { store, setStore, dispose };
  });

beforeEach(async () => {
  await ctx.reset();
  const created = createDraftStore();
  drafts = created.store;
  setDrafts = created.setStore;
  onTestFinished(created.dispose);
});

const makeSettings = (overrides: Partial<Settings> = {}): Settings => ({
  retention: 100,
  browserless: {
    url: 'https://browserless.example.com',
    tokenConfigured: true,
    residentialProxy: true,
  },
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

const load = async (loaded: Settings = makeSettings()): Promise<void> => {
  vi.mocked(ctx.api.settingsApi.get).mockResolvedValueOnce(loaded);
  vi.mocked(ctx.api.kindleApi.listSends).mockResolvedValueOnce({
    running: false,
    items: [],
  });
  await ctx.state.loadSettings((next) => {
    setDrafts(() => ctx.state.draftsFromSettings(next));
  });
  ctx.solid.flush();
};

describe('settings load and derived flags', () => {
  it('loads settings, drafts, derived flags and Kindle sends', async () => {
    const loaded = makeSettings();
    vi.mocked(ctx.api.settingsApi.get).mockResolvedValueOnce(loaded);
    vi.mocked(ctx.api.kindleApi.listSends).mockResolvedValueOnce({
      running: true,
      items: [],
    });
    await ctx.state.loadSettings((next) => {
      setDrafts(() => ctx.state.draftsFromSettings(next));
    });
    ctx.solid.flush();

    expect(ctx.state.settings()?.retention).toBe(100);
    expect(drafts.retention).toBe('100');
    expect(drafts.browserlessUrl).toBe('https://browserless.example.com');
    expect(drafts.browserlessToken).toBe('');
    expect(drafts.browserlessResidentialProxy).toBe(true);
    expect(drafts.smtpSenderEmail).toBe('sender@example.com');
    expect(drafts.smtpHost).toBe('smtp.example.com');
    expect(drafts.smtpPort).toBe(587);
    expect(drafts.smtpSecurity).toBe('starttls');
    expect(drafts.smtpUser).toBe('smtp-user');
    expect(drafts.smtpPassword).toBe('');
    expect(drafts.kindleEmail).toBe('kindle@example.com');
    expect(drafts.timezone).toBe('Asia/Shanghai');
    expect(drafts.scheduleEnabled).toBe(true);
    expect(drafts.scheduleHour).toBe(8);
    expect(drafts.scheduleMinute).toBe(0);
    expect(ctx.state.settings()?.browserless?.tokenConfigured).toBe(true);
    expect(ctx.state.isSmtpConfigured()).toBe(true);
    expect(ctx.state.canSendToKindle()).toBe(true);
    expect(ctx.state.kindleRunning()).toBe(true);
    expect(ctx.state.isSaving()).toBe(false);
    expect(ctx.state.hasAnyUnsavedChanges(drafts)).toBe(false);
  });

  it('derives availability flags when services or kindle are missing', async () => {
    await load(makeSettings({ smtp: undefined, kindle: undefined }));
    expect(ctx.state.isSmtpConfigured()).toBe(false);
    expect(ctx.state.canSendToKindle()).toBe(false);

    await load(makeSettings({ kindle: undefined }));
    expect(ctx.state.isSmtpConfigured()).toBe(true);
    expect(ctx.state.canSendToKindle()).toBe(false);
  });
});

describe('Browserless drafts from settings', () => {
  it('starts Browserless drafts blank when Browserless is not configured', async () => {
    await load(makeSettings({ browserless: undefined }));

    expect(ctx.state.settings()?.browserless).toBeUndefined();
    expect(drafts.browserlessUrl).toBe('');
    expect(drafts.browserlessToken).toBe('');
    expect(drafts.browserlessResidentialProxy).toBe(false);
    expect(ctx.state.hasAnyUnsavedChanges(drafts)).toBe(false);
  });
});

describe('dirty tracking', () => {
  it('tracks articles and kindle dirty state', async () => {
    await load();

    setDrafts((d) => ({ ...d, retention: '50' }));
    ctx.solid.flush();
    expect(ctx.state.isSectionDirty('articles', drafts)).toBe(true);
    expect(ctx.state.hasAnyUnsavedChanges(drafts)).toBe(true);
    setDrafts((d) => ({ ...d, retention: '100' }));
    ctx.solid.flush();
    expect(ctx.state.isSectionDirty('articles', drafts)).toBe(false);

    setDrafts((d) => ({ ...d, kindleEmail: 'other@kindle.com' }));
    ctx.solid.flush();
    expect(ctx.state.isSectionDirty('kindle', drafts)).toBe(true);
  });
});

/** Applies a draft patch and reports whether the services section is dirty. */
const servicesDirtyAfter = (patch: Partial<SettingsDrafts>): boolean => {
  setDrafts((d) => ({ ...d, ...patch }));
  ctx.solid.flush();
  return ctx.state.isSectionDirty('services', drafts);
};

describe('services dirty tracking', () => {
  it('tracks services dirty state', async () => {
    await load();

    expect(
      servicesDirtyAfter({ browserlessToken: '   ', smtpPassword: '   ' })
    ).toBe(false);
    expect(servicesDirtyAfter({ browserlessToken: 'key' })).toBe(true);
    expect(
      servicesDirtyAfter({
        browserlessToken: '',
        browserlessUrl: 'https://other.example.com',
      })
    ).toBe(true);
    expect(
      servicesDirtyAfter({
        browserlessUrl: 'https://browserless.example.com',
        browserlessResidentialProxy: false,
      })
    ).toBe(true);
    expect(
      servicesDirtyAfter({
        browserlessResidentialProxy: true,
        smtpPassword: 'secret',
      })
    ).toBe(true);
    expect(servicesDirtyAfter({ smtpPassword: '', smtpPort: 465 })).toBe(true);
    expect(servicesDirtyAfter({ smtpPort: 587 })).toBe(false);
  });
});

describe('Browserless dirty tracking', () => {
  it('compares unconfigured Browserless drafts against blank defaults', async () => {
    await load(makeSettings({ browserless: undefined }));
    expect(ctx.state.isSectionDirty('services', drafts)).toBe(false);

    expect(
      servicesDirtyAfter({ browserlessUrl: 'https://browserless.example.com' })
    ).toBe(true);
    expect(servicesDirtyAfter({ browserlessUrl: '' })).toBe(false);
    expect(servicesDirtyAfter({ browserlessResidentialProxy: true })).toBe(
      true
    );
    expect(servicesDirtyAfter({ browserlessResidentialProxy: false })).toBe(
      false
    );
  });
});

describe('draft reset', () => {
  it('resets discarded section drafts from the saved settings', async () => {
    await load();

    setDrafts((d) => ({
      ...d,
      retention: '25',
      browserlessUrl: 'https://other.example.com',
      browserlessToken: 'secret',
      browserlessResidentialProxy: false,
      smtpHost: 'other.smtp.com',
      smtpPassword: 'secret',
      kindleEmail: 'other@kindle.com',
      timezone: 'UTC',
      scheduleEnabled: false,
      scheduleHour: 12,
      scheduleMinute: 30,
    }));
    ctx.solid.flush();
    expect(ctx.state.hasAnyUnsavedChanges(drafts)).toBe(true);

    ctx.state.resetSectionDraft('articles', setDrafts);
    ctx.state.resetSectionDraft('services', setDrafts);
    ctx.state.resetSectionDraft('kindle', setDrafts);
    ctx.solid.flush();

    expect(drafts.retention).toBe('100');
    expect(drafts.browserlessUrl).toBe('https://browserless.example.com');
    expect(drafts.browserlessToken).toBe('');
    expect(drafts.browserlessResidentialProxy).toBe(true);
    expect(drafts.smtpHost).toBe('smtp.example.com');
    expect(drafts.smtpPassword).toBe('');
    expect(drafts.kindleEmail).toBe('kindle@example.com');
    expect(drafts.timezone).toBe('Asia/Shanghai');
    expect(drafts.scheduleEnabled).toBe(true);
    expect(drafts.scheduleHour).toBe(8);
    expect(drafts.scheduleMinute).toBe(0);
    expect(ctx.state.hasAnyUnsavedChanges(drafts)).toBe(false);
  });
});

describe('save guard', () => {
  it('allows only one save at a time', async () => {
    await load();
    setDrafts((d) => ({ ...d, retention: '50' }));
    ctx.solid.flush();

    const slow = Promise.withResolvers<void>();
    vi.mocked(ctx.api.settingsApi.updateRetention).mockReturnValueOnce(
      slow.promise
    );
    const saving = ctx.state.saveRetention(drafts);
    ctx.solid.flush();
    expect(ctx.state.isSaving()).toBe(true);
    expect(ctx.state.savingAction()).toBe('retention');

    await expect(ctx.state.saveBrowserless(drafts, setDrafts)).resolves.toBe(
      false
    );
    expect(ctx.api.settingsApi.updateRetention).toHaveBeenCalledTimes(1);
    expect(ctx.api.settingsApi.saveBrowserless).not.toHaveBeenCalled();
    expect(ctx.api.settingsApi.get).toHaveBeenCalledTimes(1);
    expect(ctx.api.kindleApi.listSends).toHaveBeenCalledTimes(1);

    slow.resolve();
    await saving;
    ctx.solid.flush();
    expect(ctx.state.isSaving()).toBe(false);
  });
});

describe('secret draft disposal', () => {
  it('clears secret drafts via clearSecretDrafts and initializes fresh stores without secrets', async () => {
    await load();
    setDrafts((d) => ({
      ...d,
      browserlessToken: 'browserless-secret',
      smtpPassword: 'smtp-secret',
    }));
    ctx.solid.flush();
    expect(ctx.state.hasAnyUnsavedChanges(drafts)).toBe(true);

    ctx.state.clearSecretDrafts(setDrafts);
    ctx.solid.flush();
    expect(drafts.browserlessToken).toBe('');
    expect(drafts.browserlessUrl).toBe('https://browserless.example.com');
    expect(drafts.smtpPassword).toBe('');
    expect(ctx.state.hasAnyUnsavedChanges(drafts)).toBe(false);

    const nextVisit = createDraftStore(ctx.state.settings());
    expect(nextVisit.store.retention).toBe('100');
    expect(nextVisit.store.smtpHost).toBe('smtp.example.com');
    expect(nextVisit.store.browserlessUrl).toBe(
      'https://browserless.example.com'
    );
    expect(nextVisit.store.browserlessToken).toBe('');
    expect(nextVisit.store.smtpPassword).toBe('');
    nextVisit.dispose();
  });
});
