import { describe, expect, it, vi } from 'vitest';
import type { Settings } from '../src/api';
import type { SettingsDrafts } from '../src/state';
import { createSettingsDraftFixture } from './support/settings-draft-fixture';
import { makeKindleSettings } from './support/state-fixture';

const makeSettings = (overrides: Partial<Settings> = {}): Settings =>
  makeKindleSettings({
    browserless: {
      url: 'https://browserless.example.com',
      tokenConfigured: true,
      residentialProxy: true,
    },
    ...overrides,
  });

const fixture = createSettingsDraftFixture(makeSettings);
const { ctx, load, edit } = fixture;

describe('settings load and derived flags', () => {
  it('loads settings, drafts, derived flags and Kindle sends', async () => {
    const loaded = makeSettings();
    vi.mocked(ctx.api.settingsApi.get).mockResolvedValueOnce(loaded);
    vi.mocked(ctx.api.kindleApi.listSends).mockResolvedValueOnce({
      running: true,
      items: [],
    });
    await ctx.state.loadSettings((next) => {
      fixture.setDrafts(() => ctx.state.draftsFromSettings(next));
    });
    ctx.solid.flush();

    expect(ctx.state.settings()?.retention).toBe(100);
    expect(fixture.drafts.retention).toBe('100');
    expect(fixture.drafts.browserlessUrl).toBe(
      'https://browserless.example.com'
    );
    expect(fixture.drafts.browserlessToken).toBe('');
    expect(fixture.drafts.browserlessResidentialProxy).toBe(true);
    expect(fixture.drafts.smtpSenderEmail).toBe('sender@example.com');
    expect(fixture.drafts.smtpHost).toBe('smtp.example.com');
    expect(fixture.drafts.smtpPort).toBe(587);
    expect(fixture.drafts.smtpSecurity).toBe('starttls');
    expect(fixture.drafts.smtpUser).toBe('smtp-user');
    expect(fixture.drafts.smtpPassword).toBe('');
    expect(fixture.drafts.kindleEmail).toBe('kindle@example.com');
    expect(fixture.drafts.timezone).toBe('Asia/Shanghai');
    expect(fixture.drafts.scheduleEnabled).toBe(true);
    expect(fixture.drafts.scheduleHour).toBe(8);
    expect(fixture.drafts.scheduleMinute).toBe(0);
    expect(ctx.state.settings()?.browserless?.tokenConfigured).toBe(true);
    expect(ctx.state.isSmtpConfigured()).toBe(true);
    expect(ctx.state.canSendToKindle()).toBe(true);
    expect(ctx.state.kindleRunning()).toBe(true);
    expect(ctx.state.isSaving()).toBe(false);
    expect(ctx.state.hasAnyUnsavedChanges(fixture.drafts)).toBe(false);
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

it('starts Browserless drafts blank when Browserless is not configured', async () => {
  await load(makeSettings({ browserless: undefined }));

  expect(ctx.state.settings()?.browserless).toBeUndefined();
  expect(fixture.drafts.browserlessUrl).toBe('');
  expect(fixture.drafts.browserlessToken).toBe('');
  expect(fixture.drafts.browserlessResidentialProxy).toBe(false);
  expect(ctx.state.hasAnyUnsavedChanges(fixture.drafts)).toBe(false);
});

it('tracks articles and kindle dirty state', async () => {
  await load();

  edit({ retention: '50' });
  expect(ctx.state.isSectionDirty('articles', fixture.drafts)).toBe(true);
  expect(ctx.state.hasAnyUnsavedChanges(fixture.drafts)).toBe(true);
  edit({ retention: '100' });
  expect(ctx.state.isSectionDirty('articles', fixture.drafts)).toBe(false);

  edit({ kindleEmail: 'other@kindle.com' });
  expect(ctx.state.isSectionDirty('kindle', fixture.drafts)).toBe(true);
});

/** Applies a draft patch and reports whether the services section is dirty. */
const servicesDirtyAfter = (patch: Partial<SettingsDrafts>): boolean => {
  edit(patch);

  return ctx.state.isSectionDirty('services', fixture.drafts);
};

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

it('compares unconfigured Browserless drafts against blank defaults', async () => {
  await load(makeSettings({ browserless: undefined }));
  expect(ctx.state.isSectionDirty('services', fixture.drafts)).toBe(false);

  expect(
    servicesDirtyAfter({ browserlessUrl: 'https://browserless.example.com' })
  ).toBe(true);
  expect(servicesDirtyAfter({ browserlessUrl: '' })).toBe(false);
  expect(servicesDirtyAfter({ browserlessResidentialProxy: true })).toBe(true);
  expect(servicesDirtyAfter({ browserlessResidentialProxy: false })).toBe(
    false
  );
});

it('resets discarded section drafts from the saved settings', async () => {
  await load();

  edit({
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
  });
  expect(ctx.state.hasAnyUnsavedChanges(fixture.drafts)).toBe(true);

  const saved = ctx.state.settings();
  ctx.state.resetSectionDraft('articles', fixture.setDrafts, saved);
  ctx.state.resetSectionDraft('services', fixture.setDrafts, saved);
  ctx.state.resetSectionDraft('kindle', fixture.setDrafts, saved);
  ctx.solid.flush();

  expect(fixture.drafts.retention).toBe('100');
  expect(fixture.drafts.browserlessUrl).toBe('https://browserless.example.com');
  expect(fixture.drafts.browserlessToken).toBe('');
  expect(fixture.drafts.browserlessResidentialProxy).toBe(true);
  expect(fixture.drafts.smtpHost).toBe('smtp.example.com');
  expect(fixture.drafts.smtpPassword).toBe('');
  expect(fixture.drafts.kindleEmail).toBe('kindle@example.com');
  expect(fixture.drafts.timezone).toBe('Asia/Shanghai');
  expect(fixture.drafts.scheduleEnabled).toBe(true);
  expect(fixture.drafts.scheduleHour).toBe(8);
  expect(fixture.drafts.scheduleMinute).toBe(0);
  expect(ctx.state.hasAnyUnsavedChanges(fixture.drafts)).toBe(false);
});

it('settings save: allows only one save at a time', async () => {
  await load();
  edit({ retention: '50' });

  const slow = Promise.withResolvers<void>();
  vi.mocked(ctx.api.settingsApi.updateRetention).mockReturnValueOnce(
    slow.promise
  );
  const saving = ctx.state.saveRetention(fixture.drafts.retention);
  ctx.solid.flush();
  expect(ctx.state.isSaving()).toBe(true);
  expect(ctx.state.savingAction()).toBe('retention');

  await ctx.state.saveBrowserless(fixture.drafts, fixture.setDrafts);
  expect(ctx.state.savingAction()).toBe('retention');
  expect(ctx.api.settingsApi.updateRetention).toHaveBeenCalledTimes(1);
  expect(ctx.api.settingsApi.saveBrowserless).not.toHaveBeenCalled();
  expect(ctx.api.settingsApi.get).toHaveBeenCalledTimes(1);
  expect(ctx.api.kindleApi.listSends).toHaveBeenCalledTimes(1);

  slow.resolve();
  await saving;
  ctx.solid.flush();
  expect(ctx.state.isSaving()).toBe(false);
});

it('clears secret drafts via clearSecretDrafts and initializes fresh stores without secrets', async () => {
  await load();
  edit({ browserlessToken: 'browserless-secret', smtpPassword: 'smtp-secret' });
  expect(ctx.state.hasAnyUnsavedChanges(fixture.drafts)).toBe(true);

  ctx.state.clearSecretDrafts(fixture.setDrafts);
  ctx.solid.flush();
  expect(fixture.drafts.browserlessToken).toBe('');
  expect(fixture.drafts.browserlessUrl).toBe('https://browserless.example.com');
  expect(fixture.drafts.smtpPassword).toBe('');
  expect(ctx.state.hasAnyUnsavedChanges(fixture.drafts)).toBe(false);

  const nextVisit = ctx.solid.createRoot((dispose) => {
    const [store] = ctx.solid.createStore<SettingsDrafts>(
      ctx.state.draftsFromSettings(ctx.state.settings())
    );

    return { store, dispose };
  });
  expect(nextVisit.store.retention).toBe('100');
  expect(nextVisit.store.smtpHost).toBe('smtp.example.com');
  expect(nextVisit.store.browserlessUrl).toBe(
    'https://browserless.example.com'
  );
  expect(nextVisit.store.browserlessToken).toBe('');
  expect(nextVisit.store.smtpPassword).toBe('');
  nextVisit.dispose();
});
