import { createComponent } from 'solid-js';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ReaderView } from '../src/components/ReaderView';
import { bindReaderGestures } from '../src/components/readerGestureBinding';
import { PULL, SWIPE } from '../src/components/readerGestures';
import { mount, setupInteractions } from './support/list-helpers';
import { makePage } from './support/state-fixture';

const touch = (clientX: number, clientY: number): Touch =>
  ({ clientX, clientY }) as Touch;

const dispatchTouch = (
  target: HTMLElement,
  type: 'touchstart' | 'touchmove' | 'touchend',
  point: Touch,
  extraTouch?: Touch,
  cancelable = true
): TouchEvent => {
  const activeTouches = extraTouch ? [point, extraTouch] : [point];
  const event = new TouchEvent(type, {
    bubbles: true,
    cancelable,
    touches: type === 'touchend' ? [] : activeTouches,
    changedTouches: [point],
  });
  target.dispatchEvent(event);

  return event;
};

const setup = (swipeEnabled = true) => {
  const scroller = document.createElement('div');
  Object.defineProperties(scroller, {
    clientWidth: { value: 300 },
    clientHeight: { value: 300 },
    scrollHeight: { value: 600 },
  });
  document.body.append(scroller);
  const onBack = vi.fn();
  const onNext = vi.fn();
  const onPull = vi.fn();
  const onSwipe = vi.fn();
  const unbind = bindReaderGestures(scroller, {
    swipeEnabled: () => swipeEnabled,
    hasNext: () => true,
    onSwipe,
    onPull,
    onBack,
    onNext,
  });
  cleanups.push(() => {
    unbind();
    scroller.remove();
  });

  return { scroller, onBack, onNext, onPull, onSwipe };
};

const cleanups: Array<() => void> = [];

beforeEach(() => {
  vi.stubGlobal('innerWidth', 400);
});

afterEach(() => {
  for (const cleanup of cleanups.splice(0)) cleanup();
  vi.unstubAllGlobals();
});

describe('reader gesture binding', () => {
  it('drags the article left and opens the next article on release', () => {
    const { scroller, onNext, onSwipe } = setup();
    dispatchTouch(scroller, 'touchstart', touch(250, 150));
    const move = dispatchTouch(scroller, 'touchmove', touch(100, 150));
    expect(move.defaultPrevented).toBe(true);
    expect(onSwipe).toHaveBeenLastCalledWith(-150, true);
    expect(onNext).not.toHaveBeenCalled();
    dispatchTouch(scroller, 'touchend', touch(100, 150));
    expect(onSwipe).toHaveBeenLastCalledWith(0, false);
    expect(onNext).toHaveBeenCalledOnce();
  });

  it.each([100, 300])('abandons a browser-owned swipe toward x=%i', (x) => {
    const { scroller, onBack, onNext, onSwipe } = setup();
    dispatchTouch(scroller, 'touchstart', touch(200, 150));
    dispatchTouch(scroller, 'touchmove', touch(x, 150), undefined, false);
    expect(onSwipe).toHaveBeenCalledExactlyOnceWith(0, false);
    dispatchTouch(scroller, 'touchend', touch(x, 150));
    expect(onBack).not.toHaveBeenCalled();
    expect(onNext).not.toHaveBeenCalled();
  });
});

describe('where the browser handles horizontal swipes', () => {
  it('leaves swipes that start at the viewport edge to the browser', () => {
    const { scroller, onNext, onPull } = setup();
    scroller.scrollTop = 300;
    dispatchTouch(
      scroller,
      'touchstart',
      touch(400 - SWIPE.edgeGuard + 1, 250)
    );
    const move = dispatchTouch(scroller, 'touchmove', touch(150, 70));
    expect(onPull).toHaveBeenLastCalledWith(0);
    dispatchTouch(scroller, 'touchend', touch(150, 70));
    expect(move.defaultPrevented).toBe(false);
    expect(onNext).not.toHaveBeenCalled();
  });

  it('leaves swipes inside a horizontally scrollable child to the browser', () => {
    const { scroller, onNext, onPull } = setup();
    scroller.scrollTop = 300;
    const scrollable = document.createElement('div');
    scrollable.style.overflowX = 'auto';
    Object.defineProperties(scrollable, {
      clientWidth: { value: 100 },
      scrollWidth: { value: 200 },
    });
    const child = scrollable.appendChild(document.createElement('span'));
    scroller.append(scrollable);
    dispatchTouch(child, 'touchstart', touch(300, 250));
    const move = dispatchTouch(child, 'touchmove', touch(100, 70));
    expect(onPull).toHaveBeenLastCalledWith(0);
    dispatchTouch(child, 'touchend', touch(100, 70));
    expect(move.defaultPrevented).toBe(false);
    expect(onNext).not.toHaveBeenCalled();
  });
});

describe('reader swipe motion', () => {
  setupInteractions();

  it('uses the shared easing when the article is ready to snap back', () => {
    const container = mount(() =>
      createComponent(ReaderView, {
        article: { ...makePage({ id: 'page' }), kind: 'later' },
        nav: {
          listUrl: () => '/later',
          laterUrl: () => '/later',
          articleUrl: (id) => `/later/${id}`,
          onNavigate: vi.fn(),
        },
        onDelete: vi.fn(),
      })
    );

    expect(
      container
        .querySelector('article[data-article-id="page"]')
        ?.classList.contains('ease-standard')
    ).toBe(true);
  });
});

describe('reader pull and cancellation', () => {
  it('opens the next article when released after pulling past the bottom threshold', () => {
    const { scroller, onNext, onPull } = setup(false);
    scroller.scrollTop = 300;
    const startY = 250;
    const releaseY = startY - (PULL.threshold + 1) / PULL.resistance;
    dispatchTouch(scroller, 'touchstart', touch(150, startY));
    const move = dispatchTouch(scroller, 'touchmove', touch(150, releaseY));
    expect(move.defaultPrevented).toBe(false);
    expect(onPull).toHaveBeenLastCalledWith(PULL.threshold + 1);
    expect(onNext).not.toHaveBeenCalled();
    dispatchTouch(scroller, 'touchend', touch(150, releaseY));
    expect(onPull).toHaveBeenLastCalledWith(0);
    expect(onNext).toHaveBeenCalledOnce();
  });

  it.each(['touchstart', 'touchmove'] as const)(
    'cancels an active swipe when %s reports two fingers',
    (type) => {
      const { scroller, onNext, onPull, onSwipe } = setup();
      dispatchTouch(scroller, 'touchstart', touch(250, 150));
      dispatchTouch(scroller, 'touchmove', touch(100, 150));
      expect(onSwipe).toHaveBeenLastCalledWith(-150, true);
      dispatchTouch(scroller, type, touch(100, 150), touch(200, 200));
      expect(onSwipe).toHaveBeenLastCalledWith(0, false);
      expect(onPull).toHaveBeenLastCalledWith(0);
      dispatchTouch(scroller, 'touchend', touch(100, 150));
      expect(onNext).not.toHaveBeenCalled();
    }
  );
});
