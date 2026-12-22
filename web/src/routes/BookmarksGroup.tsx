import type { JSX } from '@solidjs/web';
import { For, Show } from 'solid-js';
import { savedPagesApi } from '../api';
import { t } from '../i18n';
import {
  bookmarkImport,
  bookmarkImportSummary,
  importBookmarks,
  stopBookmarkImport,
} from '../state/saved-page-import';
import { Button, SettingsGroup, SettingsRow } from '../ui';

function runningImport() {
  const state = bookmarkImport();

  return state.status === 'running' ? state : undefined;
}

function finishedImport() {
  const state = bookmarkImport();

  return state.status === 'done' ? state : undefined;
}

function ImportProgress(): JSX.Element {
  return (
    <Show when={runningImport()}>
      {(run) => (
        <SettingsRow stacked>
          <div class="flex flex-wrap items-center gap-3">
            <div class="flex min-w-0 flex-1 basis-36 flex-col gap-2">
              <span class="text-sm tabular-nums">
                {t('settings.bookmarksProgress', {
                  current: run().current,
                  total: run().total,
                })}
              </span>
              <progress
                class="progress progress-primary w-full"
                aria-label={t('settings.bookmarksRunning')}
                value={run().current - 1}
                max={run().total}
              />
            </div>
            <Button
              variant="secondary"
              size="sm"
              disabled={run().stopping}
              onClick={stopBookmarkImport}
            >
              {run().stopping
                ? t('settings.bookmarksStopping')
                : t('settings.bookmarksStop')}
            </Button>
          </div>
        </SettingsRow>
      )}
    </Show>
  );
}

function ImportResult(): JSX.Element {
  return (
    <Show when={finishedImport()}>
      {(result) => (
        <SettingsRow stacked>
          <p class="text-sm">{bookmarkImportSummary(result())}</p>
          <Show when={result().failed.length > 0}>
            <ul class="mt-2 max-h-48 space-y-1 overflow-y-auto text-sm">
              <For each={result().failed}>
                {(url) => (
                  <li class="break-all">
                    <a
                      class="link"
                      href={url}
                      target="_blank"
                      rel="noopener noreferrer"
                    >
                      {url}
                    </a>
                  </li>
                )}
              </For>
            </ul>
          </Show>
        </SettingsRow>
      )}
    </Show>
  );
}

function announcement(): string {
  const state = bookmarkImport();
  if (state.status === 'none') return '';
  if (state.status === 'done') return bookmarkImportSummary(state);

  return state.stopping
    ? t('settings.bookmarksStopping')
    : t('settings.bookmarksRunning');
}

export function BookmarksGroup(): JSX.Element {
  let input: HTMLInputElement | undefined;

  return (
    <SettingsGroup title={t('settings.bookmarksHeading')}>
      <SettingsRow description={t('settings.bookmarksHint')}>
        <div class="flex flex-wrap items-center gap-2">
          <input
            ref={(element) => {
              input = element;
            }}
            type="file"
            accept=".html,.htm"
            class="hidden"
            onChange={(event) => {
              const file = event.currentTarget.files?.[0];
              event.currentTarget.value = '';
              if (file) void importBookmarks(file);
            }}
          />
          <Button
            variant="secondary"
            size="sm"
            disabled={!!runningImport()}
            onClick={() => input?.click()}
          >
            {t('settings.importBookmarks')}
          </Button>
          <a
            class="btn btn-secondary btn-sm"
            href={savedPagesApi.exportBookmarksUrl}
            download="saved-pages.html"
          >
            {t('settings.exportBookmarks')}
          </a>
          <span class="sr-only" role="status">
            {announcement()}
          </span>
        </div>
      </SettingsRow>
      <ImportProgress />
      <ImportResult />
    </SettingsGroup>
  );
}
