import { flush } from 'solid-js';
import { onTestFinished, vi } from 'vitest';
import type {
  ListRestore,
  ListSnapshot,
} from '../../src/ui/virtual-list-scroll';
import { installResizeObserver } from './virtual-helpers';

export const VIEWPORT_HEIGHT = 150;

export const ROW_HEIGHT = 100;

export const SCROLLER_CLASS = 'restore-test-scroller';

const writeScrollTop = (scroller: HTMLElement, top: number): boolean => {
  const max = Math.max(0, scroller.scrollHeight - scroller.clientHeight);
  const next = Math.max(0, Math.min(top, max));
  if (scroller.scrollTop === next) return false;

  scroller.scrollTop = next;

  return true;
};

const setScrollTop = (scroller: HTMLElement, top: number): void => {
  if (writeScrollTop(scroller, top)) {
    scroller.dispatchEvent(new Event('scroll'));
  }
};

const isScroller = (element: HTMLElement): boolean =>
  element.classList.contains(SCROLLER_CLASS);

const installHeights = (heightOf: (key: string) => number): void => {
  vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockImplementation(
    function (this: HTMLElement) {
      return isScroller(this) ? VIEWPORT_HEIGHT : 0;
    }
  );
  vi.spyOn(HTMLElement.prototype, 'scrollHeight', 'get').mockImplementation(
    function (this: HTMLElement) {
      if (!isScroller(this)) return 0;

      const spacer = this.querySelector<HTMLElement>(':scope > div');

      return Math.max(
        VIEWPORT_HEIGHT,
        Number.parseFloat(spacer?.style.height || '0')
      );
    }
  );
  vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockImplementation(
    function (this: HTMLElement) {
      if (isScroller(this)) return this.clientHeight;

      return this.hasAttribute('data-index') ? heightOf(this.textContent) : 0;
    }
  );
};

export const installRestoreMetrics = (heightOf: (key: string) => number) => {
  vi.useFakeTimers({
    toFake: [
      'requestAnimationFrame',
      'cancelAnimationFrame',
      'setTimeout',
      'clearTimeout',
    ],
  });
  const notifyResize = installResizeObserver();
  installHeights(heightOf);
  const scrollTo = vi.fn(function (
    this: HTMLElement,
    { top = 0 }: ScrollToOptions
  ) {
    if (isScroller(this) && writeScrollTop(this, top)) {
      requestAnimationFrame(() => this.dispatchEvent(new Event('scroll')));
    }
  });
  const prototype = HTMLElement.prototype;
  const original = Object.getOwnPropertyDescriptor(prototype, 'scrollTo');
  Object.defineProperty(prototype, 'scrollTo', {
    configurable: true,
    value: scrollTo,
  });
  onTestFinished(() => {
    if (original === undefined) Reflect.deleteProperty(prototype, 'scrollTo');
    else Object.defineProperty(prototype, 'scrollTo', original);

    vi.useRealTimers();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  return { notifyResize, scrollTo, setScrollTop };
};

export const visibleRows = (scroller: HTMLElement) =>
  Array.from(scroller.querySelectorAll<HTMLElement>('[data-index]'))
    .map((row) => ({
      key: row.textContent,
      top:
        Number(row.style.transform.match(/^translateY\((-?[\d.]+)px\)$/)?.[1]) -
        scroller.scrollTop,
      height: row.offsetHeight,
    }))
    .filter(
      ({ top, height }) => top < scroller.clientHeight && top + height > 0
    )
    .sort((a, b) => a.top - b.top)
    .map(({ key, top }) => [key, top]);

export const createRestoreState = () => {
  let snapshot: ListSnapshot | undefined;
  let revealKey: string | undefined;
  const save = vi.fn<ListRestore['save']>((next) => {
    snapshot = next;
  });
  const take = vi.fn<ListRestore['take']>(() => {
    const saved = { snapshot, revealKey };
    snapshot = undefined;
    revealKey = undefined;

    return saved;
  });
  const queueReveal = (key: string | undefined): void => {
    revealKey = key;
  };

  return { restore: { take, save }, queueReveal };
};

export const requireScroller = (host: HTMLElement): HTMLElement => {
  const scroller = host.querySelector<HTMLElement>(`.${SCROLLER_CLASS}`);
  if (scroller === null) throw new Error('Missing virtual list scroller');

  return scroller;
};

export const settleCommit = async (): Promise<void> => {
  await Promise.resolve();
  flush();
  await Promise.resolve();
  flush();
};

export const settleLayout = async (): Promise<void> => {
  await settleCommit();
  // Let TanStack finish scroll reconciliation and its scroll-end debounce.
  await vi.advanceTimersByTimeAsync(200);
  flush();
};
