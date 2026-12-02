import { beforeEach, describe, expect, it, onTestFinished, vi } from 'vitest';
import type { Settings, SmtpSettingsView } from '../src/api';
import type { SettingsDrafts } from '../src/state';
import { createStateTestContext } from './support/state-fixture';

type StoreSetter = import('solid-js').StoreSetter<SettingsDrafts>;

const ctx = createStateTestContext();
let drafts: SettingsDrafts;
let setDrafts: StoreSetter;

beforeEach(async () => {
  await ctx.reset();
  onTestFinished(
    ctx.solid.createRoot((dispose) => {
      const [store, setStore] = ctx.solid.createStore<SettingsDrafts>(
        ctx.state.draftsFromSettings(null)
      );
      drafts = store;
      setDrafts = setStore;
      return dispose;
    })
  );
});

const SMTP_REQ = {
  senderEmail: 'sender@example.com',
  host: 'smtp.example.com',
  port: 465,
  security: 'tls' as const,
};

const SMTP_VIEW: SmtpSettingsView = {
  ...SMTP_REQ,
  passwordConfigured: true,
};

const makeSettings = (overrides: Partial<Settings> = {}): Settings => ({
  retention: 100,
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

const patchDrafts = (patch: Partial<SettingsDrafts>): void => {
  setDrafts((d) => ({ ...d, ...patch }));
  ctx.solid.flush();
};

const toastIs = (message: string): void => {
  expect(ctx.ui.currentToast()?.message).toBe(message);
};

const fillSmtpDrafts = (password = ''): void =>
  patchDrafts({
    smtpSenderEmail: ' sender@example.com ',
    smtpHost: ' smtp.example.com ',
    smtpPort: 465,
    smtpSecurity: 'tls',
    smtpUser: ' user@example.com ',
    smtpPassword: password,
  });

describe('saveSmtp', () => {
  it('saves SMTP settings, preserves passwordConfigured and omits blank password', async () => {
    await load(
      makeSettings({
        kindle: { kindleEmail: 'kindle@example.com', language: 'zh' },
      })
    );
    fillSmtpDrafts(' smtp-secret ');

    vi.mocked(ctx.api.settingsApi.saveSmtp).mockResolvedValueOnce(undefined);
    await expect(ctx.state.saveSmtp(drafts, setDrafts)).resolves.toBe(true);
    ctx.solid.flush();

    expect(ctx.api.settingsApi.saveSmtp).toHaveBeenNthCalledWith(1, {
      ...SMTP_REQ,
      user: 'user@example.com',
      password: ' smtp-secret ',
    });
    expect(ctx.state.settings()?.smtp).toEqual({
      ...SMTP_VIEW,
      user: 'user@example.com',
    });
    expect(drafts.smtpPassword).toBe('');
    expect(ctx.state.isSmtpConfigured()).toBe(true);
    expect(ctx.state.canSendToKindle()).toBe(true);
    expect(ctx.state.isSectionDirty('services', drafts)).toBe(false);
    expect(ctx.ui.currentToast()?.message).toBe(
      String(ctx.i18n.t('settings.smtpSavedToast'))
    );

    patchDrafts({ smtpPort: 587, smtpSecurity: 'starttls' });
    vi.mocked(ctx.api.settingsApi.saveSmtp).mockResolvedValueOnce(undefined);
    await expect(ctx.state.saveSmtp(drafts, setDrafts)).resolves.toBe(true);
    expect(ctx.api.settingsApi.saveSmtp).toHaveBeenNthCalledWith(2, {
      ...SMTP_REQ,
      port: 587,
      security: 'starttls',
      user: 'user@example.com',
      password: undefined,
    });
    expect(ctx.state.settings()?.smtp?.passwordConfigured).toBe(true);
  });
});

describe('saveSmtp whitespace password', () => {
  it('omits whitespace-only password when no password is stored', async () => {
    await load();
    fillSmtpDrafts('   ');
    vi.mocked(ctx.api.settingsApi.saveSmtp).mockResolvedValueOnce(undefined);
    await expect(ctx.state.saveSmtp(drafts, setDrafts)).resolves.toBe(true);
    expect(ctx.api.settingsApi.saveSmtp).toHaveBeenCalledWith({
      ...SMTP_REQ,
      user: 'user@example.com',
      password: undefined,
    });
    expect(ctx.state.settings()?.smtp?.passwordConfigured).toBe(false);
    expect(ctx.state.isSectionDirty('services', drafts)).toBe(false);
  });
});

describe('removeSmtpPassword', () => {
  it('deletes stored password and shows error toast on failure', async () => {
    await load(makeSettings({ smtp: SMTP_VIEW }));

    vi.mocked(ctx.api.settingsApi.deleteSmtpPassword).mockResolvedValueOnce(
      undefined
    );
    await expect(ctx.state.removeSmtpPassword(setDrafts)).resolves.toBe(true);
    ctx.solid.flush();

    expect(ctx.api.settingsApi.deleteSmtpPassword).toHaveBeenCalledWith();
    expect(ctx.state.settings()?.smtp?.passwordConfigured).toBe(false);
    toastIs(String(ctx.i18n.t('settings.smtpPasswordDeletedToast')));

    vi.mocked(ctx.api.settingsApi.deleteSmtpPassword).mockRejectedValueOnce(
      new ctx.api.ApiError('SettingRepositoryError', 500)
    );
    await expect(ctx.state.removeSmtpPassword(setDrafts)).resolves.toBe(false);
    ctx.solid.flush();
    toastIs(ctx.i18n.translateErrorCode('SettingRepositoryError'));
  });
});

describe('removeSmtp', () => {
  it('clears SMTP settings, drafts and availability flags', async () => {
    await load(
      makeSettings({
        smtp: SMTP_VIEW,
        kindle: { kindleEmail: 'kindle@example.com', language: 'zh' },
      })
    );

    vi.mocked(ctx.api.settingsApi.deleteSmtp).mockResolvedValueOnce(undefined);
    await expect(ctx.state.removeSmtp(setDrafts)).resolves.toBe(true);
    ctx.solid.flush();

    expect(ctx.api.settingsApi.deleteSmtp).toHaveBeenCalledWith();
    expect(ctx.state.settings()?.smtp).toBeUndefined();
    expect(ctx.state.isSmtpConfigured()).toBe(false);
    expect(ctx.state.canSendToKindle()).toBe(false);
    expect(drafts.smtpSenderEmail).toBe('');
    expect(drafts.smtpHost).toBe('');
    expect(drafts.smtpPort).toBe(0);
    expect(ctx.state.isSectionDirty('services', drafts)).toBe(false);
    toastIs(String(ctx.i18n.t('settings.smtpDeletedToast')));
  });

  it('shows error toast when clearing SMTP fails', async () => {
    await load(makeSettings({ smtp: SMTP_VIEW }));
    vi.mocked(ctx.api.settingsApi.deleteSmtp).mockRejectedValueOnce(
      new ctx.api.ApiError('SettingRepositoryError', 500)
    );

    await expect(ctx.state.removeSmtp(setDrafts)).resolves.toBe(false);
    ctx.solid.flush();

    expect(ctx.state.settings()?.smtp).toEqual(SMTP_VIEW);
    toastIs(ctx.i18n.translateErrorCode('SettingRepositoryError'));
  });
});
