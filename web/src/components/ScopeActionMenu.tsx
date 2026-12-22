import type { JSX } from '@solidjs/web';
import { createSignal, Match, Show, Switch } from 'solid-js';
import type { Feed } from '../api';
import { t } from '../i18n';
import { changeFeedOrder, type LibraryScope } from '../state';
import { Menu, MenuCheckbox, MenuDivider, MenuItem } from '../ui';
import { FeedMoveSubpanel } from './FeedMoveSubpanel';
import { FeedReaderModeSubpanel } from './FeedReaderModeSubpanel';
import { LaterMenuItems } from './LaterMenuItems';
import { ScopeMenuItems } from './ScopeRow';

interface ScopeActionMenuProps {
  scope: LibraryScope;
  feed: Feed | null;
  triggerClass: string;
  onRequestImportBookmarks?: () => void;
  onRequestAddLink?: (opener?: HTMLButtonElement | MouseEvent) => void;
  onMoveFeed: (feed: Feed, folderId: string | null) => Promise<void>;
  onRequestNewFolder: (feed: Feed, opener?: HTMLElement) => void;
  onRequestRenameFeed: (feed: Feed, opener?: HTMLElement) => void;
  onDeleteFeed: (feed: Feed) => void;
}

export function ScopeActionMenu(props: ScopeActionMenuProps): JSX.Element {
  const [panel, setPanel] = createSignal<'main' | 'move' | 'mode'>('main');
  const back = () => setPanel('main');

  return (
    <Menu
      label={t('library.moreActions')}
      triggerClass={props.triggerClass}
      onClose={back}
    >
      <Switch
        fallback={
          <MainItems
            menu={props}
            onMove={() => setPanel('move')}
            onMode={() => setPanel('mode')}
          />
        }
      >
        <Match when={panel() === 'move' && props.feed}>
          {(feed) => (
            <FeedMoveSubpanel
              feed={feed()}
              onBack={back}
              onMove={props.onMoveFeed}
              onRequestNewFolder={props.onRequestNewFolder}
            />
          )}
        </Match>
        <Match when={panel() === 'mode' && props.feed}>
          {(feed) => <FeedReaderModeSubpanel feed={feed()} onBack={back} />}
        </Match>
      </Switch>
    </Menu>
  );
}

function MainItems(props: {
  menu: ScopeActionMenuProps;
  onMove: () => void;
  onMode: () => void;
}): JSX.Element {
  return (
    <>
      <ScopeMenuItems scope={props.menu.scope} />
      <Show when={props.menu.scope.kind === 'later'}>
        <LaterMenuItems
          onRequestAddLink={props.menu.onRequestAddLink}
          onRequestImportBookmarks={props.menu.onRequestImportBookmarks}
        />
      </Show>
      <Show when={props.menu.feed}>
        {(feed) => (
          <>
            <MenuDivider />
            <ListOrderCheckbox feed={feed()} />
            <MenuDivider />
            <MenuItem submenu icon="folder" onSelect={props.onMove}>
              {t('feeds.moveTo')}
            </MenuItem>
            <MenuItem submenu icon="layout" onSelect={props.onMode}>
              {t('feeds.defaultDisplay')}
            </MenuItem>
            <MenuItem
              icon="pencil"
              onSelect={(trigger) =>
                props.menu.onRequestRenameFeed(feed(), trigger)
              }
            >
              {t('rename.menuItem')}
            </MenuItem>
            <MenuItem
              danger
              icon="trash"
              onSelect={() => props.menu.onDeleteFeed(feed())}
            >
              {t('feeds.deleteFeedMenu')}
            </MenuItem>
          </>
        )}
      </Show>
    </>
  );
}

/** `FD-PREF-1`: stores the list order for a single feed. */
function ListOrderCheckbox(props: { feed: Feed }): JSX.Element {
  const oldest = (): boolean => props.feed.order === 'oldest';
  const toggle = (): void => {
    void changeFeedOrder(props.feed.id, oldest() ? 'newest' : 'oldest');
  };

  return (
    <MenuCheckbox icon="sort" checked={oldest()} onSelect={toggle}>
      {t('feeds.oldestFirst')}
    </MenuCheckbox>
  );
}
