import { describe, expect, it, vi } from 'vitest';
import type { BrowserlessSettingsView, Settings } from '../src/api';
import { createSettingsDraftFixture } from './support/settings-draft-fixture';

const BL_URL = 'https://browserless.example.com';
const OTHER_URL = 'https://other.example.com';

const BL_VIEW: BrowserlessSettingsView = {
  url: BL_URL,
  tokenConfigured: true,
  residentialProxy: false,
};

const makeSettings = (overrides: Partial<Settings> = {}): Settings => ({
  retention: 100,
  ...overrides,
});

const fixture = createSettingsDraftFixture(makeSettings);
const { ctx, load, edit: patchDrafts } = fixture;

const toastIs = (message: string): void => {
  expect(ctx.ui.currentToast()?.message).toBe(message);
};

const servicesDirty = (): boolean =>
  ctx.state.isSectionDirty('services', fixture.drafts);

it('Browserless save: saves URL, untrimmed token and proxy, updates state, clears the token draft and shows toast', async () => {
  await load();
  patchDrafts({
    browserlessUrl: ` ${BL_URL} `,
    browserlessToken: ' bl-secret ',
    browserlessResidentialProxy: true,
  });

  vi.mocked(ctx.api.settingsApi.saveBrowserless).mockResolvedValueOnce(
    undefined
  );
  await expect(
    ctx.state.saveBrowserless(fixture.drafts, fixture.setDrafts)
  ).resolves.toBe(true);
  ctx.solid.flush();

  expect(ctx.api.settingsApi.saveBrowserless).toHaveBeenCalledWith({
    url: BL_URL,
    token: ' bl-secret ',
    residentialProxy: true,
  });
  expect(ctx.state.settings()?.browserless).toEqual({
    url: BL_URL,
    tokenConfigured: true,
    residentialProxy: true,
  });
  expect(fixture.drafts.browserlessUrl).toBe(BL_URL);
  expect(fixture.drafts.browserlessToken).toBe('');
  expect(fixture.drafts.browserlessResidentialProxy).toBe(true);
  expect(servicesDirty()).toBe(false);
  expect(ctx.state.isSaving()).toBe(false);
  toastIs(String(ctx.i18n.t('settings.browserlessSavedToast')));
});

it('Browserless save: omits a blank token and keeps tokenConfigured when a token is stored', async () => {
  await load(makeSettings({ browserless: BL_VIEW }));
  patchDrafts({
    browserlessToken: '   ',
    browserlessResidentialProxy: true,
  });

  vi.mocked(ctx.api.settingsApi.saveBrowserless).mockResolvedValueOnce(
    undefined
  );
  await expect(
    ctx.state.saveBrowserless(fixture.drafts, fixture.setDrafts)
  ).resolves.toBe(true);
  ctx.solid.flush();

  expect(ctx.api.settingsApi.saveBrowserless).toHaveBeenCalledWith({
    url: BL_URL,
    residentialProxy: true,
    token: undefined,
  });
  expect(
    vi.mocked(ctx.api.settingsApi.saveBrowserless).mock.calls[0]?.[0].token
  ).toBeUndefined();
  expect(ctx.state.settings()?.browserless).toEqual({
    ...BL_VIEW,
    residentialProxy: true,
  });
  expect(fixture.drafts.browserlessToken).toBe('');
  expect(servicesDirty()).toBe(false);
});

it('Browserless save: omits a whitespace-only token when no token is stored', async () => {
  await load();
  patchDrafts({ browserlessUrl: BL_URL, browserlessToken: '   ' });

  vi.mocked(ctx.api.settingsApi.saveBrowserless).mockResolvedValueOnce(
    undefined
  );
  await expect(
    ctx.state.saveBrowserless(fixture.drafts, fixture.setDrafts)
  ).resolves.toBe(true);
  ctx.solid.flush();

  expect(ctx.api.settingsApi.saveBrowserless).toHaveBeenCalledWith({
    url: BL_URL,
    residentialProxy: false,
    token: undefined,
  });
  expect(ctx.state.settings()?.browserless).toEqual({
    url: BL_URL,
    tokenConfigured: false,
    residentialProxy: false,
  });
  expect(servicesDirty()).toBe(false);
});

it('Browserless save failure: keeps settings and drafts and shows an error toast', async () => {
  await load(makeSettings({ browserless: BL_VIEW }));
  patchDrafts({ browserlessUrl: OTHER_URL });

  vi.mocked(ctx.api.settingsApi.saveBrowserless).mockRejectedValueOnce(
    new ctx.api.ApiError('SettingRepositoryError', 500)
  );
  await expect(
    ctx.state.saveBrowserless(fixture.drafts, fixture.setDrafts)
  ).resolves.toBe(false);
  ctx.solid.flush();

  expect(ctx.state.settings()?.browserless).toEqual(BL_VIEW);
  expect(fixture.drafts.browserlessUrl).toBe(OTHER_URL);
  expect(servicesDirty()).toBe(true);
  toastIs(ctx.i18n.translateErrorCode('SettingRepositoryError'));
});

it('Browserless token removal: deletes the stored token, keeps the other fields and clears the token draft', async () => {
  await load(makeSettings({ browserless: BL_VIEW }));
  patchDrafts({ browserlessToken: 'typed-secret' });

  vi.mocked(ctx.api.settingsApi.deleteBrowserlessToken).mockResolvedValueOnce(
    undefined
  );
  await expect(
    ctx.state.removeBrowserlessToken(fixture.setDrafts)
  ).resolves.toBe(true);
  ctx.solid.flush();

  expect(ctx.api.settingsApi.deleteBrowserlessToken).toHaveBeenCalledWith();
  expect(ctx.state.settings()?.browserless).toEqual({
    ...BL_VIEW,
    tokenConfigured: false,
  });
  expect(fixture.drafts.browserlessToken).toBe('');
  expect(fixture.drafts.browserlessUrl).toBe(BL_URL);
  expect(servicesDirty()).toBe(false);
  toastIs(String(ctx.i18n.t('settings.browserlessTokenDeletedToast')));
});

describe('removeBrowserlessToken edge cases', () => {
  it('does not create Browserless settings when none are saved', async () => {
    await load();

    vi.mocked(ctx.api.settingsApi.deleteBrowserlessToken).mockResolvedValueOnce(
      undefined
    );
    await expect(
      ctx.state.removeBrowserlessToken(fixture.setDrafts)
    ).resolves.toBe(true);
    ctx.solid.flush();

    expect(ctx.state.settings()?.browserless).toBeUndefined();
  });

  it('shows an error toast and keeps the token flag on failure', async () => {
    await load(makeSettings({ browserless: BL_VIEW }));

    vi.mocked(ctx.api.settingsApi.deleteBrowserlessToken).mockRejectedValueOnce(
      new ctx.api.ApiError('SettingRepositoryError', 500)
    );
    await expect(
      ctx.state.removeBrowserlessToken(fixture.setDrafts)
    ).resolves.toBe(false);
    ctx.solid.flush();

    expect(ctx.state.settings()?.browserless?.tokenConfigured).toBe(true);
    toastIs(ctx.i18n.translateErrorCode('SettingRepositoryError'));
  });
});

it('clears Browserless settings and resets its drafts', async () => {
  await load(
    makeSettings({ browserless: { ...BL_VIEW, residentialProxy: true } })
  );
  patchDrafts({ browserlessToken: 'typed-secret' });

  vi.mocked(ctx.api.settingsApi.deleteBrowserless).mockResolvedValueOnce(
    undefined
  );
  await expect(ctx.state.removeBrowserless(fixture.setDrafts)).resolves.toBe(
    true
  );
  ctx.solid.flush();

  expect(ctx.api.settingsApi.deleteBrowserless).toHaveBeenCalledWith();
  expect(ctx.state.settings()?.browserless).toBeUndefined();
  expect(fixture.drafts.browserlessUrl).toBe('');
  expect(fixture.drafts.browserlessToken).toBe('');
  expect(fixture.drafts.browserlessResidentialProxy).toBe(false);
  expect(servicesDirty()).toBe(false);
  toastIs(String(ctx.i18n.t('settings.browserlessDeletedToast')));
});

it('Browserless removal failure: keeps settings and drafts and shows an error toast', async () => {
  await load(makeSettings({ browserless: BL_VIEW }));
  vi.mocked(ctx.api.settingsApi.deleteBrowserless).mockRejectedValueOnce(
    new ctx.api.ApiError('SettingRepositoryError', 500)
  );

  await expect(ctx.state.removeBrowserless(fixture.setDrafts)).resolves.toBe(
    false
  );
  ctx.solid.flush();

  expect(ctx.state.settings()?.browserless).toEqual(BL_VIEW);
  expect(fixture.drafts.browserlessUrl).toBe(BL_URL);
  toastIs(ctx.i18n.translateErrorCode('SettingRepositoryError'));
});
