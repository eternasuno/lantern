/**
 * Read `props.keys` directly in the options effect so it sees same-flush writes. A Solid memo can
 * lag those writes. Report an empty range on disposal only when the caller opted into restore.
 */

import type { JSX } from '@solidjs/web';
import type { VirtualItem } from '@tanstack/virtual-core';
import {
  createEffect,
  createSignal,
  For,
  onCleanup,
  Show,
  untrack,
} from 'solid-js';
import type { ScrollVirtualizer } from './virtual-list-core';
import { useVirtualList } from './virtual-list-core';
import type { ListRestore } from './virtual-list-scroll';

export interface VirtualListProps {
  /** Stable row keys in list order; each key's row is rendered once and kept while it stays visible. */
  keys: ReadonlyArray<string>;
  /** Estimated row height in pixels for each key before real measurement. */
  estimateSize: (key: string) => number;
  /** Reports the inclusive rendered and visible index ranges. An empty render has end < start. */
  onRangeChange?: (
    rendered: { start: number; end: number },
    visible: { first: number; last: number } | null
  ) => void;
  renderItem: (key: string) => JSX.Element;
  /** Extra classes for the scroll container. */
  class?: string;
  /** Scrolls to the selected row when its key changes or first becomes available. */
  activeKey?: string | null;
  /** Per-row `view-transition-name`, applied only while a list transition runs (`index.css`). */
  rowTransitionName?: (key: string) => string;
  /** Saved position to restore on mount and to save on unmount (hidden panels unmount the list). */
  restore?: ListRestore;
}

type RangeChange = NonNullable<VirtualListProps['onRangeChange']>;
type ListRange = {
  rendered: Parameters<RangeChange>[0];
  visible: Parameters<RangeChange>[1];
};

const rangeOf = (
  instance: ScrollVirtualizer,
  rows: ReadonlyArray<VirtualItem>,
  offset: number
): ListRange => {
  const height = instance.scrollRect?.height ?? 0;
  if (instance.scrollElement === null || height <= 0) {
    return { rendered: { start: 0, end: -1 }, visible: null };
  }

  const rendered = {
    start: rows[0]?.index ?? 0,
    end: rows.at(-1)?.index ?? -1,
  };
  return { rendered, visible: intersectingRows(rows, offset, height) };
};

const intersectingRows = (
  rows: ReadonlyArray<VirtualItem>,
  offset: number,
  height: number
): ListRange['visible'] => {
  let first: number | undefined;
  let last: number | undefined;
  for (const row of rows) {
    if (row.end <= offset || row.start >= offset + height) continue;

    first ??= row.index;
    last = row.index;
  }

  return first === undefined || last === undefined ? null : { first, last };
};

const sameRange = (a: ListRange | undefined, b: ListRange): boolean =>
  a?.rendered.start === b.rendered.start &&
  a.rendered.end === b.rendered.end &&
  a.visible?.first === b.visible?.first &&
  a.visible?.last === b.visible?.last;

const useMeasurements = (props: VirtualListProps) => {
  const [rows, setRows] = createSignal<Array<VirtualItem>>([]);
  const [totalSize, setTotalSize] = createSignal(0);
  const [range, setRange] = createSignal<ListRange | undefined>(undefined);
  const sync = (
    instance: ScrollVirtualizer,
    offset = instance.scrollOffset ?? 0,
    publishRange: boolean
  ): void => {
    const items = instance.getVirtualItems();
    setRows(items);
    setTotalSize(instance.getTotalSize());
    if (!publishRange) return;

    const next = rangeOf(instance, items, offset);
    setRange((previous) => (sameRange(previous, next) ? previous : next));
  };

  createEffect(
    () => ({ current: range(), report: props.onRangeChange }),
    ({ current, report }) => {
      if (current !== undefined && report !== undefined) {
        report(current.rendered, current.visible);
      }
    }
  );
  return { sync, rows, totalSize };
};

interface RowsProps {
  virtualizer: ScrollVirtualizer;
  rows: Array<VirtualItem>;
  totalSize: number;
  count: number;
  render: (key: string) => JSX.Element;
  transitionName?: (key: string) => string;
}

/** Positioned window of virtual rows; only these nodes exist in the DOM. */
const VirtualRows = (props: RowsProps): JSX.Element => (
  <div class="relative w-full" style={{ height: `${props.totalSize}px` }}>
    <For each={props.rows} keyed={(item) => item.key}>
      {(item) => (
        // Virtual rows trail `keys` by one update; a row past the end of a shrunk list renders nothing.
        <Show when={item().index < props.count}>
          <div
            data-index={item().index}
            ref={(el) => {
              // Attributes are applied after `ref` runs; measure once the
              // `data-index` attribute has been written.
              queueMicrotask(() => props.virtualizer.measureElement(el));
            }}
            class="absolute inset-x-0 top-0"
            data-row-transition={props.transitionName ? '' : undefined}
            style={{
              transform: `translateY(${item().start}px)`,
              '--row-transition-name': props.transitionName?.(
                String(item().key)
              ),
            }}
          >
            {untrack(() => props.render(String(item().key)))}
          </div>
        </Show>
      )}
    </For>
  </div>
);

const configureVirtualizer = (
  props: VirtualListProps,
  list: ReturnType<typeof useVirtualList>
): void => {
  let lastSelectedKey: string | null = null;
  createEffect(
    () => ({
      keys: [...props.keys],
      estimate: props.estimateSize,
      activeKey: props.activeKey ?? null,
      element: list.element(),
    }),
    ({ activeKey, ...options }) => {
      if (options.element === null) return;

      let target: number | undefined;
      if (activeKey === null) {
        lastSelectedKey = null;
      } else if (activeKey !== lastSelectedKey) {
        const index = options.keys.indexOf(activeKey);
        target = index < 0 ? undefined : index;
        lastSelectedKey = options.keys[index] ?? null;
      }

      list.configure({ ...options, element: options.element }, target);
    }
  );
};

export function VirtualList(props: VirtualListProps): JSX.Element {
  const { sync, rows, totalSize } = useMeasurements(props);
  const list = useVirtualList(
    sync,
    () => props.estimateSize,
    () => props.restore
  );
  configureVirtualizer(props, list);
  if (untrack(() => props.restore) !== undefined) {
    onCleanup(() => props.onRangeChange?.({ start: 0, end: -1 }, null));
  }

  return (
    <div
      ref={list.setElement}
      class={[
        'h-full overflow-y-auto overscroll-contain [overflow-anchor:none]',
        props.class,
      ]}
    >
      <VirtualRows
        virtualizer={list.virtualizer}
        rows={rows()}
        totalSize={totalSize()}
        count={props.keys.length}
        render={props.renderItem}
        transitionName={props.rowTransitionName}
      />
    </div>
  );
}
