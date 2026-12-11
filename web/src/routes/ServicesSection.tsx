import type { JSX } from '@solidjs/web';
import type { SMTPSecurity } from '../api';
import { t } from '../i18n';
import {
  isSmtpConfigured,
  removeBrowserless,
  removeBrowserlessToken,
  removeSmtp,
  removeSmtpPassword,
  saveBrowserless,
  saveSmtp,
  savingAction,
  settings,
} from '../state';
import {
  Input,
  Select,
  SettingsGroup,
  SettingsRow,
  SettingsToggleRow,
  StatusBadge,
} from '../ui';
import { ServiceFooter } from './ServiceFooter';
import {
  controlsDisabled,
  type SettingsDraftProps,
  statusKey,
} from './settingsHelpers';

type ServiceTextDraftKey =
  | 'browserlessUrl'
  | 'browserlessToken'
  | 'smtpHost'
  | 'smtpSenderEmail'
  | 'smtpUser'
  | 'smtpPassword';

function bindDraftInput(props: SettingsDraftProps, key: ServiceTextDraftKey) {
  return {
    get value() {
      return props.drafts[key];
    },
    get disabled() {
      return controlsDisabled();
    },
    onInput: (event: InputEvent & { currentTarget: HTMLInputElement }) => {
      const value = event.currentTarget.value;
      props.setDrafts((draft) => {
        draft[key] = value;
      });
    },
  };
}

const isBrowserlessConfigured = (): boolean =>
  settings()?.browserless !== undefined;

function BrowserlessProxyRow(props: SettingsDraftProps): JSX.Element {
  return (
    <SettingsToggleRow
      label={t('settings.browserlessResidentialProxyLabel')}
      description={t('settings.browserlessResidentialProxyHint')}
      checked={props.drafts.browserlessResidentialProxy}
      disabled={controlsDisabled()}
      onChange={(browserlessResidentialProxy) => {
        props.setDrafts((draft) => ({ ...draft, browserlessResidentialProxy }));
      }}
    />
  );
}

function BrowserlessFooter(
  props: Pick<SettingsDraftProps, 'setDrafts'>
): JSX.Element {
  return (
    <ServiceFooter
      secretConfigured={settings()?.browserless?.tokenConfigured}
      serviceConfigured={isBrowserlessConfigured()}
      removeSecretLabel={t('settings.deleteBrowserlessToken')}
      clearLabel={t('settings.clearBrowserless')}
      confirmLabel={t('settings.clearBrowserlessConfirm')}
      saveLabel={t('settings.saveBrowserless')}
      onRemoveSecret={() => void removeBrowserlessToken(props.setDrafts)}
      onClear={() => void removeBrowserless(props.setDrafts)}
      pending={savingAction() === 'browserless'}
      disabled={controlsDisabled()}
    />
  );
}

function BrowserlessCard(props: SettingsDraftProps): JSX.Element {
  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        void saveBrowserless(props.drafts, props.setDrafts);
      }}
    >
      <SettingsGroup
        title={t('settings.browserlessHeading')}
        aside={
          <StatusBadge on={isBrowserlessConfigured()}>
            {t('settings.browserlessStatus', {
              status: String(t(statusKey(isBrowserlessConfigured()))),
            })}
          </StatusBadge>
        }
        footer={<BrowserlessFooter setDrafts={props.setDrafts} />}
      >
        <SettingsRow description={t('settings.browserlessHint')} />
        <SettingsRow stacked>
          <Input
            type="url"
            required
            label={t('settings.browserlessUrlLabel')}
            placeholder={t('settings.browserlessUrlPlaceholder')}
            {...bindDraftInput(props, 'browserlessUrl')}
          />
        </SettingsRow>
        <SettingsRow stacked>
          <Input
            type="password"
            autocomplete="new-password"
            label={t('settings.browserlessTokenLabel')}
            placeholder={t('settings.browserlessTokenPlaceholder')}
            {...bindDraftInput(props, 'browserlessToken')}
          />
        </SettingsRow>
        <BrowserlessProxyRow
          drafts={props.drafts}
          setDrafts={props.setDrafts}
        />
      </SettingsGroup>
    </form>
  );
}

function SmtpServerFields(props: SettingsDraftProps): JSX.Element {
  return (
    <>
      <Input
        type="text"
        required
        label={t('settings.smtpHostLabel')}
        {...bindDraftInput(props, 'smtpHost')}
      />
      <Input
        type="number"
        required
        min={1}
        max={65535}
        class="tabular-nums"
        label={t('settings.smtpPortLabel')}
        value={props.drafts.smtpPort === 0 ? '' : String(props.drafts.smtpPort)}
        disabled={controlsDisabled()}
        onInput={(event) => {
          const parsed = Number.parseInt(event.currentTarget.value, 10);
          const smtpPort = Number.isNaN(parsed) ? 0 : parsed;
          props.setDrafts((draft) => ({ ...draft, smtpPort }));
        }}
      />
    </>
  );
}

function SmtpSenderFields(props: SettingsDraftProps): JSX.Element {
  return (
    <>
      <Input
        type="email"
        required
        label={t('settings.smtpSenderEmailLabel')}
        {...bindDraftInput(props, 'smtpSenderEmail')}
      />
      <Select
        label={t('settings.smtpSecurityLabel')}
        value={props.drafts.smtpSecurity}
        disabled={controlsDisabled()}
        onChange={(event) => {
          const smtpSecurity = event.currentTarget.value as SMTPSecurity;
          props.setDrafts((draft) => ({ ...draft, smtpSecurity }));
        }}
      >
        <option value="tls">{t('settings.smtpSecurityTls')}</option>
        <option value="starttls">{t('settings.smtpSecurityStarttls')}</option>
      </Select>
    </>
  );
}

function SmtpCredentialFields(props: SettingsDraftProps): JSX.Element {
  return (
    <>
      <Input
        type="text"
        autocomplete="off"
        label={t('settings.smtpUserLabel')}
        {...bindDraftInput(props, 'smtpUser')}
      />
      <Input
        type="password"
        autocomplete="new-password"
        label={t('settings.smtpPasswordLabel')}
        placeholder={t('settings.smtpPasswordPlaceholder')}
        hint={t('settings.smtpPasswordStatus', {
          status: String(t(statusKey(settings()?.smtp?.passwordConfigured))),
        })}
        {...bindDraftInput(props, 'smtpPassword')}
      />
    </>
  );
}

function SmtpFooter(props: Pick<SettingsDraftProps, 'setDrafts'>): JSX.Element {
  return (
    <ServiceFooter
      secretConfigured={settings()?.smtp?.passwordConfigured}
      serviceConfigured={isSmtpConfigured()}
      removeSecretLabel={t('settings.deleteSmtpPassword')}
      clearLabel={t('settings.clearSmtp')}
      confirmLabel={t('settings.clearSmtpConfirm')}
      saveLabel={t('settings.saveSmtp')}
      onRemoveSecret={() => void removeSmtpPassword(props.setDrafts)}
      onClear={() => void removeSmtp(props.setDrafts)}
      pending={savingAction() === 'smtp'}
      disabled={controlsDisabled()}
    />
  );
}

/** Two columns on wide screens: server + port, sender + security, user + password. */
function SmtpCard(props: SettingsDraftProps): JSX.Element {
  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        void saveSmtp(props.drafts, props.setDrafts);
      }}
    >
      <SettingsGroup
        title={t('settings.smtpHeading')}
        aside={
          <StatusBadge on={isSmtpConfigured()}>
            {t('settings.smtpStatus', {
              status: String(t(statusKey(isSmtpConfigured()))),
            })}
          </StatusBadge>
        }
        footer={<SmtpFooter setDrafts={props.setDrafts} />}
      >
        <SettingsRow stacked>
          <div class="grid items-start gap-4 sm:grid-cols-[minmax(0,1fr)_9rem]">
            <SmtpServerFields
              drafts={props.drafts}
              setDrafts={props.setDrafts}
            />
          </div>
        </SettingsRow>
        <SettingsRow stacked>
          <div class="grid items-start gap-4 sm:grid-cols-2">
            <SmtpSenderFields
              drafts={props.drafts}
              setDrafts={props.setDrafts}
            />
          </div>
        </SettingsRow>
        <SettingsRow stacked>
          <div class="grid items-start gap-4 sm:grid-cols-2">
            <SmtpCredentialFields
              drafts={props.drafts}
              setDrafts={props.setDrafts}
            />
          </div>
        </SettingsRow>
      </SettingsGroup>
    </form>
  );
}

/** `settings.md:21-24`: independent external services (Browserless fallback, SMTP). */
export function ServicesSection(props: SettingsDraftProps): JSX.Element {
  return (
    <div class="flex flex-col gap-6">
      <BrowserlessCard drafts={props.drafts} setDrafts={props.setDrafts} />
      <SmtpCard drafts={props.drafts} setDrafts={props.setDrafts} />
    </div>
  );
}
