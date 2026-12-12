/**
 * Settings state (`SET-VAL-1`, `SET-VAL-2`, `SET-VAL-3`): loaded settings, dirty tracking,
 * derived service availability, and the retention save. External services live in
 * `settings-services.ts`; Kindle delivery lives in `settings-kindle.ts`.
 */

import { flush, type StoreSetter } from 'solid-js';
import type { Settings } from '../api';
import { settingsApi } from '../api';
import { sessionGeneration } from './session';
import type { SettingsDrafts, SettingsSection } from './settings-store';
import {
  browserlessDraftsOf,
  commitServiceCall,
  fetchKindleSends,
  kindleDraftsOf,
  loadingSettings,
  nextKindleSendsGeneration,
  runSave,
  savingAction,
  setLoadingSettings,
  setSettings,
  settings,
  smtpDraftsOf,
} from './settings-store';

export type { SettingsDrafts, SettingsSection } from './settings-store';
export {
  clearSecretDrafts,
  draftsFromSettings,
  kindleRunning,
  kindleSending,
  kindleSends,
  savingAction,
  settings,
} from './settings-store';

const sectionDraftPatch = (
  section: Exclude<SettingsSection, 'api'>,
  loaded: Settings
): Partial<SettingsDrafts> => {
  switch (section) {
    case 'articles':
      return { retention: String(loaded.retention) };
    case 'kindle':
      return kindleDraftsOf(loaded.kindle);
    case 'services':
      return {
        ...browserlessDraftsOf(loaded.browserless),
        ...smtpDraftsOf(loaded.smtp),
      };
  }
};

/**
 * `settings.md:25`: discards an unsaved section draft, restoring it from the saved settings before
 * the user switches sections.
 */
export const resetSectionDraft = (
  section: SettingsSection,
  setDrafts: StoreSetter<SettingsDrafts>,
  loaded: Settings | null
): void => {
  if (loaded === null || section === 'api') return;

  const patch = sectionDraftPatch(section, loaded);
  setDrafts((draft) => ({ ...draft, ...patch }));
  flush();
};

const browserlessDirty = (
  drafts: SettingsDrafts,
  browserless: Settings['browserless'] | undefined
): boolean => {
  const saved = browserlessDraftsOf(browserless);

  return (
    drafts.browserlessUrl !== saved.browserlessUrl ||
    drafts.browserlessResidentialProxy !== saved.browserlessResidentialProxy ||
    drafts.browserlessToken.trim().length > 0
  );
};

const smtpDirty = (
  drafts: SettingsDrafts,
  smtp: Settings['smtp'] | undefined
): boolean => {
  const saved = smtpDraftsOf(smtp);

  return (
    drafts.smtpSenderEmail !== saved.smtpSenderEmail ||
    drafts.smtpHost !== saved.smtpHost ||
    drafts.smtpPort !== saved.smtpPort ||
    drafts.smtpSecurity !== saved.smtpSecurity ||
    drafts.smtpUser !== saved.smtpUser ||
    drafts.smtpPassword.trim().length > 0
  );
};

const servicesDirty = (drafts: SettingsDrafts, loaded: Settings): boolean =>
  browserlessDirty(drafts, loaded.browserless) ||
  smtpDirty(drafts, loaded.smtp);

/** The schedule time and timezone only count while scheduled sending is enabled. */
const kindleDirty = (
  drafts: SettingsDrafts,
  kindle: Settings['kindle'] | undefined
): boolean => {
  const saved = kindleDraftsOf(kindle);
  if (
    drafts.kindleEmail !== saved.kindleEmail ||
    drafts.kindleLanguage !== saved.kindleLanguage ||
    drafts.scheduleEnabled !== saved.scheduleEnabled
  ) {
    return true;
  }

  return (
    drafts.scheduleEnabled &&
    (drafts.scheduleHour !== saved.scheduleHour ||
      drafts.scheduleMinute !== saved.scheduleMinute ||
      drafts.timezone !== saved.timezone)
  );
};

/** `settings.md:25`: unsaved changes guard section switches and leaving `/settings`. */
export const isSectionDirty = (
  section: SettingsSection,
  drafts: SettingsDrafts,
  loaded: Settings | null = settings()
): boolean => {
  if (loaded === null) return false;

  switch (section) {
    case 'articles':
      return parseRetentionDraft(drafts.retention) !== loaded.retention;
    case 'kindle':
      return kindleDirty(drafts, loaded.kindle);
    case 'services':
      return servicesDirty(drafts, loaded);
    case 'api':
      return false;
  }
};

export const hasAnyUnsavedChanges = (
  drafts: SettingsDrafts,
  loaded: Settings | null = settings()
): boolean =>
  isSectionDirty('articles', drafts, loaded) ||
  isSectionDirty('kindle', drafts, loaded) ||
  isSectionDirty('services', drafts, loaded);

export const isSaving = (): boolean => savingAction() !== null;

export const isSettingsReady = (): boolean =>
  settings() !== null && !loadingSettings();

export const isSmtpConfigured = (): boolean => settings()?.smtp !== undefined;

export const canSendToKindle = (): boolean =>
  isSmtpConfigured() && settings()?.kindle !== undefined;

export const parseRetentionDraft = (draft: string): number | undefined => {
  const text = draft.trim();
  if (!/^\d+$/.test(text)) return undefined;

  const retention = Number(text);
  return retention >= 1 && retention <= 10000 ? retention : undefined;
};

export const saveRetention = (draft: string): Promise<void> =>
  runSave('retention', async () => {
    if (settings() === null) return;

    const retention = parseRetentionDraft(draft);
    if (retention === undefined) return;

    await commitServiceCall(
      () => settingsApi.updateRetention(retention),
      () => {
        const current = settings();
        if (current !== null) setSettings({ ...current, retention });
      },
      'settings.retentionSavedToast'
    );
  });

let loadGeneration = 0;

/** Loads settings and the recent Kindle send history (`KD-LOG-1`). */
export const loadSettings = async (
  onLoaded?: (loaded: Settings) => void
): Promise<void> => {
  const startSession = sessionGeneration();
  loadGeneration += 1;
  const startLoad = loadGeneration;
  const startSendsGeneration = nextKindleSendsGeneration();

  setLoadingSettings(true);

  let loaded: Settings;
  try {
    loaded = await settingsApi.get();
  } finally {
    if (loadGeneration === startLoad && sessionGeneration() === startSession) {
      setLoadingSettings(false);
      flush();
    }
  }

  if (sessionGeneration() !== startSession || loadGeneration !== startLoad) {
    return;
  }

  setSettings(loaded);
  onLoaded?.(loaded);
  flush();

  await fetchKindleSends(startSession, startSendsGeneration);
};
