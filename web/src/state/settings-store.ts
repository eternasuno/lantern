/**
 * Shared settings session state (`SET-VAL-*`, `SET-SVC-1`, `SET-KINDLE-1`, `KD-SEND-1`):
 * loaded settings, Kindle send history, save/send locks, and pure draft conversion helpers.
 * Active form drafts live in a `createStore` owned by the mounted `SettingsPage`.
 */

import { createSignal, flush, type StoreSetter } from 'solid-js';
import type {
  KindleLanguage,
  KindleSendRecord,
  Settings,
  SMTPSecurity,
} from '../api';
import { kindleApi } from '../api';
import { t } from '../i18n';
import { showToast } from '../ui';
import { browserTimezone } from './browserTimezone';
import { errorText } from './errorText';
import { onSessionCleared, sessionGeneration } from './session';

export type SettingsSection = 'articles' | 'kindle' | 'services' | 'api';

type SavingAction =
  | 'retention'
  | 'kindle'
  | 'browserless'
  | 'browserless-token'
  | 'smtp'
  | 'smtp-password'
  | 'apiTokenCreate'
  | 'apiTokenRevoke';

export interface SettingsDrafts {
  retention: string;
  browserlessUrl: string;
  browserlessToken: string;
  browserlessResidentialProxy: boolean;
  smtpSenderEmail: string;
  smtpHost: string;
  smtpPort: number;
  smtpSecurity: SMTPSecurity;
  smtpUser: string;
  smtpPassword: string;
  kindleEmail: string;
  kindleLanguage: KindleLanguage;
  timezone: string;
  scheduleEnabled: boolean;
  scheduleHour: number;
  scheduleMinute: number;
}

type KindleDrafts = Pick<
  SettingsDrafts,
  | 'kindleEmail'
  | 'kindleLanguage'
  | 'timezone'
  | 'scheduleEnabled'
  | 'scheduleHour'
  | 'scheduleMinute'
>;

/** `SET-VAL-1`: retention defaults to 100. */
const DEFAULT_RETENTION = 100;

/** Draft-only defaults: the server stores no schedule time or timezone until scheduled sending is enabled. */
const DEFAULT_SCHEDULE_HOUR = 8;
const DEFAULT_SCHEDULE_MINUTE = 0;

/** `KD-BOOK-1`: books default to Chinese until a primary language is saved. */
const DEFAULT_KINDLE_LANGUAGE: KindleLanguage = 'zh';

export const kindleDraftsOf = (kindle: Settings['kindle']): KindleDrafts => ({
  kindleEmail: kindle?.kindleEmail ?? '',
  kindleLanguage: kindle?.language ?? DEFAULT_KINDLE_LANGUAGE,
  timezone: kindle?.schedule?.timezone ?? browserTimezone(),
  scheduleEnabled: kindle?.schedule !== undefined,
  scheduleHour: kindle?.schedule?.hour ?? DEFAULT_SCHEDULE_HOUR,
  scheduleMinute: kindle?.schedule?.minute ?? DEFAULT_SCHEDULE_MINUTE,
});

export const browserlessDraftsOf = (
  browserless: Settings['browserless']
): Pick<
  SettingsDrafts,
  'browserlessUrl' | 'browserlessToken' | 'browserlessResidentialProxy'
> => ({
  browserlessUrl: browserless?.url ?? '',
  // `SET-VAL-3`: secrets are never returned, so drafts start blank and blank saves preserve them.
  browserlessToken: '',
  browserlessResidentialProxy: browserless?.residentialProxy ?? false,
});

export const smtpDraftsOf = (
  smtp: Settings['smtp']
): Pick<
  SettingsDrafts,
  | 'smtpSenderEmail'
  | 'smtpHost'
  | 'smtpPort'
  | 'smtpSecurity'
  | 'smtpUser'
  | 'smtpPassword'
> => ({
  smtpSenderEmail: smtp?.senderEmail ?? '',
  smtpHost: smtp?.host ?? '',
  smtpPort: smtp?.port ?? 0,
  smtpSecurity: smtp?.security ?? 'tls',
  smtpUser: smtp?.user ?? '',
  // `SET-VAL-3`: secrets are never returned, so drafts start blank and blank saves preserve them.
  smtpPassword: '',
});

export const draftsFromSettings = (
  loaded: Settings | null
): SettingsDrafts => ({
  retention: String(loaded?.retention ?? DEFAULT_RETENTION),
  ...browserlessDraftsOf(loaded?.browserless),
  ...smtpDraftsOf(loaded?.smtp),
  ...kindleDraftsOf(loaded?.kindle),
});

export const clearSecretDrafts = (
  setDrafts: StoreSetter<SettingsDrafts>
): void => {
  setDrafts((draft) => ({
    ...draft,
    browserlessToken: '',
    smtpPassword: '',
  }));
};

const [settings, setSettings] = createSignal<Settings | null>(null);
const [loadingSettings, setLoadingSettings] = createSignal(false);

const [savingAction, setSavingAction] = createSignal<SavingAction | null>(null);
const [kindleSending, setKindleSending] = createSignal(false);
const [kindleSends, setKindleSends] = createSignal<
  ReadonlyArray<KindleSendRecord>
>([]);
const [kindleRunning, setKindleRunning] = createSignal(false);

export {
  kindleRunning,
  kindleSending,
  kindleSends,
  loadingSettings,
  savingAction,
  setKindleRunning,
  setKindleSending,
  setKindleSends,
  setLoadingSettings,
  setSettings,
  settings,
};

let kindleSendsGeneration = 0;

export const nextKindleSendsGeneration = (): number => {
  kindleSendsGeneration += 1;
  return kindleSendsGeneration;
};

const isCurrentKindleSends = (session: number, generation: number): boolean =>
  sessionGeneration() === session && kindleSendsGeneration === generation;

export const fetchKindleSends = async (
  session: number,
  generation: number
): Promise<void> => {
  const sends = await kindleApi.listSends();
  if (!isCurrentKindleSends(session, generation)) return;

  setKindleSends(sends.items);
  setKindleRunning(sends.running);
  flush();
};

const clearSettingsState = (): void => {
  kindleSendsGeneration += 1;
  setSettings(null);
  setLoadingSettings(false);
  setSavingAction(null);
  setKindleSending(false);
  setKindleSends([]);
  setKindleRunning(false);
};

onSessionCleared(clearSettingsState);

export const toastSettingsError = (error: unknown): void => {
  showToast(errorText(error), 'error');
};

type ServiceToastKey =
  | 'settings.retentionSavedToast'
  | 'settings.browserlessSavedToast'
  | 'settings.browserlessTokenDeletedToast'
  | 'settings.browserlessDeletedToast'
  | 'settings.smtpSavedToast'
  | 'settings.smtpPasswordDeletedToast'
  | 'settings.smtpDeletedToast'
  | 'apiTokens.revokedToast';

export const commitServiceCall = async (
  call: () => Promise<void>,
  onSuccess: () => void,
  toastKey: ServiceToastKey
): Promise<void> => {
  const startSession = sessionGeneration();

  try {
    await call();
    if (sessionGeneration() !== startSession) return;

    onSuccess();
    showToast(t(toastKey), 'success');
  } catch (error) {
    if (sessionGeneration() === startSession) toastSettingsError(error);
  }
};

/** `settings.md:25`: only one save runs at a time; the guard never blocks Kindle sends. */
export const runSave = async <Result>(
  action: SavingAction,
  work: () => Promise<Result>
): Promise<Result | undefined> => {
  if (savingAction() !== null) return undefined;

  const startSession = sessionGeneration();
  setSavingAction(action);
  flush();

  try {
    return await work();
  } finally {
    if (sessionGeneration() === startSession) {
      setSavingAction(null);
      flush();
    }
  }
};
