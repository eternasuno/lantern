import type { JSX } from '@solidjs/web';
import { Show } from 'solid-js';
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
import { ScopeActionMenu } from './ScopeActionMenu';
import { SidebarRowEnd } from './SidebarRowEnd';
import { SiteIcon } from './SiteIcon';
import { selectFeed } from './sidebarActions';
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
}): JSX.Element {
  const unsubscribe = (feed: Feed): void => {
    void deleteFeed(
      {
        unreadOnly: () => props.state.unreadOnly,
        onNavigate: props.state.onNavigate,
      },
      feed
    );
  };

  return (
    <div
      class={[
        ROW_CLASSES,
        rowClasses(
          isSameScope(props.state.scope, {
            kind: 'feed',
            feedId: props.feed.id,
          })
        ),
      ]}
    >
      <FeedRowButton feed={props.feed} state={props.state} />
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
          onMoveFeed={props.state.onMoveFeed}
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
}): JSX.Element {
  const active = () =>
    isSameScope(props.state.scope, { kind: 'feed', feedId: props.feed.id });

  return (
    <button
      type="button"
      class={[ROW_BUTTON_CLASSES, rowTextClasses(active())]}
      aria-current={active() ? 'page' : undefined}
      onClick={() => selectFeed(props.state, props.feed)}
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
