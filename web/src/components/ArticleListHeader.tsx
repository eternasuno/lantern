import type { JSX } from '@solidjs/web';
import { flush, Show } from 'solid-js';
import type { Feed } from '../api';
import { t } from '../i18n';
import {
  isMarkingScope,
  type LibraryScope,
  markReadAbove,
  sidebarCollapsed,
  toggleSidebarCollapse,
} from '../state';
import { Button, Icon } from '../ui';
import {
  activeFeed,
  failingFeed,
  scopeTitle,
  scopeUnreadCount,
} from './articleListScope';
import { FeedFailureMenu } from './FeedFailureMenu';
import { ScopeActionMenu } from './ScopeActionMenu';
import { MarkingIndicator } from './SidebarRowEnd';

const COUNT_CLASSES = 'text-sm font-normal tabular-nums text-base-content/50';

interface ArticleListHeaderProps {
  scope: LibraryScope;
  unreadOnly: boolean;
  drawerOpen: boolean;
  onToggleNav: () => void;
  navToggleRef: (element: HTMLButtonElement) => void;
  onToggleUnread: () => void;
  onRequestImportBookmarks: () => void;
  onRequestAddLink: (opener?: HTMLButtonElement | MouseEvent) => void;
  onMoveFeed: (feed: Feed, folderId: string | null) => Promise<void>;
  onRequestNewFolder: (feed: Feed, opener?: HTMLElement) => void;
  onRequestRenameFeed: (feed: Feed, opener?: HTMLElement) => void;
  onDeleteFeed: (feed: Feed) => void;
}

function SidebarExpandButton(): JSX.Element {
  const handleExpand = (): void => {
    toggleSidebarCollapse();
    flush();
    document
      .querySelector<HTMLButtonElement>('[data-sidebar-collapse]')
      ?.focus();
  };

  return (
    <Show when={sidebarCollapsed()}>
      <Button
        variant="icon"
        size="sm"
        class="hidden md:inline-flex"
        data-sidebar-expand=""
        aria-label={t('library.expandSidebar')}
        title={t('library.expandSidebar')}
        onClick={handleExpand}
      >
        <Icon name="sidebar-open" size={18} />
      </Button>
    </Show>
  );
}

function ArticleListHeading(props: {
  scope: LibraryScope;
  onDeleteFeed: (feed: Feed) => void;
}): JSX.Element {
  return (
    <div class="flex min-w-0 flex-1 items-center gap-2 pl-2 max-md:pl-0">
      <h2 class="flex min-w-0 items-center gap-2 text-base font-semibold">
        <span class="truncate">{scopeTitle(props.scope)}</span>
        <span class={COUNT_CLASSES}>{scopeUnreadCount(props.scope)}</span>
      </h2>
      <Show when={failingFeed(props.scope)}>
        {(feed) => (
          <FeedFailureMenu feed={feed()} onDelete={props.onDeleteFeed} />
        )}
      </Show>
      <Show when={isMarkingScope(props.scope)}>
        <MarkingIndicator class="shrink-0 text-base-content/60" />
      </Show>
    </div>
  );
}

function UnreadToggleButton(props: {
  unreadOnly: boolean;
  onToggleUnread: () => void;
}): JSX.Element {
  return (
    <Button
      size="sm"
      class={[
        'mr-1 gap-1.5 rounded-full border px-3 font-medium max-md:h-10',
        props.unreadOnly
          ? 'border-primary/40 bg-primary/15 text-primary hover:bg-primary/20'
          : 'border-base-content/20 text-base-content/70',
      ].join(' ')}
      aria-pressed={props.unreadOnly ? 'true' : 'false'}
      aria-label={t('library.unreadOnly')}
      title={t('library.unreadOnly')}
      onClick={props.onToggleUnread}
    >
      <span
        class={[
          'size-1.5 rounded-full border border-current',
          props.unreadOnly ? 'bg-current' : '',
        ]}
        aria-hidden="true"
      />
      {t('library.unreadChip')}
    </Button>
  );
}

/** `LIB-COUNT-1`: scope title, unread count, and the list-level tools. */
export function ArticleListHeader(props: ArticleListHeaderProps): JSX.Element {
  return (
    <header class="flex min-h-13 items-center gap-1 border-b border-base-300 px-2 py-1.5">
      <Button
        ref={props.navToggleRef}
        variant="icon"
        size="sm"
        class="max-md:size-10 md:hidden"
        aria-label={t('library.toggleNav')}
        aria-expanded={props.drawerOpen ? 'true' : 'false'}
        onClick={props.onToggleNav}
      >
        <Icon name="sidebar-open" size={20} />
      </Button>
      <SidebarExpandButton />
      <ArticleListHeading
        scope={props.scope}
        onDeleteFeed={props.onDeleteFeed}
      />
      <UnreadToggleButton
        unreadOnly={props.unreadOnly}
        onToggleUnread={props.onToggleUnread}
      />
      <Button
        variant="icon"
        size="sm"
        class="max-md:size-10"
        aria-label={t('library.markReadAbove')}
        title={t('library.markReadAbove')}
        onClick={markReadAbove}
      >
        <Icon name="check-up" size={18} />
      </Button>
      <ScopeActionMenu
        scope={props.scope}
        feed={activeFeed(props.scope)}
        triggerClass="btn-sm"
        onRequestAddLink={props.onRequestAddLink}
        onRequestImportBookmarks={props.onRequestImportBookmarks}
        onMoveFeed={props.onMoveFeed}
        onRequestNewFolder={props.onRequestNewFolder}
        onRequestRenameFeed={props.onRequestRenameFeed}
        onDeleteFeed={props.onDeleteFeed}
      />
    </header>
  );
}
