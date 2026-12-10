import { flush } from 'solid-js';
import { expect, it, vi } from 'vitest';
import {
  createRestoreState,
  requireScroller,
  settleCommit,
  settleLayout,
  visibleRows,
} from './support/restore-helpers';
import { KEYS, mountRestoreList } from './support/virtual-list-restore-fixture';

it('does not publish an empty range on disposal without restore', async () => {
  const list = await mountRestoreList();
  expect(list.reportRange).toHaveBeenLastCalledWith(
    { start: 0, end: KEYS.length - 1 },
    { first: 0, last: 1 }
  );
  list.reportRange.mockClear();
  const scroller = requireScroller(list.host);

  list.setShown(false);
  flush();
  await settleCommit();

  expect(scroller.isConnected).toBe(false);
  expect(list.reportRange).not.toHaveBeenCalled();
});

it.each([
  {
    movement: 'after scrolling to the anchor',
    from: 225,
    to: 425,
    first: 4,
    rows: [
      ['c', -25],
      ['d', 75],
    ],
  },
  {
    movement: 'when the restored viewport needs no scroll',
    from: 0,
    to: 0,
    first: 0,
    rows: [
      ['x', 0],
      ['y', 100],
    ],
  },
])(
  'first publishes the restored viewport $movement before any scroll event',
  async ({ from, to, first, rows }) => {
    const { restore } = createRestoreState();
    const list = await mountRestoreList(restore);
    list.metrics.setScrollTop(requireScroller(list.host), from);
    await settleLayout();
    list.setShown(false);
    flush();
    list.reportRange.mockClear();

    list.setKeys(['x', 'y', ...KEYS]);
    list.metrics.scrollTo.mockClear();
    list.setShown(true);
    flush();
    const scroller = requireScroller(list.host);
    expect(
      list.metrics.scrollTo.mock.calls.map(([command]) => command.top)
    ).toEqual([0]);
    const onScroll = vi.fn();
    scroller.addEventListener('scroll', onScroll);
    await settleCommit();

    expect(onScroll).not.toHaveBeenCalled();
    expect(scroller.scrollTop).toBe(to);
    expect(visibleRows(scroller)).toEqual(rows);
    const firstNonEmpty = list.reportRange.mock.calls.find(
      ([range]) => range.end >= range.start
    );
    expect(firstNonEmpty).toEqual([
      { start: 0, end: Math.min(KEYS.length + 1, first + 7) },
      { first, last: first + 1 },
    ]);
    if (from !== to) {
      await vi.advanceTimersToNextFrame();
      expect(onScroll).toHaveBeenCalledOnce();
    }

    await settleLayout();
    const commands = list.metrics.scrollTo.mock.calls
      .slice(1)
      .map(([command]) => command.top);
    expect(commands).toEqual(from === to ? [] : [to]);
  }
);
