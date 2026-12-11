import { createComponent, flush } from 'solid-js';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { must } from './support/a2-dom';
import { mount, setupInteractions } from './support/list-helpers';
import { installMediaQuery } from './support/media-query';
import {
  createStateTestContext,
  makePage,
  uuid,
} from './support/state-fixture';

const touch = (clientX: number, clientY: number): Touch =>
  ({ clientX, clientY }) as Touch;

const dispatchTouch = (
  target: HTMLElement,
  type: 'touchstart' | 'touchmove' | 'touchend',
  point: Touch
): TouchEvent => {
  const event = new TouchEvent(type, {
    bubbles: true,
    cancelable: true,
    touches: type === 'touchend' ? [] : [point],
    changedTouches: [point],
  });
  target.dispatchEvent(event);

  return event;
};

beforeEach(() => {
  vi.stubGlobal('innerWidth', 400);
});

afterEach(() => {
  vi.unstubAllGlobals();
});

const ctx = createStateTestContext();
const first = makePage({ id: uuid(2), read: true });
const last = makePage({ id: uuid(1), read: true });
const hintSelector = '.overflow-y-auto ~ [aria-hidden="true"]';

const mountSwipeReader = async (page: typeof first) => {
  const media = installMediaQuery();
  media.setWide(false);
  await ctx.fresh();
  const { ReaderView: SwipeReaderView } = await import(
    '../src/components/ReaderView'
  );
  const scope = { kind: 'later' } as const;
  await ctx.queueLoadedLibrary({ scope, items: [first, last] });
  vi.mocked(ctx.api.savedPagesApi.getById).mockResolvedValueOnce(page);
  await ctx.state.openArticleByRoute(scope, page.id);
  const container = mount(() =>
    createComponent(SwipeReaderView, {
      article: { ...page, kind: 'later' },
      nav: {
        listUrl: () => '/later',
        laterUrl: () => '/later',
        articleUrl: (id) => `/later/${id}`,
        onNavigate: vi.fn(),
      },
      onDelete: vi.fn(),
    })
  );
  const scroller = must<HTMLElement>(container, '.overflow-y-auto');
  Object.defineProperty(scroller, 'clientWidth', { value: 300 });

  return { container, scroller };
};

describe('RD-GESTURE-1 swipe hint', () => {
  setupInteractions();

  it.each([
    { direction: 'back', side: 'left-0', sign: 1 },
    { direction: 'next', side: 'right-0', sign: -1 },
  ])(
    'shows the $direction hint as the swipe progresses and hides it on release',
    async ({ side, sign }) => {
      const { container, scroller } = await mountSwipeReader(first);
      expect(ctx.state.adjacentArticleIds().nextId).toBe(last.id);
      expect(container.querySelector(hintSelector)).toBeNull();

      dispatchTouch(scroller, 'touchstart', touch(200, 150));
      dispatchTouch(scroller, 'touchmove', touch(200 + sign * 45, 150));
      flush();

      const hint = must<HTMLElement>(container, hintSelector);
      const circle = must<HTMLElement>(hint, 'div:has(> svg)');
      expect(hint.classList.contains(side)).toBe(true);
      expect(hint.style.opacity).toBe('0.5');
      expect(circle.classList.contains('text-base-content/70')).toBe(true);
      expect(circle.classList.contains('text-primary')).toBe(false);

      const release = touch(200 + sign * 120, 150);
      dispatchTouch(scroller, 'touchmove', release);
      flush();
      expect(hint.style.opacity).toBe('1');
      expect(circle.classList.contains('text-primary')).toBe(true);

      dispatchTouch(scroller, 'touchend', release);
      flush();
      expect(container.querySelector(hintSelector)).toBeNull();
    }
  );

  it('hides the next hint during a leftward drag on the last article', async () => {
    const { container, scroller } = await mountSwipeReader(last);
    expect(ctx.state.adjacentArticleIds().nextId).toBeNull();

    dispatchTouch(scroller, 'touchstart', touch(200, 150));
    const move = dispatchTouch(scroller, 'touchmove', touch(80, 150));
    flush();

    expect(move.defaultPrevented).toBe(true);
    expect(container.querySelector(hintSelector)).toBeNull();
  });
});
