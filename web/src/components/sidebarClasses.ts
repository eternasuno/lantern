/** Shared row chrome for sidebar scopes, feeds, and folders. */
export const ROW_CLASSES =
  'group flex items-center gap-1 rounded-field pr-1 transition-colors';
export const ROW_BUTTON_CLASSES =
  'flex min-w-0 flex-1 items-center gap-2.5 rounded-field px-2 py-1.5 text-left text-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-primary';
/** Plain muted number. */
export const COUNT_CLASSES =
  'px-1.5 text-xs tabular-nums text-base-content opacity-70';

export const rowClasses = (active: boolean): string =>
  active
    ? 'bg-base-content/10'
    : 'text-base-content/85 hover:bg-base-content/5 focus-within:bg-base-content/5';

export const rowTextClasses = (active: boolean): string =>
  active ? 'font-semibold' : 'font-medium';
