/**
 * Kindle delivery state (`SET-KINDLE-1`, `KD-SEND-1`, `KD-LOG-1`): the Kindle section save and
 * manual sends.
 */

import { flush, type StoreSetter } from 'solid-js';
import type { KindleSettings, KindleSettingsView, Settings } from '../api';
import { errorCodeOf, kindleApi, settingsApi } from '../api';
import { t, translateErrorCode } from '../i18n';
import { showToast } from '../ui';
import { sessionGeneration } from './session';
import type { SettingsDrafts } from './settings-store';
import {
  fetchKindleSends,
  kindleSending,
  nextKindleSendsGeneration,
  runSave,
  setKindleRunning,
  setKindleSending,
  setKindleSends,
  setSettings,
  settings,
  toastSettingsError,
} from './settings-store';

/** The timezone belongs to the schedule, so it is sent only while scheduled sending is enabled. */
const kindleSettingsOf = (drafts: SettingsDrafts): KindleSettings => {
  const kindleEmail = drafts.kindleEmail.trim();
  const language = drafts.kindleLanguage;

  return drafts.scheduleEnabled
    ? {
        kindleEmail,
        language,
        schedule: {
          hour: drafts.scheduleHour,
          minute: drafts.scheduleMinute,
          timezone: drafts.timezone,
        },
      }
    : { kindleEmail, language };
};

const isSameSchedule = (a: KindleSettings, b: KindleSettings): boolean =>
  a.schedule?.hour === b.schedule?.hour &&
  a.schedule?.minute === b.schedule?.minute &&
  a.schedule?.timezone === b.schedule?.timezone;

/** `nextSendAt` is server-computed, so it survives only when the schedule is unchanged. */
const fallbackKindle = (
  input: KindleSettings,
  previous: Settings['kindle']
): KindleSettingsView =>
  previous?.nextSendAt !== undefined && isSameSchedule(input, previous)
    ? { ...input, nextSendAt: previous.nextSendAt }
    : { ...input };

const fetchSavedKindle = async (
  input: KindleSettings,
  previous: Settings['kindle']
): Promise<KindleSettingsView> => {
  try {
    const refreshed = await settingsApi.get();

    return refreshed.kindle ?? fallbackKindle(input, previous);
  } catch {
    return fallbackKindle(input, previous);
  }
};

const applySavedKindle = (
  kindle: KindleSettingsView,
  input: KindleSettings,
  setDrafts: StoreSetter<SettingsDrafts>
): void => {
  const current = settings();
  if (current !== null) setSettings({ ...current, kindle });
  setDrafts((draft) => ({ ...draft, kindleEmail: input.kindleEmail }));
  showToast(t('settings.kindleSavedToast'), 'success');
};

const performKindleSave = async (
  loaded: Settings,
  drafts: SettingsDrafts,
  setDrafts: StoreSetter<SettingsDrafts>
): Promise<void> => {
  const startSession = sessionGeneration();
  const input = kindleSettingsOf(drafts);

  try {
    await settingsApi.updateKindle(input);
    if (sessionGeneration() !== startSession) return;

    const kindle = await fetchSavedKindle(input, loaded.kindle);
    if (sessionGeneration() !== startSession) return;

    applySavedKindle(kindle, input, setDrafts);
  } catch (error) {
    if (sessionGeneration() === startSession) toastSettingsError(error);
  }
};

export const saveKindle = (
  drafts: SettingsDrafts,
  setDrafts: StoreSetter<SettingsDrafts>
): Promise<void> =>
  runSave('kindle', async () => {
    const loaded = settings();
    if (loaded !== null) await performKindleSave(loaded, drafts, setDrafts);
  });

/** `KD-SEND-1` / `KD-LOG-1`: re-reads the running state and history once, without polling. */
export const refreshKindleSends = async (): Promise<void> => {
  const startSession = sessionGeneration();
  const startGeneration = nextKindleSendsGeneration();

  try {
    await fetchKindleSends(startSession, startGeneration);
  } catch {
    // The button state is derived from `running`; keep the previous snapshot on failure.
  }
};

const handleKindleSendError = async (
  error: unknown,
  startSession: number
): Promise<void> => {
  if (sessionGeneration() !== startSession) return;

  const code = errorCodeOf(error);
  if (code === 'KindleSendInProgress') await refreshKindleSends();
  if (sessionGeneration() === startSession) {
    showToast(translateErrorCode(code), 'error');
  }
};

/**
 * `KD-SEND-1`: enqueueing is independent of the save guard; a `409` re-syncs the running state once
 * from `GET /api/kindle/sends` instead of polling.
 */
export const triggerKindleSend = async (): Promise<void> => {
  if (kindleSending()) return;

  const startSession = sessionGeneration();
  setKindleSending(true);
  flush();

  try {
    const record = await kindleApi.sendNow();
    if (sessionGeneration() !== startSession) return;

    setKindleSends((current) =>
      [record, ...current.filter((send) => send.id !== record.id)].slice(0, 20)
    );
    setKindleRunning(record.status === 'running');
    showToast(t('kindle.queuedToast'), 'success');
    // A history request that started before the send may miss it, so this one replaces it.
    void refreshKindleSends();
  } catch (error) {
    return handleKindleSendError(error, startSession);
  } finally {
    if (sessionGeneration() === startSession) {
      setKindleSending(false);
      flush();
    }
  }
};
