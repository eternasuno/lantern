import type { JSX } from '@solidjs/web';
import { feedsApi } from '../api';
import { t } from '../i18n';
import { parseRetentionDraft, saveRetention } from '../state';
import { Button, Input, SettingsGroup, SettingsRow } from '../ui';
import { BookmarksGroup } from './BookmarksGroup';
import { useOpmlImport } from './importOpml';
import { SaveActions } from './SaveActions';
import { controlsDisabled, type SettingsDraftProps } from './settingsHelpers';

function RetentionGroup(props: SettingsDraftProps): JSX.Element {
  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        void saveRetention(props.drafts.retention);
      }}
    >
      <SettingsGroup
        title={t('settings.retentionHeading')}
        footer={
          <SaveActions
            group="retention"
            label={t('settings.saveArticles')}
            invalid={parseRetentionDraft(props.drafts.retention) === undefined}
            drafts={props.drafts}
            setDrafts={props.setDrafts}
          />
        }
      >
        <Input
          layout="row"
          label={t('settings.retentionLabel')}
          hint={t('settings.retentionHint')}
          name="retention"
          type="text"
          inputmode="numeric"
          class="max-w-28 tabular-nums"
          value={props.drafts.retention}
          disabled={controlsDisabled()}
          onInput={(event) => {
            const retention = event.currentTarget.value;
            props.setDrafts((draft) => {
              draft.retention = retention;
            });
          }}
        />
      </SettingsGroup>
    </form>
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
    <>
      <RetentionGroup drafts={props.drafts} setDrafts={props.setDrafts} />
      <OpmlGroup />
      <BookmarksGroup />
    </>
  );
}
