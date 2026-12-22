import type { JSX } from '@solidjs/web';
import { createSignal, untrack } from 'solid-js';
import { t } from '../i18n';
import { errorText } from '../state';
import { Dialog } from '../ui';
import { SingleFieldForm } from './SingleFieldForm';

interface NameDialogProps {
  opener?: HTMLElement;
  title: string;
  label: string;
  placeholder: string;
  initialValue: string;
  /** Shown when the trimmed value is empty. */
  requiredError: string;
  onSave: (value: string) => Promise<void>;
  onClose: () => void;
}

const useNameForm = (props: NameDialogProps) => {
  const [value, setValue] = createSignal(untrack(() => props.initialValue));
  const [submitting, setSubmitting] = createSignal(false);
  const [error, setError] = createSignal<string | undefined>(undefined);

  const submit = async (): Promise<void> => {
    if (submitting()) return;

    const trimmed = value().trim();
    if (trimmed.length === 0) {
      setError(props.requiredError);

      return;
    }

    setSubmitting(true);
    setError(undefined);

    try {
      await props.onSave(trimmed);
    } catch (err) {
      setError(errorText(err));
    } finally {
      setSubmitting(false);
    }
  };

  return { value, setValue, submitting, error, submit };
};

/** One required text field, shared by the folder and rename dialogs. */
export function NameDialog(props: NameDialogProps): JSX.Element {
  const form = useNameForm(props);

  return (
    <Dialog
      open={true}
      opener={props.opener}
      title={props.title}
      closeLabel={t('common.close')}
      busy={form.submitting()}
      onClose={props.onClose}
    >
      <SingleFieldForm
        type="text"
        label={props.label}
        placeholder={props.placeholder}
        value={form.value()}
        error={form.error()}
        onInput={form.setValue}
        busy={form.submitting()}
        submitLabel={t(form.submitting() ? 'common.saving' : 'common.save')}
        onSubmit={() => void form.submit()}
        onCancel={props.onClose}
      />
    </Dialog>
  );
}
