import type { JSX } from '@solidjs/web';
import { createUniqueId, For } from 'solid-js';

/** Native radios drawn as one segmented strip, for short mutually exclusive choices. */
export function SegmentedControl(props: {
  label: string;
  values: ReadonlyArray<string>;
  value: string;
  labelOf: (value: string) => string;
  onChange: (value: string) => void;
}): JSX.Element {
  const name = createUniqueId();

  return (
    <div
      role="radiogroup"
      aria-label={props.label}
      class="tabs tabs-box tabs-sm w-fit max-w-full bg-base-200"
    >
      <For each={props.values}>
        {(value) => (
          <input
            type="radio"
            name={name}
            class="tab min-w-14 text-base-content/80 checked:font-semibold checked:text-primary"
            aria-label={props.labelOf(value)}
            checked={props.value === value}
            onChange={() => props.onChange(value)}
          />
        )}
      </For>
    </div>
  );
}
