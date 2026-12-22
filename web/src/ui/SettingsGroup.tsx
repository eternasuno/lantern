import type { JSX } from '@solidjs/web';
import { createUniqueId, Show } from 'solid-js';

/** One titled block of settings: heading, hairline-divided rows, then the block's own actions. */
export function SettingsGroup(props: {
  title: string;
  description?: string;
  aside?: JSX.Element;
  footer?: JSX.Element;
  children?: JSX.Element;
}): JSX.Element {
  return (
    <section>
      <div class="flex flex-col gap-1 pb-3">
        <div class="flex flex-wrap items-center gap-x-3">
          <h3 class="text-base font-semibold">{props.title}</h3>
          {props.aside}
        </div>
        <Show when={props.description}>
          {(description) => (
            <p class="max-w-prose text-sm leading-relaxed text-base-content/70">
              {description()}
            </p>
          )}
        </Show>
      </div>
      <div class="divide-y divide-base-300/60 border-y border-base-300">
        {props.children}
      </div>
      <Show when={props.footer}>
        <div class="flex flex-wrap items-center justify-end gap-2 pt-4">
          {props.footer}
        </div>
      </Show>
    </section>
  );
}

/** A row whose text takes the free width and whose control sits at the end. */
export function SettingsRow(props: {
  label?: string;
  description?: string;
  stacked?: boolean;
  children?: JSX.Element;
}): JSX.Element {
  return (
    <div
      class={[
        'flex flex-col gap-3 py-3',
        props.stacked
          ? ''
          : 'sm:flex-row sm:items-center sm:justify-between sm:gap-8',
      ]}
    >
      <Show when={props.label !== undefined || props.description !== undefined}>
        <div class="flex min-w-0 flex-col gap-0.5">
          <Show when={props.label}>
            {(label) => <p class="text-sm font-medium">{label()}</p>}
          </Show>
          <Show when={props.description}>
            {(description) => (
              <p class="text-xs leading-relaxed text-base-content/70">
                {description()}
              </p>
            )}
          </Show>
        </div>
      </Show>
      <Show when={props.children}>
        <div class={props.stacked ? 'min-w-0' : 'min-w-0 sm:shrink-0'}>
          {props.children}
        </div>
      </Show>
    </div>
  );
}

/** A settings row whose control is a labelled toggle switch. */
export function SettingsToggleRow(props: {
  label: string;
  description?: string;
  checked: boolean;
  disabled: boolean;
  onChange: (checked: boolean) => void;
}): JSX.Element {
  const toggleId = createUniqueId();

  return (
    <div class="flex items-center justify-between gap-6 py-3.5">
      <div class="flex min-w-0 flex-col gap-0.5">
        <label for={toggleId} class="text-sm font-medium">
          {props.label}
        </label>
        <Show when={props.description}>
          {(description) => (
            <p class="text-xs leading-relaxed text-base-content/70">
              {description()}
            </p>
          )}
        </Show>
      </div>
      <input
        id={toggleId}
        type="checkbox"
        class="toggle toggle-primary shrink-0 disabled:border-base-content/30 disabled:opacity-100"
        checked={props.checked}
        disabled={props.disabled}
        onChange={(event) => props.onChange(event.currentTarget.checked)}
      />
    </div>
  );
}

/** Configured / not-configured mark beside a group heading. */
export function StatusBadge(props: {
  on: boolean;
  children: JSX.Element;
}): JSX.Element {
  return (
    <span
      class={[
        'inline-flex items-center gap-1.5 text-xs',
        props.on ? 'text-success' : 'text-base-content/70',
      ]}
    >
      <span
        class={[
          'size-1.5 rounded-full border border-current',
          props.on ? 'bg-current' : '',
        ]}
        aria-hidden="true"
      />
      {props.children}
    </span>
  );
}
