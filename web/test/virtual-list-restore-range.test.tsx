import { render } from '@solidjs/web';
import { createSignal, flush, Show } from 'solid-js';
import { expect, it, onTestFinished, vi } from 'vitest';
import { VirtualList, type VirtualListProps } from '../src/ui/VirtualList';
import {
  createRestoreState,
  installRestoreMetrics,
  ROW_HEIGHT,
  requireScroller,
  SCROLLER_CLASS,
  settleCommit,
  settleLayout,
  visibleRows,
} from './support/restore-helpers';

const KEYS = ['a', 'b', 'c', 'd', 'e', 'f', 'g', 'h'];

const mountList = async (restore?: VirtualListProps['restore']) => {
  const metrics = installRestoreMetrics(() => ROW_HEIGHT);
  const report = vi.fn<NonNullable<VirtualListProps['onRangeChange']>>();
  const [shown, setShown] = createSignal(true);
  const [keys, setKeys] = createSignal<ReadonlyArray<string>>(KEYS);
  const host = document.createElement('div');
  document.body.append(host);
  const dispose = render(
    () => (
      <Show when={shown()}>
        <VirtualList
          class={SCROLLER_CLASS}
          keys={keys()}
          estimateSize={() => ROW_HEIGHT}
          restore={restore}
          onRangeChange={report}
          renderItem={(key) => <span>{key}</span>}
        />
      </Show>
    ),
    host
  );
  onTestFinished(() => {
    dispose();
    host.remove();
  });
  await settleLayout();

  return { host, metrics, report, setShown, setKeys };
};

it('does not publish an empty range on disposal without restore', async () => {
  const list = await mountList();
  expect(list.report).toHaveBeenLastCalledWith(
    { start: 0, end: KEYS.length - 1 },
    { first: 0, last: 1 }
  );
  list.report.mockClear();
  const scroller = requireScroller(list.host);

  list.setShown(false);
  flush();
  await settleCommit();

  expect(scroller.isConnected).toBe(false);
  expect(list.report).not.toHaveBeenCalled();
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
    const list = await mountList(restore);
    list.metrics.setScrollTop(requireScroller(list.host), from);
    await settleLayout();
    list.setShown(false);
    flush();
    list.report.mockClear();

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
    const firstNonEmpty = list.report.mock.calls.find(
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
