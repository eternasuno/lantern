import type { JSX } from '@solidjs/web';
import { t } from '../i18n';
import { renameFeed, renameSavedPage } from '../state';
import { NameDialog } from './NameDialog';

export interface RenameTarget {
  kind: 'feed' | 'later';
  id: string;
  title: string;
}

/** `FD-TITLE-1`, `SP-TITLE-1`: changes the stored title of a feed or saved page. */
export function RenameDialog(props: {
  target: RenameTarget;
  opener?: HTMLElement;
  onClose: () => void;
}): JSX.Element {
  const save = async (title: string): Promise<void> => {
    const { kind, id } = props.target;
    await (kind === 'feed'
      ? renameFeed(id, title)
      : renameSavedPage(id, title));
    props.onClose();
  };

  return (
    <NameDialog
      opener={props.opener}
      title={t(
        props.target.kind === 'feed' ? 'rename.feedTitle' : 'rename.pageTitle'
      )}
      label={t('rename.titleLabel')}
      placeholder={t('rename.titleLabel')}
      initialValue={props.target.title}
      requiredError={t('errors.InvalidTitle')}
      onSave={save}
      onClose={props.onClose}
    />
  );
}
