import type { JSX } from '@solidjs/web';
import { Icon } from '../ui';

export const MENU_ROW_CLASSES =
  'mx-2 flex min-h-10 w-[calc(100%-1rem)] items-center gap-2.5 rounded-lg px-2.5 py-1.5 text-left text-sm leading-5 text-base-content transition-colors hover:bg-base-300/70 focus-visible:bg-base-300/70 focus-visible:outline-none';

export const BackHeader = (props: {
  label: string;
  onBack: () => void;
}): JSX.Element => (
  <button
    type="button"
    role="menuitem"
    data-keep-open="true"
    class={MENU_ROW_CLASSES}
    onClick={() => props.onBack()}
  >
    <span class="flex size-4 shrink-0 items-center justify-center opacity-70">
      <Icon name="arrow-left" size={16} />
    </span>
    <span class="font-medium">{props.label}</span>
  </button>
);
