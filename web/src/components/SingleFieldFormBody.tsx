import type { JSX } from '@solidjs/web';
import { t } from '../i18n';
import { Input } from '../ui';
import { DialogActions } from './DialogActions';

interface SingleFieldFormBodyProps {
  type: 'text' | 'url';
  label: string;
  placeholder: string;
  value: string;
  error?: string;
  busy: boolean;
  onInput: (value: string) => void;
  submitLabel: string;
  onCancel: () => void;
  inputRef?: (element: HTMLInputElement) => void;
  submitLoading?: boolean;
}

export function SingleFieldFormBody(
  props: SingleFieldFormBodyProps
): JSX.Element {
  return (
    <>
      <Input
        ref={(element) => props.inputRef?.(element)}
        type={props.type}
        required
        label={props.label}
        placeholder={props.placeholder}
        value={props.value}
        disabled={props.busy}
        error={props.error}
        onInput={(event) => props.onInput(event.currentTarget.value)}
      />
      <DialogActions
        busy={props.busy}
        cancelLabel={t('common.cancel')}
        submitLabel={props.submitLabel}
        submitLoading={props.submitLoading}
        onCancel={props.onCancel}
      />
    </>
  );
}
