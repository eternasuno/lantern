import type { JSX } from '@solidjs/web';
import { createEffect, onSettled } from 'solid-js';
import { sidebarCollapsed, trackLibraryMount } from '../state';
import { mountClock } from '../state/clock';
import { mountLiveList } from '../state/library-live';
import { mountSidebarRefresh } from '../state/sidebar-refresh';
import type { PanelName } from './LibraryPanels';
import { LibraryLayout } from './LibraryPanels';
import { createLibraryController } from './libraryController';
import type { PanelElements } from './viewHelpers';
import { panelOf, recoverFocus } from './viewHelpers';

const usePanelFocus = (
  ctl: ReturnType<typeof createLibraryController>,
  panels: PanelElements
): void => {
  let lastFocused: EventTarget | null = null;
  let lastFocusedPanel: string | undefined;
  const recordPanel = (event: FocusEvent): void => {
    lastFocused = event.target;
    lastFocusedPanel = panelOf(event.target)?.dataset.panel;
  };
  // An ordinary blur leaves its control connected; only a removed control needs recovery.
  const forgetBlurred = (event: FocusEvent): void => {
    const { target } = event;
    if (event.relatedTarget !== null || !(target instanceof Node)) return;

    queueMicrotask(() => {
      if (target.isConnected && lastFocused === target) {
        lastFocusedPanel = undefined;
      }
    });
  };
  onSettled(() => {
    document.addEventListener('focusin', recordPanel);
    document.addEventListener('focusout', forgetBlurred);

    return () => {
      document.removeEventListener('focusin', recordPanel);
      document.removeEventListener('focusout', forgetBlurred);
    };
  });

  createEffect(
    () => ({
      state: ctl.routeState(),
      collapsed: sidebarCollapsed(),
      listShown: ctl.listShown(),
    }),
    ({ state }, previous) => {
      const panelHadFocus =
        previous !== undefined && lastFocusedPanel !== undefined;
      queueMicrotask(() => recoverFocus(state, panels, panelHadFocus));
    }
  );
};

/**
 * `LIB-VIEW-1`, `LIB-RELOAD-1`, `RD-ARTICLE-1`: responsive three-panel library shell. The URL is
 * the source of truth for scope, open article, and the `?all` filter flag; the controller owns the
 * reload/open effects and the list panel's visibility.
 */
export function LibraryPage(): JSX.Element {
  const ctl = createLibraryController();
  const panels: PanelElements = {};

  const panelRef = (panel: PanelName, element: HTMLDivElement): void => {
    panels[panel] = element;
  };

  usePanelFocus(ctl, panels);

  // `FD-SUB-2`: a first-refresh wait stops once no library page is mounted (e.g. on /settings).
  onSettled(() => trackLibraryMount());

  // `LIB-COUNT-2`: the 60 s count polling runs only while the library is mounted.
  onSettled(() => mountSidebarRefresh());
  onSettled(() => mountLiveList());
  onSettled(() => mountClock());

  // `LIB-VIEW-1`: opening the narrow-screen drawer moves focus to the drawer panel itself.
  createEffect(
    () => ctl.drawerOpen(),
    (open) => {
      if (open) panels.sidebar?.focus();
    }
  );

  return <LibraryLayout ctl={ctl} panelRef={panelRef} />;
}
