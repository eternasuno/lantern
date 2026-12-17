import type { JSX } from '@solidjs/web';
import { Show } from 'solid-js';
import { Button } from '../ui';
import { controlsDisabled } from './settingsHelpers';

type ServiceFooterProps = {
  secretConfigured: boolean | undefined;
  serviceConfigured: boolean;
  removeSecretLabel: string;
  clearLabel: string;
  confirmLabel: string;
  saveLabel: string;
  onRemoveSecret: () => void;
  onClear: () => void;
  pending: boolean;
};

function RemoveButton(props: {
  label: string;
  onClick: () => void;
}): JSX.Element {
  return (
    <Button
      variant="ghost"
      size="sm"
      class="text-error hover:bg-error/10"
      disabled={controlsDisabled()}
      onClick={props.onClick}
    >
      {props.label}
    </Button>
  );
}

export function ServiceFooter(props: ServiceFooterProps): JSX.Element {
  return (
    <>
      <Show when={props.secretConfigured}>
        <RemoveButton
          label={props.removeSecretLabel}
          onClick={props.onRemoveSecret}
        />
      </Show>
      <Show when={props.serviceConfigured}>
        <RemoveButton
          label={props.clearLabel}
          onClick={() => {
            if (window.confirm(props.confirmLabel)) props.onClear();
          }}
        />
      </Show>
      <Button
        type="submit"
        variant="primary"
        size="sm"
        class="ml-auto"
        loading={props.pending}
        disabled={controlsDisabled()}
      >
        {props.saveLabel}
      </Button>
    </>
  );
}
