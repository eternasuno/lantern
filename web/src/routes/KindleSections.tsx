import type { JSX } from '@solidjs/web';
import { createMemo, createSignal, For, Show } from 'solid-js';
import type { KindleLanguage, KindleSendRecord } from '../api';
import { formatDateTime, t } from '../i18n';
import {
  browserTimezone,
  canSendToKindle,
  isSaving,
  isSettingsReady,
  isSmtpConfigured,
  kindleRunning,
  kindleSending,
  kindleSends,
  saveKindle,
  settings,
  triggerKindleSend,
} from '../state';
import {
  Button,
  Icon,
  Input,
  Select,
  SettingsGroup,
  SettingsRow,
  SettingsToggleRow,
} from '../ui';
import { SaveActions } from './SaveActions';
import {
  formatTimestamp,
  HOUR_OPTIONS,
  MINUTE_OPTIONS,
  padTwoDigits,
  SEND_STATUS_CLASSES,
  SEND_STATUS_KEYS,
  type SettingsDraftProps,
  sendResultText,
  type TimezoneOption,
  TRIGGER_KEYS,
  timezoneGroups,
} from './settingsHelpers';

function SmtpRequiredBanner(props: {
  onGoToServices: () => void;
}): JSX.Element {
  return (
    <div
      role="status"
      class="alert alert-warning alert-soft flex flex-wrap items-center gap-3 text-sm"
    >
      <Icon name="warning" size={18} />
      <span class="flex-1">{t('kindle.smtpRequiredHint')}</span>
      <Button
        variant="secondary"
        size="sm"
        disabled={isSaving()}
        onClick={props.onGoToServices}
      >
        {t('settings.goToServices')}
      </Button>
    </div>
  );
}

function ScheduleToggleRow(props: SettingsDraftProps): JSX.Element {
  return (
    <SettingsToggleRow
      label={t('kindle.scheduleLabel')}
      checked={props.drafts.scheduleEnabled}
      disabled={isSaving()}
      onChange={(scheduleEnabled) => {
        props.setDrafts((draft) => ({ ...draft, scheduleEnabled }));
      }}
    />
  );
}

const ZoneOptions = (props: {
  label: string;
  options: ReadonlyArray<TimezoneOption>;
}): JSX.Element => (
  <Show when={props.options.length > 0}>
    <optgroup label={props.label}>
      <For each={props.options}>
        {(zone) => <option value={zone.value}>{zone.label}</option>}
      </For>
    </optgroup>
  </Show>
);

/**
 * `SET-KINDLE-1`: native select with the device and selected zones pinned, the curated common
 * zones, and every other zone only after `显示全部时区`.
 */
function TimezoneSelect(
  props: SettingsDraftProps & { disabled: boolean }
): JSX.Element {
  const [showAll, setShowAll] = createSignal(false);
  const device = browserTimezone();
  const groups = createMemo(() =>
    timezoneGroups(props.drafts.timezone, device, showAll())
  );

  return (
    <Select
      layout="row"
      label={t('kindle.timezoneLabel')}
      value={props.drafts.timezone}
      disabled={props.disabled}
      onChange={(event) => {
        const timezone = event.currentTarget.value;
        props.setDrafts((draft) => ({ ...draft, timezone }));
      }}
      action={
        <button
          type="button"
          class="link link-hover min-h-6 self-start text-xs text-base-content/70 disabled:pointer-events-none disabled:opacity-60"
          disabled={props.disabled}
          aria-pressed={showAll() ? 'true' : 'false'}
          onClick={() => setShowAll((value) => !value)}
        >
          {t(
            showAll() ? 'kindle.timezoneShowCommon' : 'kindle.timezoneShowAll'
          )}
        </button>
      }
    >
      <ZoneOptions
        label={t('kindle.timezoneGroupCurrent')}
        options={groups().current}
      />
      <ZoneOptions
        label={t('kindle.timezoneGroupCommon')}
        options={groups().common}
      />
      <ZoneOptions
        label={t('kindle.timezoneGroupOthers')}
        options={groups().others}
      />
    </Select>
  );
}

function ScheduleTimeSelect(props: {
  label: string;
  options: ReadonlyArray<number>;
  value: number;
  disabled: boolean;
  onChange: (value: number) => void;
}): JSX.Element {
  return (
    <Select
      layout="bare"
      class="w-20 tabular-nums"
      label={props.label}
      value={props.value}
      disabled={props.disabled}
      onChange={(event) => props.onChange(Number(event.currentTarget.value))}
    >
      <For each={props.options}>
        {(value) => <option value={value}>{padTwoDigits(value)}</option>}
      </For>
    </Select>
  );
}

function ScheduleTimeRow(props: SettingsDraftProps): JSX.Element {
  const disabled = (): boolean => isSaving() || !props.drafts.scheduleEnabled;

  return (
    <>
      <div class="grid gap-x-8 gap-y-1.5 py-3 sm:grid-cols-[11rem_minmax(0,1fr)] sm:items-center">
        <span class="text-sm font-medium" aria-hidden="true">
          {t('kindle.timeLabel')}
        </span>
        <div class="flex items-center gap-2">
          <ScheduleTimeSelect
            label={t('kindle.hourLabel')}
            options={HOUR_OPTIONS}
            value={props.drafts.scheduleHour}
            disabled={disabled()}
            onChange={(scheduleHour) => {
              props.setDrafts((draft) => ({ ...draft, scheduleHour }));
            }}
          />
          <span aria-hidden="true">:</span>
          <ScheduleTimeSelect
            label={t('kindle.minuteLabel')}
            options={MINUTE_OPTIONS}
            value={props.drafts.scheduleMinute}
            disabled={disabled()}
            onChange={(scheduleMinute) => {
              props.setDrafts((draft) => ({ ...draft, scheduleMinute }));
            }}
          />
        </div>
      </div>
      <TimezoneSelect
        drafts={props.drafts}
        setDrafts={props.setDrafts}
        disabled={disabled()}
      />
    </>
  );
}

/** Each language is named in itself, independent of the interface language. */
const KINDLE_LANGUAGE_OPTIONS: ReadonlyArray<{
  value: KindleLanguage;
  label: string;
}> = [
  { value: 'zh', label: '中文' },
  { value: 'en', label: 'English' },
  { value: 'ja', label: '日本語' },
];

/** `KD-BOOK-1`: the EPUB primary language, saved with the delivery settings. */
function LanguageRow(props: SettingsDraftProps): JSX.Element {
  return (
    <Select
      layout="row"
      label={t('kindle.languageLabel')}
      hint={t('kindle.languageHint')}
      class="max-w-48"
      value={props.drafts.kindleLanguage}
      disabled={isSaving()}
      onChange={(event) => {
        const selected = event.currentTarget.value;
        const option = KINDLE_LANGUAGE_OPTIONS.find(
          (candidate) => candidate.value === selected
        );
        if (option === undefined) return;
        props.setDrafts((draft) => ({
          ...draft,
          kindleLanguage: option.value,
        }));
      }}
    >
      <For each={KINDLE_LANGUAGE_OPTIONS}>
        {(option) => <option value={option.value}>{option.label}</option>}
      </For>
    </Select>
  );
}

function DeliveryFields(props: SettingsDraftProps): JSX.Element {
  return (
    <>
      <Input
        layout="row"
        type="email"
        required
        label={t('kindle.kindleEmailLabel')}
        value={props.drafts.kindleEmail}
        disabled={isSaving()}
        onInput={(event) => {
          const kindleEmail = event.currentTarget.value;
          props.setDrafts((draft) => ({ ...draft, kindleEmail }));
        }}
      />
      <LanguageRow drafts={props.drafts} setDrafts={props.setDrafts} />
      <ScheduleToggleRow drafts={props.drafts} setDrafts={props.setDrafts} />
      <ScheduleTimeRow drafts={props.drafts} setDrafts={props.setDrafts} />
    </>
  );
}

function DeliveryForm(props: SettingsDraftProps): JSX.Element {
  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        void saveKindle(props.drafts, props.setDrafts);
      }}
    >
      <SettingsGroup
        title={t('kindle.deliveryHeading')}
        footer={
          <SaveActions
            group="kindle"
            label={t('kindle.saveKindle')}
            invalid={!isSmtpConfigured()}
            drafts={props.drafts}
            setDrafts={props.setDrafts}
          />
        }
      >
        <fieldset
          class="divide-y divide-base-300/60"
          disabled={!isSettingsReady() || !isSmtpConfigured()}
        >
          <DeliveryFields drafts={props.drafts} setDrafts={props.setDrafts} />
        </fieldset>
      </SettingsGroup>
    </form>
  );
}

function nextSendText(): string {
  const kindle = settings()?.kindle;
  if (kindle?.schedule === undefined) return t('kindle.noSchedule');
  if (kindle.nextSendAt === undefined) return t('kindle.nextSendUnknown');

  return t('kindle.nextSend', { time: formatDateTime(kindle.nextSendAt) });
}

/** Disabled while a send runs or before SMTP and Kindle delivery are saved. */
function SendNowGroup(): JSX.Element {
  const busy = (): boolean => kindleSending() || kindleRunning();

  return (
    <SettingsGroup title={t('kindle.manualHeading')}>
      <SettingsRow
        label={canSendToKindle() ? nextSendText() : undefined}
        description={t('kindle.sendNowHint')}
      >
        <Button
          variant="secondary"
          size="sm"
          disabled={busy() || !canSendToKindle()}
          loading={kindleSending()}
          onClick={() => void triggerKindleSend()}
        >
          <Show when={!kindleSending()}>
            <Icon name="mail" size={16} />
          </Show>
          {t(busy() ? 'kindle.sendingNow' : 'kindle.sendNow')}
        </Button>
      </SettingsRow>
    </SettingsGroup>
  );
}

function SendRecordRow(props: { record: KindleSendRecord }): JSX.Element {
  return (
    <li class="flex flex-col gap-1 py-3">
      <div class="flex flex-wrap items-center gap-2 text-sm">
        <span
          class={['badge badge-sm', SEND_STATUS_CLASSES[props.record.status]]}
        >
          {t(SEND_STATUS_KEYS[props.record.status])}
        </span>
        <span class="text-xs text-base-content/70">
          {t(TRIGGER_KEYS[props.record.trigger])}
        </span>
        <span class="ml-auto text-xs tabular-nums text-base-content/70">
          {formatTimestamp(props.record.startedAt)}
        </span>
      </div>
      <Show when={sendResultText(props.record)}>
        {(text) => (
          <p class="text-xs break-words text-base-content/70">{text()}</p>
        )}
      </Show>
    </li>
  );
}

function SendsGroup(): JSX.Element {
  return (
    <SettingsGroup title={t('kindle.recentSendsHeading')}>
      <Show
        when={kindleSends().length > 0}
        fallback={
          <p class="py-4 text-sm text-base-content/70">
            {t('kindle.emptySends')}
          </p>
        }
      >
        <ul class="flex flex-col divide-y divide-base-300">
          <For each={kindleSends()}>
            {(record) => <SendRecordRow record={record} />}
          </For>
        </ul>
      </Show>
    </SettingsGroup>
  );
}

/** `settings.md:20`: Kindle delivery address, schedule, manual send, and history. */
export function KindleSection(
  props: SettingsDraftProps & {
    onGoToServices: () => void;
  }
): JSX.Element {
  return (
    <>
      <Show when={isSettingsReady() && !isSmtpConfigured()}>
        <SmtpRequiredBanner onGoToServices={props.onGoToServices} />
      </Show>
      <SendNowGroup />
      <DeliveryForm drafts={props.drafts} setDrafts={props.setDrafts} />
      <SendsGroup />
    </>
  );
}
