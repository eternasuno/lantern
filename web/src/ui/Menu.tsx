import type { JSX } from '@solidjs/web';
import { createSignal, createUniqueId, Show } from 'solid-js';
import type { IconName } from './Icon';
import { Icon } from './Icon';
import {
  handleMenuClick,
  handleMenuKeyDown,
  type MenuRefs,
  useMenuDismiss,
  useMenuFocus,
} from './menu-focus';

const ITEM_CLASSES =
  'flex min-h-10 w-[calc(100%-1rem)] mx-2 items-center gap-2.5 rounded-lg px-2.5 py-1.5 text-left text-sm leading-5 text-base-content transition-colors enabled:hover:bg-base-300/70 focus-visible:bg-base-300/70 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-70';

/**
 * Menus open below the trigger extending right; `flip-inline`, `flip-block`, then both
 * keep them inside the viewport without JS coordinates.
 */
const PANEL_CLASSES =
  'inset-auto m-0 my-1 min-w-60 rounded-lg border border-base-300/80 bg-base-200 px-0 py-2 text-base-content shadow-2xl animate-pop-in focus:outline-none [position-area:bottom_span-right] [position-try-fallbacks:flip-inline,flip-block,flip-block_flip-inline]';

const TRIGGER_CLASSES = 'btn btn-ghost btn-sm btn-square max-md:size-10';

/** Props for the accessible popup {@link Menu} component. */
interface MenuProps {
  children?: JSX.Element;
  trigger?: JSX.Element;
  icon?: IconName;
  label: string;
  triggerClass?: string;
  onClose?: () => void;
}

const useMenuState = (props: MenuProps, refs: MenuRefs) => {
  const [open, setOpen] = createSignal(false);
  const dismiss = (restoreFocus = false) => {
    if (!open()) return;

    setOpen(false);
    props.onClose?.();
    if (restoreFocus) refs.trigger?.focus();
  };
  const toggle = () => {
    open() ? dismiss() : setOpen(true);
  };

  useMenuDismiss(open, () => refs.container, dismiss);
  useMenuFocus(open, refs);

  return { open, toggle, dismiss };
};

/** Accessible popover menu with keyboard navigation and subpanel focus tracking. */
export function Menu(props: MenuProps): JSX.Element {
  const refs: MenuRefs = {};
  const menu = useMenuState(props, refs);
  const anchor = `--menu-${createUniqueId()}`;

  return (
    <div
      ref={(el) => {
        refs.container = el;
      }}
      class="relative inline-block"
    >
      <button
        ref={(el) => {
          refs.trigger = el;
        }}
        type="button"
        class={[TRIGGER_CLASSES, props.triggerClass]}
        style={{ 'anchor-name': anchor }}
        aria-haspopup="menu"
        aria-expanded={menu.open() ? 'true' : 'false'}
        aria-label={props.label}
        onClick={menu.toggle}
      >
        <Show
          when={props.trigger}
          fallback={<Icon name={props.icon ?? 'dots'} size={18} />}
        >
          {props.trigger}
        </Show>
      </button>
      <Show when={menu.open()}>
        <div
          ref={(el) => {
            refs.panel = el;
          }}
          role="menu"
          popover="manual"
          tabindex="-1"
          aria-label={props.label}
          class={PANEL_CLASSES}
          style={{ 'position-anchor': anchor }}
          onKeyDown={(event) => handleMenuKeyDown(event, refs, menu.dismiss)}
          onClick={(event) => handleMenuClick(event, menu.dismiss)}
        >
          {props.children}
        </div>
      </Show>
    </div>
  );
}

/**
 * Leading icon (only when given), label, then a trailing state mark: a check for
 * selected checkbox/radio items or a chevron for sub-panels.
 */
function MenuItemBody(props: {
  icon?: IconName;
  trail?: IconName;
  danger?: boolean;
  children?: JSX.Element;
}): JSX.Element {
  return (
    <>
      <Show when={props.icon}>
        {(name) => (
          <span
            class={[
              'flex size-4 shrink-0 items-center justify-center',
              props.danger ? '' : 'opacity-70',
            ]}
            aria-hidden="true"
          >
            <Icon name={name()} size={16} />
          </span>
        )}
      </Show>
      <span class="flex-1 truncate">{props.children}</span>
      <span
        class={[
          'flex size-4 shrink-0 items-center justify-center',
          props.trail === 'check' ? 'text-primary' : 'opacity-50',
        ]}
        aria-hidden="true"
      >
        <Show when={props.trail}>
          {(name) => <Icon name={name()} size={16} />}
        </Show>
      </span>
    </>
  );
}

/** Props for {@link MenuItem}. */
interface MenuItemProps {
  children?: JSX.Element;
  icon?: IconName;
  disabled?: boolean;
  onSelect?: (trigger?: HTMLButtonElement) => void;
  danger?: boolean;
  submenu?: boolean;
  keepOpen?: boolean;
}

/** Standard action or submenu trigger inside a {@link Menu}. */
export const MenuItem = (props: MenuItemProps): JSX.Element => (
  <button
    type="button"
    role="menuitem"
    tabindex="-1"
    disabled={props.disabled}
    data-keep-open={props.submenu || props.keepOpen ? 'true' : undefined}
    class={[
      ITEM_CLASSES,
      { 'text-error hover:bg-error/10': Boolean(props.danger) },
    ]}
    onClick={(event) => {
      const trigger =
        event.currentTarget.closest('[role="menu"]')?.previousElementSibling;
      if (trigger instanceof HTMLButtonElement) {
        props.onSelect?.(trigger);
      } else {
        props.onSelect?.();
      }
    }}
  >
    <MenuItemBody
      icon={props.icon}
      trail={props.submenu ? 'chevron-right' : undefined}
      danger={props.danger}
    >
      {props.children}
    </MenuItemBody>
  </button>
);

/** Props for {@link MenuCheckbox}. */
interface MenuCheckboxProps {
  children?: JSX.Element;
  icon?: IconName;
  checked: boolean;
  disabled?: boolean;
  onSelect: () => void;
}

/** Toggleable checkbox item inside a {@link Menu}. */
export const MenuCheckbox = (props: MenuCheckboxProps): JSX.Element => (
  <button
    type="button"
    role="menuitemcheckbox"
    tabindex="-1"
    disabled={props.disabled}
    aria-checked={props.checked ? 'true' : 'false'}
    class={ITEM_CLASSES}
    onClick={() => props.onSelect()}
  >
    <MenuItemBody icon={props.icon} trail={props.checked ? 'check' : undefined}>
      {props.children}
    </MenuItemBody>
  </button>
);

/** Props for {@link MenuRadio}. */
interface MenuRadioProps {
  children?: JSX.Element;
  checked: boolean;
  onSelect: () => void;
}

/** Mutually exclusive radio item inside a {@link Menu}. */
export const MenuRadio = (props: MenuRadioProps): JSX.Element => (
  <button
    type="button"
    role="menuitemradio"
    tabindex="-1"
    aria-checked={props.checked ? 'true' : 'false'}
    class={ITEM_CLASSES}
    onClick={() => props.onSelect()}
  >
    <MenuItemBody trail={props.checked ? 'check' : undefined}>
      {props.children}
    </MenuItemBody>
  </button>
);

/** Horizontal separator between menu item groups. */
export function MenuDivider(): JSX.Element {
  return <hr class="my-2 h-px border-0 bg-base-content/15" />;
}
