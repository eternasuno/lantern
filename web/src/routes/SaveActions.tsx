import type { JSX } from '@solidjs/web';
import { Show } from 'solid-js';
import { t } from '../i18n';
import {
  type DraftGroup,
  isGroupDirty,
  resetGroupDraft,
  savingAction,
} from '../state';
import { Button } from '../ui';
import { controlsDisabled, type SettingsDraftProps } from './settingsHelpers';

/** Submit button of one draft group; it is emphasized, with a way back, only while edited. */
export function SaveActions(
  props: SettingsDraftProps & {
    group: DraftGroup;
    label: string;
    invalid?: boolean;
  }
): JSX.Element {
  const dirty = (): boolean => isGroupDirty(props.group, props.drafts);

  return (
    <>
      <Show when={dirty()}>
        <span class="text-xs text-base-content/70">
          {t('settings.unsaved')}
        </span>
        <Button
          size="sm"
          disabled={controlsDisabled()}
          onClick={(event) => {
            const { form } = event.currentTarget;
            resetGroupDraft(props.group, props.setDrafts);
            form
              ?.querySelector<HTMLButtonElement>('button[type="submit"]')
              ?.focus();
          }}
        >
          {t('settings.discard')}
        </Button>
      </Show>
      <Button
        type="submit"
        variant={dirty() ? 'primary' : 'secondary'}
        size="sm"
        loading={savingAction() === props.group}
        disabled={controlsDisabled() || props.invalid}
      >
        {props.label}
      </Button>
    </>
  );
}

export function RemoveButton(props: {
  label: string;
  class?: string;
  onClick: () => void;
}): JSX.Element {
  return (
    <Button
      size="sm"
      class={`-ml-3 text-error hover:bg-error/10 ${props.class ?? ''}`}
      disabled={controlsDisabled()}
      onClick={props.onClick}
    >
      {props.label}
    </Button>
  );
}
