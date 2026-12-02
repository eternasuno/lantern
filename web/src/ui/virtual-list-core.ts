/**
 * Save the anchor and measured sizes, clear pending scroll work, then unsubscribe in one cleanup.
 * An owned `onSettled` disposes before the parent cleanup and can leave `scrollElement` null
 * before the anchor is saved. Seed saved sizes before first measurement and suppress range
 * publication until restore lands. Replace `getItemKey` on key changes to rebuild positions
 * while retaining sizes by key.
 */

import type { VirtualizerOptions } from '@tanstack/virtual-core';
import {
  measureElement,
  observeElementOffset,
  observeElementRect,
  Virtualizer,
} from '@tanstack/virtual-core';
import { createSignal, onCleanup, untrack } from 'solid-js';
import type { VirtualListProps } from './VirtualList';
import type { ListRestore } from './virtual-list-scroll';
import { captureAnchor, ViewportScroll } from './virtual-list-scroll';

const DEFAULT_ESTIMATE_SIZE = 96;
const DEFAULT_OVERSCAN = 6;

export type ScrollVirtualizer = Virtualizer<HTMLDivElement, HTMLDivElement>;
export type SyncViewport = (
  instance: ScrollVirtualizer,
  offset: number | undefined,
  publishRange: boolean
) => void;

export type ScrollOptions = VirtualizerOptions<HTMLDivElement, HTMLDivElement>;

type ListOptions = {
  keys: ReadonlyArray<string>;
  estimate: VirtualListProps['estimateSize'];
  overscan: number | undefined;
  element: HTMLDivElement;
};

const makeOptions = (
  getScrollElement: ScrollOptions['getScrollElement'],
  estimateSize: ScrollOptions['estimateSize'],
  sync: (instance: ScrollVirtualizer, offset?: number) => void,
  onScrollEnd: () => void,
  scrollToFn: ScrollOptions['scrollToFn']
): ScrollOptions => ({
  count: 0,
  getScrollElement,
  estimateSize,
  observeElementRect: (instance, notify) =>
    observeElementRect(instance, (rect) => {
      notify(rect);
      sync(instance);
    }),
  observeElementOffset: (instance, notify) =>
    observeElementOffset(instance, (offset, scrolling) => {
      notify(offset, scrolling);
      sync(instance, offset);
      if (!scrolling) onScrollEnd();
    }),
  scrollToFn,
  onChange: (instance) => sync(instance),
});

const trackRowMeasurements = (estimateSize: ScrollOptions['estimateSize']) => {
  let measuredAtEstimate = new WeakSet<HTMLDivElement>();

  const shouldAdjustScrollPositionOnItemSizeChange: NonNullable<
    ScrollVirtualizer['shouldAdjustScrollPositionOnItemSizeChange']
  > = (item, _delta, instance) => {
    const offset = instance.scrollOffset ?? 0;
    const measuredSize = instance.itemSizeCache.get(item.key);
    if (measuredSize !== undefined) return item.start + measuredSize <= offset;

    const element = instance.elementsCache.get(item.key);
    if (element !== undefined && measuredAtEstimate.has(element)) {
      return item.end <= offset;
    }

    return item.start < offset;
  };

  const measure: NonNullable<ScrollOptions['measureElement']> = (
    element,
    entry,
    instance
  ) => {
    const size = measureElement(element, entry, instance);
    // TanStack leaves equal-to-estimate measurements out of its size cache.
    if (size === estimateSize(instance.indexFromElement(element))) {
      measuredAtEstimate.add(element);
    }

    return size;
  };
  const reset = () => {
    measuredAtEstimate = new WeakSet();
  };

  return { measure, reset, shouldAdjustScrollPositionOnItemSizeChange };
};

const sameKeys = (
  a: ReadonlyArray<string>,
  b: ReadonlyArray<string>
): boolean =>
  a.length === b.length && a.every((key, index) => key === b[index]);

class ListVirtualizer {
  private keys: ReadonlyArray<string> = [];
  private estimate: ListOptions['estimate'];
  private element: HTMLDivElement | null = null;
  private readonly estimateSize = (index: number): number => {
    if (typeof this.estimate === 'number') return this.estimate;

    const key = this.keys[index];
    return key === undefined
      ? DEFAULT_ESTIMATE_SIZE
      : (this.estimate?.(key) ?? DEFAULT_ESTIMATE_SIZE);
  };

  private readonly options: ScrollOptions;
  readonly virtualizer: ScrollVirtualizer;
  private readonly scroll: ViewportScroll;
  private readonly measurements = trackRowMeasurements(this.estimateSize);

  constructor(
    private readonly sync: SyncViewport,
    saved: ReturnType<ListRestore['take']> | undefined
  ) {
    this.options = makeOptions(
      () => this.element,
      this.estimateSize,
      this.syncViewport,
      () => this.scroll.onScrollEnd(),
      (offset, options, instance) =>
        this.scroll.write(offset, options, instance)
    );
    if (saved?.snapshot !== undefined) {
      this.options.initialMeasurementsCache = saved.snapshot.sizes;
    }

    this.virtualizer = new Virtualizer(this.options);
    this.scroll = new ViewportScroll(
      this.virtualizer,
      () => this.keys,
      this.syncRestoredViewport,
      saved
    );
    this.virtualizer.shouldAdjustScrollPositionOnItemSizeChange =
      this.measurements.shouldAdjustScrollPositionOnItemSizeChange;
  }

  private readonly syncViewport = (
    instance: ScrollVirtualizer,
    offset?: number
  ): void => {
    this.sync(instance, offset, !this.scroll.isRestoring);
  };

  private readonly syncRestoredViewport = (): void => {
    const instance = this.virtualizer;
    // Read back the landed offset so both ranges are correct even without a scroll event.
    instance.scrollOffset = instance.scrollElement?.scrollTop ?? 0;
    this.syncViewport(instance);
  };

  teardown = (
    restore: ListRestore | undefined,
    unsubscribe: () => void
  ): void => {
    const instance = this.virtualizer;
    try {
      restore?.save({
        anchor: captureAnchor(instance, this.keys, instance.scrollOffset ?? 0),
        sizes: instance.takeSnapshot(),
      });
    } finally {
      this.scroll.clear();
      unsubscribe();
    }
  };

  configure = (state: ListOptions, selection: number | undefined): void => {
    const keysChanged = !sameKeys(this.keys, state.keys);
    if (selection !== undefined)
      this.scroll.select(selection, state.keys[selection]);
    else if (keysChanged) this.scroll.capture(this.keys);

    const estimateChanged = this.estimate !== state.estimate;
    const seedingSnapshot =
      this.element === null &&
      this.options.initialMeasurementsCache !== undefined;
    this.updateOptions(state, keysChanged || estimateChanged);
    if (
      estimateChanged &&
      !seedingSnapshot &&
      typeof state.estimate !== 'function'
    ) {
      this.measurements.reset();
      this.virtualizer.measure();
    }

    this.virtualizer._willUpdate();
    this.syncViewport(this.virtualizer);
    this.scroll.afterCommit();
  };

  private updateOptions(state: ListOptions, rebuildPositions: boolean): void {
    this.keys = state.keys;
    this.estimate = state.estimate;
    this.element = state.element;
    this.virtualizer.setOptions({
      ...this.options,
      count: this.keys.length,
      // Invalidate positions while preserving measured sizes by key.
      getItemKey: rebuildPositions
        ? (index) => state.keys[index] ?? index
        : this.virtualizer.options.getItemKey,
      overscan: state.overscan ?? DEFAULT_OVERSCAN,
      measureElement: this.measurements.measure,
    });
  }
}

export const useVirtualList = (
  sync: SyncViewport,
  getRestore: () => ListRestore | undefined
) => {
  const [element, setElement] = createSignal<HTMLDivElement | null>(null, {
    name: 'virtualListElement',
  });
  const restore = untrack(getRestore);
  const list = new ListVirtualizer(
    sync,
    untrack(() => restore?.take())
  );
  const { virtualizer, configure } = list;
  const unsubscribe = virtualizer._didMount();
  onCleanup(() => list.teardown(restore, unsubscribe));
  return { virtualizer, element, setElement, configure };
};
