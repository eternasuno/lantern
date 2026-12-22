import type { JSX } from '@solidjs/web';
import { t } from '../i18n';
import { Icon } from '../ui';
import { SidebarBrand } from './SidebarBrand';
import { SidebarFeedTree } from './SidebarFeedTree';
import { SidebarScopes } from './SidebarScopes';
import {
  ROW_BUTTON_CLASSES,
  ROW_CLASSES,
  rowClasses,
  rowTextClasses,
} from './sidebarClasses';
import type { SidebarProps } from './sidebarProps';

export type { SidebarProps } from './sidebarProps';

/**
 * Sidebar scopes (`LIB-SCOPE-1`, `LIB-COUNT-1`), brand menu (`AC-AUTH-3`, `CM-I18N-1`), and the
 * feeds tree (`FD-FOLDER-5`, `FD-OPML-1`, `FD-OPML-2`).
 */
export function Sidebar(props: SidebarProps): JSX.Element {
  return (
    <aside
      class="flex h-full min-h-0 flex-col px-2 md:pt-2"
      aria-label={t('common.brand')}
    >
      <SidebarBrand />
      <div class="flex min-h-0 flex-1 flex-col gap-1 overflow-y-auto overscroll-contain pb-3">
        <SidebarScopes state={props} />
        <SidebarFeedTree state={props} />
      </div>
      <div class={[ROW_CLASSES, rowClasses(false), 'my-2 shrink-0']}>
        <button
          type="button"
          class={[ROW_BUTTON_CLASSES, rowTextClasses(false)]}
          onClick={() => props.onNavigate('/settings')}
        >
          <Icon name="settings" size={16} class="opacity-70" />
          {t('library.settings')}
        </button>
      </div>
    </aside>
  );
}
