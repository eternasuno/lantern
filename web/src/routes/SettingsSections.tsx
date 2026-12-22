import type { JSX } from '@solidjs/web';
import { createUniqueId } from 'solid-js';
import { feedsApi } from '../api';
import { t } from '../i18n';
import { parseRetentionDraft, saveRetention, savingAction } from '../state';
import { Button, Input, SettingsGroup, SettingsRow } from '../ui';
import { BookmarksGroup } from './BookmarksGroup';
import { useOpmlImport } from './importOpml';
import { controlsDisabled, type SettingsDraftProps } from './settingsHelpers';

function RetentionGroup(props: SettingsDraftProps): JSX.Element {
  const inputId = createUniqueId();

  return (
    <SettingsGroup
      title={t('settings.retentionHeading')}
      footer={
        <Button
          variant="primary"
          size="sm"
          loading={savingAction() === 'retention'}
          disabled={
            controlsDisabled() ||
            parseRetentionDraft(props.drafts.retention) === undefined
          }
          onClick={() => void saveRetention(props.drafts.retention)}
        >
          {t('settings.saveArticles')}
        </Button>
      }
    >
      <SettingsRow
        label={t('settings.retentionLabel')}
        labelFor={inputId}
        description={t('settings.retentionHint')}
      >
        <Input
          id={inputId}
          name="retention"
          type="text"
          inputmode="numeric"
          containerClass="sm:w-28"
          class="tabular-nums"
          value={props.drafts.retention}
          disabled={controlsDisabled()}
          onInput={(event) => {
            const retention = event.currentTarget.value;
            props.setDrafts((draft) => {
              draft.retention = retention;
            });
          }}
        />
      </SettingsRow>
    </SettingsGroup>
  );
}

function OpmlGroup(): JSX.Element {
  const opml = useOpmlImport();

  return (
    <SettingsGroup title={t('settings.opmlHeading')}>
      <SettingsRow description={t('settings.opmlHint')}>
        <div class="flex flex-wrap items-center gap-2">
          <input
            ref={opml.inputRef}
            type="file"
            accept=".opml,.xml,text/xml,application/xml"
            class="hidden"
            onChange={opml.onChange}
          />
          <Button variant="secondary" size="sm" onClick={opml.openPicker}>
            {t('library.importOpml')}
          </Button>
          <a
            class="btn btn-secondary btn-sm"
            href={feedsApi.exportOpmlUrl}
            download="subscriptions.opml"
          >
            {t('library.exportOpml')}
          </a>
        </div>
      </SettingsRow>
    </SettingsGroup>
  );
}

/** `settings.md:18`: articles & subscriptions: retention, OPML, and bookmark import/export. */
export function ArticlesSection(props: SettingsDraftProps): JSX.Element {
  return (
    <div class="flex flex-col gap-6">
      <RetentionGroup drafts={props.drafts} setDrafts={props.setDrafts} />
      <OpmlGroup />
      <BookmarksGroup />
    </div>
  );
}
