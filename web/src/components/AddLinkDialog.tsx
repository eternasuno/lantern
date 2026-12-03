import type { JSX } from '@solidjs/web';
import { createSignal } from 'solid-js';
import type { SavedPage } from '../api';
import { t } from '../i18n';
import { errorText } from '../state';
import { createOrFindSavedPage } from '../state/saved-page-create';
import { Dialog, Input, showToast } from '../ui';
import { createOpenReset } from './createOpenReset';
import { DialogActions } from './DialogActions';

interface AddLinkDialogProps {
  open: boolean;
  opener?: HTMLElement;
  onClose: () => void;
  onSaved: (page: SavedPage) => void;
  onDuplicateFound: (page: SavedPage) => void;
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
      const { page, created } = await createOrFindSavedPage(target);
      finishAddLink(props, page, created);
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
 * A `409 SavedPageAlreadyExists` opens the existing page instead of erroring.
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

const finishAddLink = (
  props: AddLinkDialogProps,
  page: SavedPage,
  created: boolean
): void => {
  if (created) showToast(t('later.addedToast'), 'success');
  props.onClose();
  if (created) props.onSaved(page);
  else props.onDuplicateFound(page);
};
