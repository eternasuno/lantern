import type { JSX } from '@solidjs/web';
import { type Folder, foldersApi } from '../api';
import { t } from '../i18n';
import { showToast } from '../ui';
import { NameDialog } from './NameDialog';

export type FolderNameDialogProps = {
  opener?: HTMLElement;
  onClose: () => void;
} & (
  | { mode: 'create'; onSaved: (folder: Folder) => void }
  | {
      mode: 'rename';
      initialName: string;
      folderId: string;
      onSaved: () => void;
    }
);

/**
 * `folders.md`: create / rename folder share one name dialog.
 */
export function FolderNameDialog(props: FolderNameDialogProps): JSX.Element {
  return (
    <NameDialog
      opener={props.opener}
      title={dialogTitle(props.mode)}
      label={t('folders.folderNameLabel')}
      placeholder={t('folders.folderNamePlaceholder')}
      initialValue={props.mode === 'rename' ? props.initialName : ''}
      requiredError={t('errors.InvalidFolderName')}
      onSave={(name) => persistFolder(props, name)}
      onClose={props.onClose}
    />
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

  await foldersApi.rename(props.folderId, name);
  showToast(t('folders.renamedToast'), 'success');
  props.onClose();
  props.onSaved();
};
