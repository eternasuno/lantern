import type { JSX } from '@solidjs/web';
import { For } from 'solid-js';
import { t } from '../i18n';
import { SHEET_CLASSES } from '../ui';
import {
  SETTINGS_CONTENT_CLASSES,
  SETTINGS_SHEET_FRAME_CLASSES,
  SETTINGS_SHELL_CLASSES,
} from './SettingsPage';

const NAV_LABEL_WIDTHS = ['w-8', 'w-20', 'w-12', 'w-16', 'w-14'];
const INTERFACE_LABEL_WIDTHS = ['w-8', 'w-8'];
const READING_LABEL_WIDTHS = ['w-8', 'w-14', 'w-8', 'w-14'];

function NavSkeleton(): JSX.Element {
  return (
    <div class="shrink-0 px-3" aria-hidden="true">
      <div class="flex min-h-13 items-center gap-1 md:flex-col md:items-start md:gap-4 md:pb-3">
        <div class="flex h-8 items-center px-2 md:mt-2">
          <div class="skeleton size-6 rounded-field md:h-4 md:w-24" />
        </div>
        <div class="flex h-7 items-center md:px-2">
          <div class="skeleton h-5 w-12" />
        </div>
      </div>
      <div class="flex gap-1 overflow-hidden max-md:pb-2 md:flex-col md:gap-0.5">
        <For each={NAV_LABEL_WIDTHS}>
          {(width) => (
            <div class="flex h-10 shrink-0 items-center gap-2.5 px-3 md:h-9 md:px-2">
              <div class="skeleton size-4.5 rounded-full max-md:hidden" />
              <div class={['skeleton h-3.5', width]} />
            </div>
          )}
        </For>
      </div>
    </div>
  );
}

function GroupSkeleton(props: {
  labelWidths: Array<string>;
  children?: JSX.Element;
}): JSX.Element {
  return (
    <div>
      <div class="flex h-9 items-start pt-1">
        <div class="skeleton h-4 w-16" />
      </div>
      <div class="divide-y divide-base-300/60 border-y border-base-300">
        {props.children}
        <For each={props.labelWidths}>
          {(width) => (
            <div class="flex flex-col gap-3 py-3 sm:flex-row sm:items-center sm:justify-between">
              <div class="flex h-5 items-center">
                <div class={['skeleton h-3.5', width]} />
              </div>
              <div class="skeleton h-10 w-44 rounded-field" />
            </div>
          )}
        </For>
      </div>
    </div>
  );
}

/** Settings-shaped placeholder shown while the session is first verified (`AC-AUTH-4`). */
export function SettingsSkeleton(): JSX.Element {
  return (
    <div
      role="status"
      aria-label={t('common.checkingSession')}
      class={SETTINGS_SHELL_CLASSES}
    >
      <NavSkeleton />
      <div class={SETTINGS_SHEET_FRAME_CLASSES} aria-hidden="true">
        <div class={[SHEET_CLASSES, 'min-w-0 flex-1 overflow-hidden']}>
          <div class={SETTINGS_CONTENT_CLASSES}>
            <div class="skeleton h-8 w-20" />
            <div class="skeleton mt-2.5 h-3.5 w-64 max-w-full" />
            <div class="mt-9 flex flex-col gap-10">
              <GroupSkeleton labelWidths={INTERFACE_LABEL_WIDTHS} />
              <GroupSkeleton labelWidths={READING_LABEL_WIDTHS}>
                <div class="skeleton my-4 h-30 rounded-box sm:h-22.5" />
              </GroupSkeleton>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
