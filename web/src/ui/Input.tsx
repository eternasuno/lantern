import type { JSX } from '@solidjs/web';
import { createUniqueId, omit, Show } from 'solid-js';

type FieldLayout = 'stacked' | 'row' | 'bare';

interface FieldExtras {
  /** Visible label rendered above the control. */
  label?: string;
  /** Optional helper text rendered below the control. */
  hint?: string;
  /** Optional error text; also sets `aria-invalid` and error styling. */
  error?: string;
  /** `row` puts the label in a left column on wide screens; `bare` keeps it for screen readers. */
  layout?: FieldLayout;
  /** Extra action rendered under the control, beside the hint. */
  action?: JSX.Element;
  /** Extra classes for the outer field wrapper. */
  containerClass?: string;
  /** Extra classes for the control itself. */
  class?: string;
}

type InputProps = FieldExtras &
  Omit<JSX.InputHTMLAttributes<HTMLInputElement>, 'class' | 'aria-describedby'>;

type SelectProps = Omit<FieldExtras, 'error' | 'containerClass'> &
  Omit<
    JSX.SelectHTMLAttributes<HTMLSelectElement>,
    'class' | 'children' | 'aria-describedby'
  > & {
    children?: JSX.Element;
  };

interface FieldShellProps {
  id: string;
  label?: string;
  hint?: string;
  error?: string;
  layout?: FieldLayout;
  action?: JSX.Element;
  class?: string;
  children: JSX.Element;
}

const SHELL_CLASSES: Record<FieldLayout, string> = {
  stacked: 'flex w-full flex-col gap-1.5',
  row: 'grid w-full gap-x-8 gap-y-1.5 py-3 sm:grid-cols-[11rem_minmax(0,1fr)]',
  bare: '',
};

const LABEL_CLASSES: Record<FieldLayout, string> = {
  stacked: 'text-sm font-medium',
  row: 'text-sm font-medium sm:pt-2.5',
  bare: 'sr-only',
};

function FieldShell(props: FieldShellProps): JSX.Element {
  const layout = (): FieldLayout => props.layout ?? 'stacked';

  return (
    <div class={[SHELL_CLASSES[layout()], props.class]}>
      <Show when={props.label}>
        {(label) => (
          <label class={LABEL_CLASSES[layout()]} for={props.id}>
            {label()}
          </label>
        )}
      </Show>
      <div class="flex min-w-0 flex-col gap-1.5">
        {props.children}
        <Show when={props.hint}>
          {(hint) => (
            <p
              id={`${props.id}-hint`}
              class="text-xs leading-relaxed text-base-content/70"
            >
              {hint()}
            </p>
          )}
        </Show>
        <Show when={props.error}>
          {(error) => (
            <p id={`${props.id}-error`} class="text-xs text-error" role="alert">
              {error()}
            </p>
          )}
        </Show>
        {props.action}
      </div>
    </div>
  );
}

function describedBy(
  id: string,
  hint?: string,
  error?: string
): string | undefined {
  const ids = [hint && `${id}-hint`, error && `${id}-error`].filter(Boolean);

  return ids.length > 0 ? ids.join(' ') : undefined;
}

export function Input(props: InputProps): JSX.Element {
  const generatedId = createUniqueId();
  const id = () =>
    typeof props.id === 'string' && props.id ? props.id : generatedId;
  const rest = omit(
    props,
    'label',
    'hint',
    'error',
    'layout',
    'action',
    'containerClass',
    'class',
    'id'
  );

  return (
    <FieldShell
      id={id()}
      label={props.label}
      hint={props.hint}
      error={props.error}
      layout={props.layout}
      action={props.action}
      class={props.containerClass}
    >
      <input
        {...rest}
        id={id()}
        aria-describedby={describedBy(id(), props.hint, props.error)}
        aria-invalid={props.error ? 'true' : undefined}
        class={[
          'input w-full',
          props.error ? 'input-error' : 'enabled:border-base-content/50',
          props.class,
        ]}
      />
    </FieldShell>
  );
}

export function Select(props: SelectProps): JSX.Element {
  const generatedId = createUniqueId();
  const id = () =>
    typeof props.id === 'string' && props.id ? props.id : generatedId;
  const rest = omit(
    props,
    'label',
    'hint',
    'layout',
    'action',
    'class',
    'id',
    'children'
  );

  return (
    <FieldShell
      id={id()}
      label={props.label}
      hint={props.hint}
      layout={props.layout}
      action={props.action}
    >
      <select
        {...rest}
        id={id()}
        aria-describedby={describedBy(id(), props.hint)}
        class={['select w-full enabled:border-base-content/50', props.class]}
      >
        {props.children}
      </select>
    </FieldShell>
  );
}
