import type { JSX } from '@solidjs/web';
import { For, Show } from 'solid-js';
import type { Feed } from '../api';
import { t } from '../i18n';
import { folders } from '../state';
import { MenuCheckbox, MenuDivider, MenuItem } from '../ui';
import { BackHeader } from './BackHeader';

/** `FD-MOVE-1`: in-menu folder picker with a back header and a new-folder entry. */
export function FeedMoveSubpanel(props: {
  feed: Feed;
  onBack: () => void;
  onMove: (feed: Feed, folderId: string | null) => Promise<void>;
  onRequestNewFolder: (feed: Feed, opener?: HTMLElement) => void;
}): JSX.Element {
  return (
    <>
      <BackHeader label={t('feeds.moveTo')} onBack={props.onBack} />
      <MenuDivider />
      <For each={folders()} keyed={(folder) => folder.id}>
        {(folder) => (
          <MenuCheckbox
            icon="folder"
            checked={props.feed.folderId === folder().id}
            onSelect={() =>
              void props.onMove(
                props.feed,
                props.feed.folderId === folder().id ? null : folder().id
              )
            }
          >
            {folder().name}
          </MenuCheckbox>
        )}
      </For>
      <Show when={folders().length > 0}>
        <MenuDivider />
      </Show>
      <MenuItem
        icon="plus"
        onSelect={props.onRequestNewFolder.bind(undefined, props.feed)}
      >
        {t('library.newFolder')}
      </MenuItem>
    </>
  );
}
