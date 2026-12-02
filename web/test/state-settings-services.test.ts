import { describe, expect, it, vi } from 'vitest';
import type { Settings, SmtpSettingsView } from '../src/api';
import { createSettingsDraftFixture } from './support/settings-draft-fixture';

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

const fixture = createSettingsDraftFixture(makeSettings);
const { ctx, load, edit: patchDrafts } = fixture;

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

it('saves SMTP settings, preserves passwordConfigured and omits blank password', async () => {
  await load(
    makeSettings({
      kindle: { kindleEmail: 'kindle@example.com', language: 'zh' },
    })
  );
  fillSmtpDrafts(' smtp-secret ');

  vi.mocked(ctx.api.settingsApi.saveSmtp).mockResolvedValueOnce(undefined);
  await expect(
    ctx.state.saveSmtp(fixture.drafts, fixture.setDrafts)
  ).resolves.toBe(true);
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
  expect(fixture.drafts.smtpPassword).toBe('');
  expect(ctx.state.isSmtpConfigured()).toBe(true);
  expect(ctx.state.canSendToKindle()).toBe(true);
  expect(ctx.state.isSectionDirty('services', fixture.drafts)).toBe(false);
  expect(ctx.ui.currentToast()?.message).toBe(
    String(ctx.i18n.t('settings.smtpSavedToast'))
  );

  patchDrafts({ smtpPort: 587, smtpSecurity: 'starttls' });
  vi.mocked(ctx.api.settingsApi.saveSmtp).mockResolvedValueOnce(undefined);
  await expect(
    ctx.state.saveSmtp(fixture.drafts, fixture.setDrafts)
  ).resolves.toBe(true);
  expect(ctx.api.settingsApi.saveSmtp).toHaveBeenNthCalledWith(2, {
    ...SMTP_REQ,
    port: 587,
    security: 'starttls',
    user: 'user@example.com',
    password: undefined,
  });
  expect(ctx.state.settings()?.smtp?.passwordConfigured).toBe(true);
});

it('SMTP save: omits whitespace-only password when no password is stored', async () => {
  await load();
  fillSmtpDrafts('   ');
  vi.mocked(ctx.api.settingsApi.saveSmtp).mockResolvedValueOnce(undefined);
  await expect(
    ctx.state.saveSmtp(fixture.drafts, fixture.setDrafts)
  ).resolves.toBe(true);
  expect(ctx.api.settingsApi.saveSmtp).toHaveBeenCalledWith({
    ...SMTP_REQ,
    user: 'user@example.com',
    password: undefined,
  });
  expect(ctx.state.settings()?.smtp?.passwordConfigured).toBe(false);
  expect(ctx.state.isSectionDirty('services', fixture.drafts)).toBe(false);
});

it('deletes stored password and shows error toast on failure', async () => {
  await load(makeSettings({ smtp: SMTP_VIEW }));

  vi.mocked(ctx.api.settingsApi.deleteSmtpPassword).mockResolvedValueOnce(
    undefined
  );
  await expect(ctx.state.removeSmtpPassword(fixture.setDrafts)).resolves.toBe(
    true
  );
  ctx.solid.flush();

  expect(ctx.api.settingsApi.deleteSmtpPassword).toHaveBeenCalledWith();
  expect(ctx.state.settings()?.smtp?.passwordConfigured).toBe(false);
  toastIs(String(ctx.i18n.t('settings.smtpPasswordDeletedToast')));

  vi.mocked(ctx.api.settingsApi.deleteSmtpPassword).mockRejectedValueOnce(
    new ctx.api.ApiError('SettingRepositoryError', 500)
  );
  await expect(ctx.state.removeSmtpPassword(fixture.setDrafts)).resolves.toBe(
    false
  );
  ctx.solid.flush();
  toastIs(ctx.i18n.translateErrorCode('SettingRepositoryError'));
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
    await expect(ctx.state.removeSmtp(fixture.setDrafts)).resolves.toBe(true);
    ctx.solid.flush();

    expect(ctx.api.settingsApi.deleteSmtp).toHaveBeenCalledWith();
    expect(ctx.state.settings()?.smtp).toBeUndefined();
    expect(ctx.state.isSmtpConfigured()).toBe(false);
    expect(ctx.state.canSendToKindle()).toBe(false);
    expect(fixture.drafts.smtpSenderEmail).toBe('');
    expect(fixture.drafts.smtpHost).toBe('');
    expect(fixture.drafts.smtpPort).toBe(0);
    expect(ctx.state.isSectionDirty('services', fixture.drafts)).toBe(false);
    toastIs(String(ctx.i18n.t('settings.smtpDeletedToast')));
  });

  it('shows error toast when clearing SMTP fails', async () => {
    await load(makeSettings({ smtp: SMTP_VIEW }));
    vi.mocked(ctx.api.settingsApi.deleteSmtp).mockRejectedValueOnce(
      new ctx.api.ApiError('SettingRepositoryError', 500)
    );

    await expect(ctx.state.removeSmtp(fixture.setDrafts)).resolves.toBe(false);
    ctx.solid.flush();

    expect(ctx.state.settings()?.smtp).toEqual(SMTP_VIEW);
    toastIs(ctx.i18n.translateErrorCode('SettingRepositoryError'));
  });
});
