import type { JSX } from '@solidjs/web';
import { t } from '../i18n';
import { allFeedsUnreadCount, isSameScope, savedUnreadCount } from '../state';
import { LaterMenuItems } from './LaterMenuItems';
import { ScopeMenuItems, ScopeRow } from './ScopeRow';
import { selectScope } from './sidebarActions';
import type { SidebarProps } from './sidebarProps';

/** `LIB-SCOPE-1`: the read-later and all-feeds scopes with their row menus. */
export function SidebarScopes(props: { state: SidebarProps }): JSX.Element {
  return (
    <nav class="flex flex-col gap-0.5">
      <ScopeRow
        active={isSameScope(props.state.scope, { kind: 'all' })}
        scope={{ kind: 'all' }}
        icon="layers"
        label={t('library.allFeedsScope')}
        count={allFeedsUnreadCount()}
        onSelect={() => selectScope(props.state, { kind: 'all' })}
      >
        <ScopeMenuItems scope={{ kind: 'all' }} />
      </ScopeRow>
      <ScopeRow
        active={isSameScope(props.state.scope, { kind: 'later' })}
        scope={{ kind: 'later' }}
        icon="bookmark"
        label={t('library.laterScope')}
        count={savedUnreadCount()}
        onSelect={() => selectScope(props.state, { kind: 'later' })}
      >
        <ScopeMenuItems scope={{ kind: 'later' }} />
        <LaterMenuItems
          onRequestAddLink={props.state.onRequestAddLink}
          onRequestImportBookmarks={props.state.onRequestImportBookmarks}
        />
      </ScopeRow>
    </nav>
  );
}
