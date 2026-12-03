import type { JSX } from '@solidjs/web';
import { createSignal } from 'solid-js';
import type { SavedPage } from '../api';
import { t } from '../i18n';
import { errorText } from '../state';
import { saveLinkToLater } from '../state/saved-page-create';
import { Dialog, Input } from '../ui';
import { createOpenReset } from './createOpenReset';
import { DialogActions } from './DialogActions';

interface AddLinkDialogProps {
  open: boolean;
  opener?: HTMLElement;
  onClose: () => void;
  onSaved: (page: SavedPage) => void;
}

const useAddLinkDialogForm = (props: AddLinkDialogProps) => {
  const [url, setUrl] = createSignal('');
  const [submitting, setSubmitting] = createSignal(false);
  const [error, setError] = createSignal<string | undefined>(undefined);

  createOpenReset(
    () => props.open,
    () => {
      setUrl('');
      setError(undefined);
      setSubmitting(false);
    }
  );

  const submit = async (event: SubmitEvent): Promise<void> => {
    event.preventDefault();
    if (submitting()) return;

    const target = url().trim();
    if (target.length === 0) return;

    setSubmitting(true);
    setError(undefined);

    try {
      const page = await saveLinkToLater(target);
      props.onClose();
      if (page) props.onSaved(page);
    } catch (err) {
      setError(errorText(err));
    } finally {
      setSubmitting(false);
    }
  };

  return { url, setUrl, submitting, error, submit };
};

/**
 * `SP-ADD-1`: adding a link checks duplicates by normalized URL on the server.
 * Success or a `409 SavedPageAlreadyExists` closes the dialog with a toast and stays put.
 */
export function AddLinkDialog(props: AddLinkDialogProps): JSX.Element {
  const form = useAddLinkDialogForm(props);

  return (
    <Dialog
      open={props.open}
      opener={props.opener}
      title={t('later.addLinkTitle')}
      closeLabel={t('common.close')}
      busy={form.submitting()}
      onClose={props.onClose}
    >
      <form
        class="flex flex-col gap-4"
        onSubmit={(event) => void form.submit(event)}
      >
        <Input
          type="url"
          required
          label={t('later.urlLabel')}
          placeholder={t('later.urlPlaceholder')}
          value={form.url()}
          disabled={form.submitting()}
          error={form.error()}
          onInput={(event) => form.setUrl(event.currentTarget.value)}
        />
        <DialogActions
          busy={form.submitting()}
          cancelLabel={t('common.cancel')}
          submitLabel={t(
            form.submitting() ? 'later.adding' : 'later.addSubmit'
          )}
          onCancel={props.onClose}
        />
      </form>
    </Dialog>
  );
}
