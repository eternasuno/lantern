import type { JSX } from '@solidjs/web';
import { Show } from 'solid-js';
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
  settings,
} from '../state';
import {
  Input,
  Select,
  SettingsGroup,
  SettingsToggleRow,
  StatusBadge,
} from '../ui';
import { RemoveButton, SaveActions } from './SaveActions';
import {
  controlsDisabled,
  type SettingsDraftProps,
  statusText,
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

function BrowserlessFooter(props: SettingsDraftProps): JSX.Element {
  return (
    <>
      <Show when={isBrowserlessConfigured()}>
        <RemoveButton
          class="mr-auto"
          label={t('settings.clearBrowserless')}
          onClick={() => {
            if (window.confirm(t('settings.clearBrowserlessConfirm'))) {
              void removeBrowserless(props.setDrafts);
            }
          }}
        />
      </Show>
      <SaveActions
        group="browserless"
        label={t('settings.saveBrowserless')}
        drafts={props.drafts}
        setDrafts={props.setDrafts}
      />
    </>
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
        description={t('settings.browserlessHint')}
        aside={
          <StatusBadge on={isBrowserlessConfigured()}>
            {statusText(isBrowserlessConfigured())}
          </StatusBadge>
        }
        footer={
          <BrowserlessFooter
            drafts={props.drafts}
            setDrafts={props.setDrafts}
          />
        }
      >
        <Input
          layout="row"
          type="url"
          required
          label={t('settings.browserlessUrlLabel')}
          placeholder={t('settings.browserlessUrlPlaceholder')}
          {...bindDraftInput(props, 'browserlessUrl')}
        />
        <Input
          layout="row"
          type="password"
          autocomplete="new-password"
          label={t('settings.browserlessTokenLabel')}
          placeholder={t('settings.browserlessTokenPlaceholder')}
          action={
            <Show when={settings()?.browserless?.tokenConfigured}>
              <RemoveButton
                class="self-start"
                label={t('settings.deleteBrowserlessToken')}
                onClick={() => void removeBrowserlessToken(props.setDrafts)}
              />
            </Show>
          }
          {...bindDraftInput(props, 'browserlessToken')}
        />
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
        layout="row"
        type="text"
        required
        label={t('settings.smtpHostLabel')}
        {...bindDraftInput(props, 'smtpHost')}
      />
      <Input
        layout="row"
        type="number"
        required
        min={1}
        max={65535}
        class="max-w-28 tabular-nums"
        label={t('settings.smtpPortLabel')}
        value={props.drafts.smtpPort === 0 ? '' : String(props.drafts.smtpPort)}
        disabled={controlsDisabled()}
        onInput={(event) => {
          const parsed = Number.parseInt(event.currentTarget.value, 10);
          const smtpPort = Number.isNaN(parsed) ? 0 : parsed;
          props.setDrafts((draft) => ({ ...draft, smtpPort }));
        }}
      />
      <Select
        layout="row"
        class="max-w-48"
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

function SmtpAccountFields(props: SettingsDraftProps): JSX.Element {
  return (
    <>
      <Input
        layout="row"
        type="email"
        required
        label={t('settings.smtpSenderEmailLabel')}
        {...bindDraftInput(props, 'smtpSenderEmail')}
      />
      <Input
        layout="row"
        type="text"
        autocomplete="off"
        label={t('settings.smtpUserLabel')}
        {...bindDraftInput(props, 'smtpUser')}
      />
      <Input
        layout="row"
        type="password"
        autocomplete="new-password"
        label={t('settings.smtpPasswordLabel')}
        placeholder={t('settings.smtpPasswordPlaceholder')}
        hint={t('settings.smtpPasswordStatus', {
          status: statusText(settings()?.smtp?.passwordConfigured),
        })}
        action={
          <Show when={settings()?.smtp?.passwordConfigured}>
            <RemoveButton
              class="self-start"
              label={t('settings.deleteSmtpPassword')}
              onClick={() => void removeSmtpPassword(props.setDrafts)}
            />
          </Show>
        }
        {...bindDraftInput(props, 'smtpPassword')}
      />
    </>
  );
}

function SmtpFooter(props: SettingsDraftProps): JSX.Element {
  return (
    <>
      <Show when={isSmtpConfigured()}>
        <RemoveButton
          class="mr-auto"
          label={t('settings.clearSmtp')}
          onClick={() => {
            if (window.confirm(t('settings.clearSmtpConfirm'))) {
              void removeSmtp(props.setDrafts);
            }
          }}
        />
      </Show>
      <SaveActions
        group="smtp"
        label={t('settings.saveSmtp')}
        drafts={props.drafts}
        setDrafts={props.setDrafts}
      />
    </>
  );
}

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
            {statusText(isSmtpConfigured())}
          </StatusBadge>
        }
        footer={
          <SmtpFooter drafts={props.drafts} setDrafts={props.setDrafts} />
        }
      >
        <SmtpServerFields drafts={props.drafts} setDrafts={props.setDrafts} />
        <SmtpAccountFields drafts={props.drafts} setDrafts={props.setDrafts} />
      </SettingsGroup>
    </form>
  );
}

/** `SET-SVC-1`: independent external services (Browserless fallback, SMTP). */
export function ServicesSection(props: SettingsDraftProps): JSX.Element {
  return (
    <>
      <BrowserlessCard drafts={props.drafts} setDrafts={props.setDrafts} />
      <SmtpCard drafts={props.drafts} setDrafts={props.setDrafts} />
    </>
  );
}
