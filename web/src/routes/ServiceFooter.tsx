import type { JSX } from '@solidjs/web';
import { Show } from 'solid-js';
import { Button } from '../ui';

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
  disabled: boolean;
};

function RemoveButton(props: {
  label: string;
  disabled: boolean;
  onClick: () => void;
}): JSX.Element {
  return (
    <Button
      variant="ghost"
      size="sm"
      class="text-error hover:bg-error/10"
      disabled={props.disabled}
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
          disabled={props.disabled}
          onClick={props.onRemoveSecret}
        />
      </Show>
      <Show when={props.serviceConfigured}>
        <RemoveButton
          label={props.clearLabel}
          disabled={props.disabled}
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
        disabled={props.disabled}
      >
        {props.saveLabel}
      </Button>
    </>
  );
}
