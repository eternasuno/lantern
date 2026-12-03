import type { JSX } from '@solidjs/web';
import { createSignal, untrack } from 'solid-js';
import { type Folder, foldersApi } from '../api';
import { t } from '../i18n';
import { errorText } from '../state';
import { Dialog, Input, showToast } from '../ui';
import { DialogActions } from './DialogActions';

export interface FolderNameDialogProps {
  mode: 'create' | 'rename';
  opener?: HTMLElement;
  initialName?: string;
  folderId?: string;
  onClose: () => void;
  onSaved: (folder?: Folder) => void;
}

const useFolderNameDialogForm = (props: FolderNameDialogProps) => {
  const [name, setName] = createSignal(untrack(() => props.initialName ?? ''));
  const [submitting, setSubmitting] = createSignal(false);
  const [error, setError] = createSignal<string | undefined>(undefined);

  const submit = async (event: SubmitEvent): Promise<void> => {
    event.preventDefault();
    if (submitting()) return;

    const trimmedName = name().trim();
    if (trimmedName.length === 0) {
      setError(t('errors.InvalidFolderName'));

      return;
    }

    if (props.mode === 'rename' && !props.folderId) {
      setError(t('errors.FolderNotFound'));

      return;
    }

    setSubmitting(true);
    setError(undefined);

    try {
      await persistFolder(props, trimmedName);
    } catch (err) {
      setError(errorText(err));
    } finally {
      setSubmitting(false);
    }
  };

  return { name, setName, submitting, error, submit };
};

/**
 * `folders.md`: create / rename folder share one name dialog.
 */
export function FolderNameDialog(props: FolderNameDialogProps): JSX.Element {
  const form = useFolderNameDialogForm(props);

  return (
    <Dialog
      open={true}
      opener={props.opener}
      title={dialogTitle(props.mode)}
      closeLabel={t('common.close')}
      busy={form.submitting()}
      onClose={props.onClose}
    >
      <form
        class="flex flex-col gap-4"
        onSubmit={(event) => void form.submit(event)}
      >
        <Input
          type="text"
          required
          label={t('folders.folderNameLabel')}
          placeholder={t('folders.folderNamePlaceholder')}
          value={form.name()}
          disabled={form.submitting()}
          error={form.error()}
          onInput={(event) => form.setName(event.currentTarget.value)}
        />
        <DialogActions
          busy={form.submitting()}
          cancelLabel={t('common.cancel')}
          submitLabel={t(
            form.submitting() ? 'folders.savingFolder' : 'folders.saveFolder'
          )}
          onCancel={props.onClose}
        />
      </form>
    </Dialog>
  );
}

const dialogTitle = (mode: FolderNameDialogProps['mode']): string =>
  t(mode === 'create' ? 'folders.newFolderTitle' : 'folders.renameFolderTitle');

const persistFolder = async (
  props: FolderNameDialogProps,
  name: string
): Promise<void> => {
  if (props.mode === 'create') {
    const folder = await foldersApi.create(name);
    showToast(t('folders.createdToast'), 'success');
    props.onClose();
    props.onSaved(folder);

    return;
  }

  await foldersApi.rename(props.folderId ?? '', name);
  showToast(t('folders.renamedToast'), 'success');
  props.onClose();
  props.onSaved();
};
