/**
 * Apply the saved position once in the post-commit microtask. The browser would clamp the
 * offset if restored before the virtual spacer has its height.
 */

import type { VirtualItem } from '@tanstack/virtual-core';
import { elementScroll } from '@tanstack/virtual-core';
import type { ScrollOptions, ScrollVirtualizer } from './virtual-list-core';

type ViewportAnchor = {
  keys: ReadonlyArray<string>;
  first: number;
  rows: ReadonlyArray<VirtualItem>;
  offset: number;
};

export const captureAnchor = (
  virtualizer: ScrollVirtualizer,
  keys: ReadonlyArray<string>,
  topOffset: number
): ViewportAnchor | undefined => {
  const offset = virtualizer.scrollOffset ?? 0;
  const height = virtualizer.scrollRect?.height ?? 0;
  if (virtualizer.scrollElement === null || topOffset <= 1 || height <= 0)
    return;

  const first = virtualizer.getVirtualItemForOffset(offset);
  if (first === undefined || first.end <= offset) return;

  const rows = [];
  for (let index = first.index; index < keys.length; index += 1) {
    const row = virtualizer.measurementsCache[index];
    if (row === undefined || row.start >= offset + height) break;
    rows.push(row);
  }

  return { keys, first: first.index, rows, offset };
};

const resolveAnchor = (
  instance: ScrollVirtualizer,
  anchor: ViewportAnchor,
  movement: number
) => {
  const { count, getItemKey } = instance.options;
  const indexes = new Map(
    Array.from({ length: count }, (_, index) => [getItemKey(index), index])
  );
  for (const row of anchor.rows) {
    const index = indexes.get(row.key);
    if (index !== undefined)
      return { index, viewportOffset: row.start - anchor.offset - movement };
  }

  for (let index = anchor.first - 1; index >= 0; index -= 1) {
    const key = anchor.keys[index];
    const next = key === undefined ? undefined : indexes.get(key);
    if (next !== undefined) return { index: next, viewportOffset: 0 };
  }
};

const isIOS = (): boolean => {
  const { userAgent, platform, maxTouchPoints } = navigator;
  return (
    /iP(hone|od|ad)/.test(userAgent) ||
    (platform === 'MacIntel' && maxTouchPoints > 0)
  );
};

export type ListSnapshot = {
  anchor: ViewportAnchor | undefined;
  sizes: Array<VirtualItem>;
};

export type ListRestore = {
  /** Called once when the list mounts; returns and forgets the saved state. */
  take(): { snapshot: ListSnapshot | undefined; revealKey: string | undefined };
  /** Called once when the list unmounts. */
  save(snapshot: ListSnapshot): void;
};

type RestoreRequest = {
  kind: 'restore';
  anchor: ViewportAnchor | undefined;
  revealKey: string | undefined;
};

type ScrollRequest =
  | { kind: 'select'; index: number }
  | { kind: 'anchor'; anchor: ViewportAnchor }
  | RestoreRequest;

const anchorOffset = (
  instance: ScrollVirtualizer,
  anchor: ViewportAnchor | undefined,
  movement: number
): number => {
  // Refresh positions before reading the target, which may be offscreen.
  instance.getTotalSize();
  if (anchor === undefined) return 0;

  const target = resolveAnchor(instance, anchor, movement);
  if (target === undefined) return 0;

  const row = instance.measurementsCache[target.index];
  return row === undefined ? 0 : row.start - target.viewportOffset;
};

const isAtOffset = (instance: ScrollVirtualizer, offset: number): boolean => {
  const observed = instance.scrollOffset;
  const physical = instance.scrollElement?.scrollTop;
  return (
    observed !== null &&
    physical !== undefined &&
    Math.abs(observed - offset) <= 0.5 &&
    Math.abs(physical - offset) <= 0.5
  );
};

export class ViewportScroll {
  private pending: ScrollRequest | undefined;
  private scheduled = false;
  private smooth = false;
  private deferred = false;

  constructor(
    private readonly virtualizer: ScrollVirtualizer,
    private readonly keys: () => ReadonlyArray<string>,
    private readonly syncRestoredViewport: () => void,
    saved: ReturnType<ListRestore['take']> | undefined
  ) {
    if (saved?.snapshot !== undefined || saved?.revealKey !== undefined) {
      this.pending = {
        kind: 'restore',
        anchor: saved.snapshot?.anchor,
        revealKey: saved.revealKey,
      };
    }
  }

  get isRestoring(): boolean {
    return this.pending?.kind === 'restore';
  }

  capture(keys: ReadonlyArray<string>): void {
    if (this.pending !== undefined) return;

    const instance = this.virtualizer;
    const anchor = captureAnchor(
      instance,
      keys,
      instance.scrollElement?.scrollTop ?? 0
    );
    if (anchor !== undefined) this.pending = { kind: 'anchor', anchor };
  }

  select(index: number, key: string | undefined): void {
    if (this.pending?.kind === 'restore') {
      this.pending.revealKey = key;
      return;
    }

    this.pending = { kind: 'select', index };
  }

  clear = (): void => {
    this.pending = undefined;
    this.deferred = false;
  };

  write: ScrollOptions['scrollToFn'] = (offset, options, instance) => {
    this.smooth = options.behavior === 'smooth';
    elementScroll(offset, options, instance);
  };

  onScrollEnd = (): void => {
    this.smooth = false;
    this.afterCommit();
  };

  afterCommit = (): void => {
    if (this.pending === undefined || this.scheduled) return;

    this.scheduled = true;
    // Solid commits the virtual spacer after the options effect publishes its size.
    queueMicrotask(this.apply);
  };

  private readonly apply = (): void => {
    this.scheduled = false;
    const request = this.pending;
    if (request === undefined) return;

    if (request.kind === 'select') {
      this.clear();
      this.virtualizer.scrollToIndex(request.index, { align: 'auto' });
      return;
    }

    if (request.kind === 'restore') {
      this.restoreSnapshot(request);
      this.clear();
      this.syncRestoredViewport();
      return;
    }

    if (this.smooth || (isIOS() && this.virtualizer.isScrolling)) {
      this.deferred = true;
      return;
    }

    const movement = this.deferred
      ? (this.virtualizer.scrollOffset ?? 0) - request.anchor.offset
      : 0;
    this.clear();
    this.restore(request.anchor, movement);
  };

  private restoreSnapshot(request: RestoreRequest): void {
    const instance = this.virtualizer;
    const base = instance.getOffsetForAlignment(
      anchorOffset(instance, request.anchor, 0),
      'start'
    );
    const index =
      request.revealKey === undefined
        ? -1
        : this.keys().indexOf(request.revealKey);
    const row = instance.measurementsCache[index];
    const height = instance.scrollRect?.height ?? 0;
    if (row !== undefined && row.end > base + height) {
      instance.scrollToIndex(index, { align: 'end' });
    } else if (row !== undefined && row.start < base) {
      instance.scrollToIndex(index, { align: 'start' });
    } else if (!isAtOffset(instance, base)) {
      instance.scrollToOffset(base, { behavior: 'instant' });
    }
  }

  private restore(anchor: ViewportAnchor, movement: number): void {
    const instance = this.virtualizer;
    const offset = anchorOffset(instance, anchor, movement);
    if (offset !== instance.scrollOffset)
      instance.scrollToOffset(offset, { behavior: 'instant' });
  }
}
