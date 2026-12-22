import type { JSX } from '@solidjs/web';
import { For } from 'solid-js';
import { feedsApi } from '../api';
import { t } from '../i18n';
import { folders } from '../state';
import { Icon, Menu, MenuItem } from '../ui';
import { FeedRow } from './FeedRow';
import { FolderRow } from './FolderRow';
import { createFeedRowPlacement } from './feedRowPlacement';
import type { SidebarProps } from './sidebarProps';

/** `FD-FOLDER-5`, `FD-OPML-1`, `FD-OPML-2`: the feeds section, its folders, and top-level feeds. */
export function SidebarFeedTree(props: { state: SidebarProps }): JSX.Element {
  let tree: HTMLDivElement | undefined;
  const placement = createFeedRowPlacement(() => tree);

  return (
    <>
      <FeedTreeHeader state={props.state} />
      <div
        ref={(el) => {
          tree = el;
        }}
        class="flex flex-col gap-0.5 pb-2"
      >
        {/* `FD-FOLDER-5`: folders render in the server's UTF-8 byte order. */}
        <For each={folders()} keyed={(folder) => folder.id}>
          {(folder) => (
            <FolderRow
              folder={folder()}
              state={props.state}
              placement={placement}
            />
          )}
        </For>
        <For each={placement.rows(null)} keyed={(feed) => feed.id}>
          {(feed) => (
            <FeedRow feed={feed()} state={props.state} placement={placement} />
          )}
        </For>
      </div>
    </>
  );
}

function FeedTreeHeader(props: { state: SidebarProps }): JSX.Element {
  return (
    <div class="mt-3 flex items-center justify-between gap-2 pr-1 pl-2">
      <h2 class="text-xs font-semibold tracking-wider text-base-content/50 uppercase">
        {t('library.feedsSection')}
      </h2>
      <div class="flex items-center gap-0.5">
        <button
          type="button"
          class="btn btn-ghost btn-xs btn-square max-md:size-10"
          aria-label={t('library.addFeed')}
          title={t('library.addFeed')}
          onClick={props.state.onRequestAddFeed}
        >
          <Icon name="plus" size={16} />
        </button>
        <Menu label={t('library.moreActions')} triggerClass="btn-xs">
          <MenuItem onSelect={props.state.onRequestImportOpml}>
            {t('library.importMenu')}
          </MenuItem>
          <MenuItem
            onSelect={() => window.location.assign(feedsApi.exportOpmlUrl)}
          >
            {t('library.exportMenu')}
          </MenuItem>
        </Menu>
      </div>
    </div>
  );
}
