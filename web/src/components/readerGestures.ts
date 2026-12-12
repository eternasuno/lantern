export interface GesturePoint {
  x: number;
  y: number;
  t: number; // Milliseconds.
}

type SwipeAction = 'back' | 'next';

type SwipePhase = 'pending' | 'horizontal' | 'rejected';

export const SWIPE = {
  edgeGuard: 24,
  lockDistance: 10,
  lockRatio: 1.5,
  commitDistance: 100,
  commitVelocity: 0.5,
  maxOffset: 120,
  resistance: 0.2,
} as const;

/** Damps a finger distance so the article approaches `SWIPE.maxOffset` but never reaches it. */
export function rubberBand(distance: number): number {
  const magnitude = Math.abs(distance);

  return (
    (Math.sign(distance) * SWIPE.maxOffset * magnitude) /
    (magnitude + SWIPE.maxOffset)
  );
}

/** The article offset at which a slow release commits the swipe. */
export const SWIPE_COMMIT_OFFSET = rubberBand(SWIPE.commitDistance);

export interface SwipeTracker {
  move(p: GesturePoint): { phase: SwipePhase; offset: number };
  end(p: GesturePoint): SwipeAction | null;
}

const velocitySampleInterval = 16;

function lockSwipe(dx: number, dy: number): SwipePhase {
  if (Math.hypot(dx, dy) < SWIPE.lockDistance) {
    return 'pending';
  }

  return Math.abs(dx) >= SWIPE.lockRatio * Math.abs(dy)
    ? 'horizontal'
    : 'rejected';
}

function shouldCommitSwipe(
  dx: number,
  release: GesturePoint,
  start: GesturePoint,
  samples: ReadonlyArray<GesturePoint>
): boolean {
  const distance = Math.abs(dx);
  if (distance === 0) {
    return false;
  }

  if (distance >= SWIPE.commitDistance) {
    return true;
  }

  if (distance < 3 * SWIPE.lockDistance) {
    return false;
  }

  const sample =
    samples.findLast(
      (sample) => release.t - sample.t >= velocitySampleInterval
    ) ?? start;
  const elapsed = release.t - sample.t;
  if (elapsed <= 0) {
    return false;
  }

  const velocity = (release.x - sample.x) / elapsed;

  return (
    Math.sign(velocity) === Math.sign(dx) &&
    Math.abs(velocity) >= SWIPE.commitVelocity
  );
}

/** `RD-GESTURE-1`: tracks a horizontal swipe and resolves its navigation on release. */
export function startSwipe(
  start: GesturePoint,
  opts: {
    viewportWidth: number;
    canNext: boolean;
  }
): SwipeTracker | null {
  const { viewportWidth, canNext } = opts;
  const startsAtEdge =
    start.x < SWIPE.edgeGuard || start.x > viewportWidth - SWIPE.edgeGuard;
  if (startsAtEdge) {
    return null;
  }

  let phase: SwipePhase = 'pending';
  const samples: Array<GesturePoint> = [];

  return {
    move: (p) => {
      const dx = p.x - start.x;
      if (phase === 'pending') {
        phase = lockSwipe(dx, p.y - start.y);
      }

      if (phase === 'rejected') {
        samples.length = 0;
        return { phase, offset: 0 };
      }

      samples.push(p);
      if (phase === 'pending') {
        return { phase, offset: 0 };
      }

      const offset = rubberBand(dx);

      return {
        phase,
        offset: dx > 0 || canNext ? offset : offset * SWIPE.resistance,
      };
    },
    end: (p) => {
      if (phase !== 'horizontal') {
        return null;
      }

      const dx = p.x - start.x;
      if (dx <= 0 && !canNext) {
        return null;
      }

      if (!shouldCommitSwipe(dx, p, start, samples)) {
        return null;
      }

      return dx > 0 ? 'back' : 'next';
    },
  };
}

export const PULL = { threshold: 80, resistance: 0.5 } as const;

export interface PullTracker {
  move(p: GesturePoint, atBottom: boolean): number;
  end(p: GesturePoint, atBottom: boolean): boolean;
}

type PullPhase = 'pending' | 'vertical' | 'rejected';

const lockPull = (start: GesturePoint, point: GesturePoint): PullPhase => {
  const dx = point.x - start.x;
  const dy = point.y - start.y;
  if (Math.hypot(dx, dy) < SWIPE.lockDistance) return 'pending';

  return Math.abs(dy) >= SWIPE.lockRatio * Math.abs(dx)
    ? 'vertical'
    : 'rejected';
};

/** `RD-GESTURE-2`: tracks an upward pull from the bottom of the article. */
export function startPull(start: GesturePoint, atBottom: boolean): PullTracker {
  let anchor = atBottom ? start.y : null;
  let phase: PullPhase = 'pending';

  const measurePull = (p: GesturePoint, atBottom: boolean): number => {
    if (anchor === null && atBottom) {
      anchor = p.y;
    }

    const pull =
      anchor === null ? 0 : Math.max(0, (anchor - p.y) * PULL.resistance);
    if (pull === 0 && !atBottom) {
      anchor = null;
    }

    return pull;
  };

  const move = (p: GesturePoint, atBottom: boolean): number => {
    if (phase === 'pending') phase = lockPull(start, p);
    if (phase === 'rejected') return 0;

    const pull = measurePull(p, atBottom);

    return phase === 'vertical' ? pull : 0;
  };

  return { move, end: (p, atBottom) => move(p, atBottom) >= PULL.threshold };
}
