import { onTestFinished, vi } from 'vitest';
import { installResizeObserver } from './virtual-helpers';

export const ROW_HEIGHT = 136;

export const VIEWPORT_HEIGHT = 320;

const isListScroller = (element: HTMLElement): boolean =>
  element.classList.contains('overflow-y-auto') &&
  element.closest('[data-panel="list"]') !== null;

export const installMetrics = (): void => {
  installResizeObserver();
  vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockImplementation(
    function (this: HTMLElement) {
      return isListScroller(this) ? VIEWPORT_HEIGHT : 0;
    }
  );
  vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockImplementation(
    function (this: HTMLElement) {
      return this.hasAttribute('data-index') ? ROW_HEIGHT : this.clientHeight;
    }
  );
  vi.spyOn(HTMLElement.prototype, 'scrollHeight', 'get').mockImplementation(
    function (this: HTMLElement) {
      return isListScroller(this)
        ? Math.max(
            this.clientHeight,
            Number.parseFloat(
              this.firstElementChild
                ?.getAttribute('style')
                ?.match(/height:\s*([\d.]+)px/)?.[1] ?? '0'
            )
          )
        : 0;
    }
  );
  const prototype = HTMLElement.prototype;
  const original = Object.getOwnPropertyDescriptor(prototype, 'scrollTo');
  Object.defineProperty(prototype, 'scrollTo', {
    configurable: true,
    value: function (this: HTMLElement, { top = 0 }: ScrollToOptions) {
      if (!isListScroller(this)) return;

      const next = Math.min(top, this.scrollHeight - this.clientHeight);
      if (this.scrollTop === next) return;

      this.scrollTop = next;
      requestAnimationFrame(() => this.dispatchEvent(new Event('scroll')));
    },
  });
  onTestFinished(() => {
    if (original === undefined) Reflect.deleteProperty(prototype, 'scrollTo');
    else Object.defineProperty(prototype, 'scrollTo', original);
  });
};
