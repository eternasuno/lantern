import { describe, expect, it } from 'vitest';
import {
  rubberBand,
  startPull,
  startSwipe,
} from '../src/components/readerGestures';

const swipeOptions = {
  viewportWidth: 400,
  canNext: true,
};

function swipePoint(dx: number, dy: number, t: number) {
  return { x: 200 + dx, y: 100 + dy, t };
}

function beginSwipe(options = swipeOptions) {
  const swipe = startSwipe(swipePoint(0, 0, 0), options);
  if (!swipe) {
    throw new Error('Expected a swipe tracker');
  }

  return swipe;
}

describe('RD-GESTURE-1 swipe tracking', () => {
  it.each([23, 377])('ignores a start at x=%i inside the edge guard', (x) => {
    expect(startSwipe({ x, y: 0, t: 0 }, swipeOptions)).toBeNull();
  });

  it.each([24, 376])('accepts a start at the edge guard boundary x=%i', (x) => {
    expect(startSwipe({ x, y: 0, t: 0 }, swipeOptions)).not.toBeNull();
  });

  it.each([
    { dx: 10, dy: 0, phase: 'horizontal', offset: rubberBand(10) },
    { dx: 9, dy: 6, phase: 'horizontal', offset: rubberBand(9) },
    { dx: 6, dy: 8, phase: 'rejected', offset: 0 },
  ])('locks $phase at ($dx, $dy)', ({ dx, dy, phase, offset }) => {
    const swipe = beginSwipe();
    expect(swipe.move(swipePoint(8, 4, 10))).toEqual({
      phase: 'pending',
      offset: 0,
    });
    expect(swipe.move(swipePoint(dx, dy, 20))).toEqual({ phase, offset });
    expect(swipe.move(swipePoint(110, 110, 30))).toEqual({
      phase,
      offset: phase === 'horizontal' ? rubberBand(110) : 0,
    });
    expect(swipe.move(swipePoint(110, 0, 40))).toEqual({
      phase,
      offset: phase === 'horizontal' ? rubberBand(110) : 0,
    });
    expect(swipe.end(swipePoint(110, 0, 500))).toBe(
      phase === 'horizontal' ? 'back' : null
    );
  });

  it('damps the offset so it approaches but never reaches the limit', () => {
    const swipe = beginSwipe();
    const offsets = [20, 100, 160].map(
      (dx, t) => swipe.move(swipePoint(dx, 0, t + 1)).offset
    );
    expect(offsets[0]).toBeCloseTo(17.14, 2);
    expect(offsets[1] - offsets[0]).toBeGreaterThan(offsets[2] - offsets[1]);
    expect(rubberBand(10_000)).toBeLessThan(120);
    expect(rubberBand(-10_000)).toBeGreaterThan(-120);
  });

  it('resists and rejects a swipe toward an absent next article', () => {
    const swipe = beginSwipe({ ...swipeOptions, canNext: false });
    expect(swipe.move(swipePoint(-80, 0, 100))).toEqual({
      phase: 'horizontal',
      offset: rubberBand(-80) * 0.2,
    });
    expect(swipe.end(swipePoint(-80, 0, 101))).toBeNull();
  });
});

describe('RD-GESTURE-1 swipe release', () => {
  it.each([
    { dx: 100, action: 'back' },
    { dx: -100, action: 'next' },
    { dx: 99, action: null },
  ])(
    'uses the fixed distance threshold for a slow release at $dx px',
    ({ dx, action }) => {
      const swipe = beginSwipe();
      swipe.move(swipePoint(dx, 0, 500));
      expect(swipe.end(swipePoint(dx, 0, 1000))).toBe(action);
    }
  );

  it.each([
    { sampleX: 22, releaseX: 30, action: 'back' },
    { sampleX: -22, releaseX: -30, action: 'next' },
    { sampleX: 23, releaseX: 30, action: null },
    { sampleX: 21, releaseX: 29, action: null },
    { sampleX: 38, releaseX: 30, action: null },
  ])(
    'uses the most recent eligible sample for release at $releaseX from $sampleX',
    ({ sampleX, releaseX, action }) => {
      const swipe = beginSwipe();
      swipe.move(swipePoint(releaseX, 0, 50));
      swipe.move(swipePoint(sampleX, 0, 84));
      swipe.move(swipePoint(releaseX, 0, 99));
      expect(swipe.end(swipePoint(releaseX, 0, 100))).toBe(action);
    }
  );

  it('uses the start sample when all move samples are too recent', () => {
    const swipe = beginSwipe();
    swipe.move(swipePoint(30, 0, 55));
    expect(swipe.end(swipePoint(30, 0, 60))).toBe('back');
  });

  it('keeps a pending gesture uncommitted at release', () => {
    const swipe = beginSwipe();
    swipe.move(swipePoint(5, 0, 10));
    expect(swipe.end(swipePoint(80, 0, 20))).toBeNull();
  });

  it('uses the final direction after crossing the start point', () => {
    const swipe = beginSwipe({ ...swipeOptions, canNext: false });
    expect(swipe.move(swipePoint(-50, 0, 20))).toEqual({
      phase: 'horizontal',
      offset: rubberBand(-50) * 0.2,
    });
    expect(swipe.move(swipePoint(0, 0, 40))).toEqual({
      phase: 'horizontal',
      offset: 0,
    });
    expect(swipe.move(swipePoint(100, 0, 60))).toEqual({
      phase: 'horizontal',
      offset: rubberBand(100),
    });
    expect(swipe.end(swipePoint(100, 0, 500))).toBe('back');
  });
});

const pullPoint = (y: number, x = 200) => ({ x, y, t: 0 });

describe('RD-GESTURE-2 pull', () => {
  it.each([
    { y: 41, distance: 79.5, commit: false },
    { y: 40, distance: 80, commit: true },
    { y: 30, distance: 85, commit: true },
  ])(
    'starts at the bottom and evaluates a pull of $distance px',
    ({ y, distance, commit }) => {
      const pull = startPull(pullPoint(200), true);
      expect(pull.move(pullPoint(y), true)).toBe(distance);
      expect(pull.end(pullPoint(y), true)).toBe(commit);
    }
  );

  it('anchors only after reaching the bottom mid-gesture', () => {
    const pull = startPull(pullPoint(400), false);
    expect(pull.move(pullPoint(300), false)).toBe(0);
    expect(pull.move(pullPoint(200), true)).toBe(0);
    expect(pull.move(pullPoint(40), true)).toBe(80);
    expect(pull.end(pullPoint(40), true)).toBe(true);
  });

  it('keeps a positive pull off the bottom and reanchors after it resets', () => {
    const pull = startPull(pullPoint(200), true);
    expect(pull.move(pullPoint(40), true)).toBe(80);
    expect(pull.move(pullPoint(50), false)).toBe(75);
    expect(pull.move(pullPoint(210), false)).toBe(0);
    expect(pull.move(pullPoint(180), false)).toBe(0);
    expect(pull.end(pullPoint(180), false)).toBe(false);
    expect(pull.move(pullPoint(170), true)).toBe(0);
    expect(pull.move(pullPoint(150), true)).toBe(10);
  });

  it.each([
    { x: 210, y: 200 },
    { x: 210, y: 190 },
  ])('rejects a bottom drag that locks at ($x, $y)', ({ x, y }) => {
    const pull = startPull(pullPoint(200), true);
    expect(pull.move(pullPoint(y, x), true)).toBe(0);
    expect(pull.move(pullPoint(30), true)).toBe(0);
    expect(pull.end(pullPoint(30), true)).toBe(false);
  });

  it.each([
    { moveY: 30, releaseY: 50, commit: false },
    { moveY: 50, releaseY: 30, commit: true },
  ])(
    'uses the release position at y=$releaseY',
    ({ moveY, releaseY, commit }) => {
      const pull = startPull(pullPoint(200), true);
      pull.move(pullPoint(moveY), true);
      expect(pull.end(pullPoint(releaseY), true)).toBe(commit);
    }
  );
});
