import type { JSX } from '@solidjs/web';
import { createMemo, Show } from 'solid-js';
import type { Feed } from '../api';
import {
  feedIconCandidates,
  feedUnreadCount,
  isMarkingScope,
  isSameScope,
} from '../state';
import { deleteFeed } from './articleListActions';
import { FeedFailureMenu } from './FeedFailureMenu';
import { hasRefreshFailures } from './feedFailure';
import type { FeedRowPlacement } from './feedRowPlacement';
import { ScopeActionMenu } from './ScopeActionMenu';
import { SidebarRowEnd } from './SidebarRowEnd';
import { SiteIcon } from './SiteIcon';
import { selectScope } from './sidebarActions';
import {
  ROW_BUTTON_CLASSES,
  ROW_CLASSES,
  rowClasses,
  rowTextClasses,
} from './sidebarClasses';
import type { SidebarProps } from './sidebarProps';

/**
 * `FD-PREF-1`, `FD-MOVE-1`, `FD-UNSUB-1`, `FD-SCHED-3`: feed row with unread count,
 * `⋯` menu (mark all, send, order, move, feed options, delete), and failure warning.
 */
export function FeedRow(props: {
  feed: Feed;
  state: SidebarProps;
  placement: FeedRowPlacement;
}): JSX.Element {
  let row: HTMLDivElement | undefined;
  const active = createMemo(
    () =>
      isSameScope(props.state.scope, { kind: 'feed', feedId: props.feed.id }),
    { name: 'feedRowActive' }
  );
  const unsubscribe = (feed: Feed): void => {
    void deleteFeed(props.state, feed);
  };

  return (
    <div
      ref={(el) => {
        row = el;
      }}
      data-feed-id={props.feed.id}
      class={[ROW_CLASSES, rowClasses(active())]}
    >
      <FeedRowButton feed={props.feed} state={props.state} active={active()} />
      <Show when={hasRefreshFailures(props.feed)}>
        <FeedFailureMenu feed={props.feed} onDelete={unsubscribe} />
      </Show>
      <SidebarRowEnd
        count={feedUnreadCount(props.feed.id)}
        marking={isMarkingScope({ kind: 'feed', feedId: props.feed.id })}
      >
        <ScopeActionMenu
          scope={{ kind: 'feed', feedId: props.feed.id }}
          feed={props.feed}
          triggerClass="btn-xs"
          onClose={() => props.placement.release(props.feed.id, row)}
          onMoveFeed={(feed, folderId) => {
            props.placement.hold(feed);

            return props.state.onMoveFeed(feed, folderId);
          }}
          onRequestNewFolder={props.state.onRequestNewFolder}
          onDeleteFeed={unsubscribe}
        />
      </SidebarRowEnd>
    </div>
  );
}

function FeedRowButton(props: {
  feed: Feed;
  state: SidebarProps;
  active: boolean;
}): JSX.Element {
  return (
    <button
      type="button"
      class={[ROW_BUTTON_CLASSES, rowTextClasses(props.active)]}
      aria-current={props.active ? 'page' : undefined}
      onClick={() =>
        selectScope(props.state, { kind: 'feed', feedId: props.feed.id })
      }
    >
      <SiteIcon
        srcs={feedIconCandidates(props.feed)}
        fallback="rss"
        size={16}
      />
      <span class="flex-1 truncate">{props.feed.title}</span>
    </button>
  );
}
