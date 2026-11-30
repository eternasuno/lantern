import type { RouteState } from '../state';

/** Panels collected by the library layout; focus recovery reads them after route changes. */
export interface PanelElements {
  sidebar?: HTMLElement;
  list?: HTMLElement;
  reader?: HTMLElement;
}

/**
 * `LIB-VIEW-1`: panels are hidden by CSS (`display`, `visibility`) or marked `inert` while
 * collapsed. Walks ancestors in both browsers and jsdom so `offsetParent` never masks `inert`.
 */
const isElementVisible = (element: HTMLElement): boolean => {
  if (!element.isConnected) return false;

  let node: HTMLElement | null = element;
  while (node !== null) {
    if (node.inert || node.hasAttribute('inert')) return false;
    const style = window.getComputedStyle(node);
    if (style.display === 'none' || style.visibility === 'hidden') return false;
    node = node.parentElement;
  }

  return true;
};

export const panelOf = (target: EventTarget | null): HTMLElement | null =>
  target instanceof Element
    ? target.closest<HTMLElement>('[data-panel]')
    : null;

const firstVisible = (
  elements: ReadonlyArray<HTMLElement | undefined>
): HTMLElement | undefined =>
  elements.find(
    (element) => element !== undefined && isElementVisible(element)
  );

/** `LIB-VIEW-1`: never strand keyboard focus inside a hidden panel or on a control the update removed. */
export const recoverFocus = (
  state: RouteState | null,
  panels: PanelElements,
  panelHadFocus: boolean
): void => {
  if (typeof document === 'undefined' || state === null) return;

  const active = document.activeElement;
  if (active?.closest('dialog, [role="dialog"]')) return;

  const focusWasRemoved = active === document.body || !active?.isConnected;
  const current = panelOf(active);
  const hiddenPanel = current !== null && !isElementVisible(current);
  if (!hiddenPanel && !(focusWasRemoved && panelHadFocus)) return;

  const preferred = state.articleId === null ? panels.list : panels.reader;
  firstVisible([preferred, panels.list, panels.sidebar])?.focus({
    preventScroll: true,
  });
};
