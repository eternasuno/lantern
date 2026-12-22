import type { JSX } from '@solidjs/web';
import { savedPagesApi } from '../api';
import { t } from '../i18n';
import { bookmarkImport } from '../state/saved-page-import';
import { MenuDivider, MenuItem } from '../ui';

function exportBookmarks(): void {
  const link = document.createElement('a');
  link.href = savedPagesApi.exportBookmarksUrl;
  link.download = 'saved-pages.html';
  link.click();
}

function importLabel(): string {
  const state = bookmarkImport();
  if (state.status !== 'running') return t('library.importMenu');

  return t('settings.bookmarksProgress', {
    current: state.current,
    total: state.total,
  });
}

export function LaterMenuItems(props: {
  onRequestAddLink?: (opener?: HTMLButtonElement | MouseEvent) => void;
  onRequestImportBookmarks?: () => void;
}): JSX.Element {
  return (
    <>
      <MenuDivider />
      <MenuItem icon="plus" onSelect={props.onRequestAddLink}>
        {t('later.addLinkTitle')}
      </MenuItem>
      <MenuItem
        icon="arrow-up"
        disabled={bookmarkImport().status === 'running'}
        onSelect={props.onRequestImportBookmarks}
      >
        {importLabel()}
      </MenuItem>
      <MenuItem icon="arrow-down" onSelect={exportBookmarks}>
        {t('library.exportMenu')}
      </MenuItem>
    </>
  );
}
