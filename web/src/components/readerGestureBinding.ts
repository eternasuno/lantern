import {
  type GesturePoint,
  type PullTracker,
  type SwipeTracker,
  startPull,
  startSwipe,
} from './readerGestures';

type ReaderGestureOptions = {
  swipeEnabled: () => boolean;
  hasNext: () => boolean;
  onSwipe: (offset: number, dragging: boolean) => void;
  onPull: (pull: number) => void;
  onBack: () => void;
  onNext: () => void;
};

const gesturePoint = (touch: Touch, timeStamp: number): GesturePoint => ({
  x: touch.clientX,
  y: touch.clientY,
  t: timeStamp,
});

const hasHorizontalScroller = (
  target: Element | null,
  scroller: HTMLElement
): boolean => {
  for (
    let element = target;
    element && element !== scroller;
    element = element.parentElement
  ) {
    if (element.scrollWidth <= element.clientWidth + 1) continue;
    const { overflowX } = window.getComputedStyle(element);
    if (overflowX === 'auto' || overflowX === 'scroll') return true;
  }

  return false;
};

const ignoreTouchStart = (target: Element | null): boolean =>
  window.getSelection()?.isCollapsed === false ||
  Boolean(target?.closest('dialog, [role="dialog"]'));

class ReaderTouchHandlers {
  private swipe: SwipeTracker | null = null;
  private pull: PullTracker | null = null;

  constructor(
    private readonly scroller: HTMLElement,
    private readonly options: ReaderGestureOptions
  ) {}

  private atBottom(): boolean {
    const { scrollTop, clientHeight, scrollHeight } = this.scroller;
    return scrollTop + clientHeight >= scrollHeight - 2;
  }

  reset = (): void => {
    this.swipe = null;
    this.pull = null;
    this.options.onSwipe(0, false);
    this.options.onPull(0);
  };

  private singleTouch(event: TouchEvent): Touch | undefined {
    if (event.touches.length === 1) return event.touches[0];
    this.reset();
  }

  start = (event: TouchEvent): void => {
    const touch = this.singleTouch(event);
    if (!touch) return;
    const target = event.target instanceof Element ? event.target : null;
    if (ignoreTouchStart(target)) return;

    const point = gesturePoint(touch, event.timeStamp);
    const hasNext = this.options.hasNext();
    if (
      this.options.swipeEnabled() &&
      !hasHorizontalScroller(target, this.scroller)
    ) {
      this.swipe = startSwipe(point, {
        viewportWidth: window.innerWidth,
        paneWidth: this.scroller.clientWidth,
        canBack: true,
        canNext: hasNext,
      });
    }

    if (hasNext) this.pull = startPull(point, this.atBottom());
  };

  move = (event: TouchEvent): void => {
    const touch = this.singleTouch(event);
    if (!touch) return;

    const point = gesturePoint(touch, event.timeStamp);
    const swipe = this.swipe?.move(point);
    if (swipe?.phase === 'horizontal') {
      if (!event.cancelable) {
        this.reset();
        return;
      }

      event.preventDefault();
      this.stopPull();
      this.options.onSwipe(swipe.offset, true);
      return;
    }

    if (swipe?.phase === 'rejected') this.swipe = null;
    if (this.pull) this.options.onPull(this.pull.move(point, this.atBottom()));
  };

  private stopPull(): void {
    if (!this.pull) return;
    this.pull = null;
    this.options.onPull(0);
  }

  end = (event: TouchEvent): void => {
    const touch = event.changedTouches[0];
    if (!touch) {
      this.reset();
      return;
    }

    const point = gesturePoint(touch, event.timeStamp);
    const action = this.swipe?.end(point);
    const pulledForNext = this.pull?.end(point, this.atBottom());
    if (this.swipe) this.options.onSwipe(0, false);
    this.options.onPull(0);
    this.swipe = null;
    this.pull = null;

    if (action === 'back') this.options.onBack();
    else if (action === 'next' || pulledForNext) this.options.onNext();
  };
}

export function bindReaderGestures(
  scroller: HTMLElement,
  options: ReaderGestureOptions
): () => void {
  const touch = new ReaderTouchHandlers(scroller, options);
  scroller.addEventListener('touchstart', touch.start, { passive: true });
  scroller.addEventListener('touchmove', touch.move, { passive: false });
  scroller.addEventListener('touchend', touch.end);
  scroller.addEventListener('touchcancel', touch.reset);

  return () => {
    scroller.removeEventListener('touchstart', touch.start);
    scroller.removeEventListener('touchmove', touch.move);
    scroller.removeEventListener('touchend', touch.end);
    scroller.removeEventListener('touchcancel', touch.reset);
  };
}
