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
  settleLayout,
  visibleRows,
} from './support/restore-helpers';

const KEYS = ['a', 'b', 'c', 'd', 'e', 'f', 'g', 'h'];

const PREPENDED = ['x', 'y', ...KEYS];

const BASE_ROWS = [
  ['c', -25],
  ['d', 75],
];

type RemountOptions = {
  keys?: ReadonlyArray<string>;
  revealKey?: string;
  activeKey?: string;
};

const mountList = async (heightOf = (_key: string): number => ROW_HEIGHT) => {
  const metrics = installRestoreMetrics(heightOf);
  const { restore, queueReveal } = createRestoreState();
  const reportRange = vi.fn<NonNullable<VirtualListProps['onRangeChange']>>();
  const [shown, setShown] = createSignal(true, { name: 'restoreTestShown' });
  const [keys, setKeys] = createSignal<ReadonlyArray<string>>(KEYS, {
    name: 'restoreTestKeys',
  });
  const [activeKey, setActiveKey] = createSignal<string | undefined>(
    undefined,
    { name: 'restoreTestActiveKey' }
  );
  const host = document.createElement('div');
  document.body.append(host);
  const dispose = render(
    () => (
      <Show when={shown()}>
        <VirtualList
          class={SCROLLER_CLASS}
          keys={keys()}
          estimateSize={ROW_HEIGHT}
          overscan={1}
          restore={restore}
          onRangeChange={reportRange}
          activeKey={activeKey()}
          activeIndex={keys().indexOf(activeKey() ?? '')}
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

  return {
    host,
    restore,
    reportRange,
    metrics,
    queueReveal,
    setShown,
    setKeys,
    setActiveKey,
  };
};

type Harness = Awaited<ReturnType<typeof mountList>>;

const hideAt = async (list: Harness, top: number) => {
  const scroller = requireScroller(list.host);
  list.metrics.setScrollTop(scroller, top);
  flush();
  await settleLayout();
  // A row mounted during a user scroll may first be measured by ResizeObserver.
  for (const row of scroller.querySelectorAll<HTMLElement>('[data-index]')) {
    list.metrics.notifyResize(row, row.offsetHeight);
  }

  flush();
  expect(scroller.scrollTop).toBe(top);
  const before = visibleRows(scroller);
  list.setShown(false);
  flush();
  expect(scroller.isConnected).toBe(false);

  return before;
};

const remount = async (list: Harness, options: RemountOptions = {}) => {
  list.setKeys(options.keys ?? KEYS);
  list.setActiveKey(options.activeKey);
  list.queueReveal(options.revealKey);
  list.reportRange.mockClear();
  list.metrics.scrollTo.mockClear();
  list.setShown(true);
  flush();
  const scroller = requireScroller(list.host);
  // TanStack writes its initial offset in the first configure, before the
  // queued restore runs. Count DOM scroll commands issued after that write.
  expect(list.metrics.scrollTo.mock.calls).toEqual([
    [{ top: 0, behavior: undefined }],
  ]);

  await settleLayout();
  const commands = list.metrics.scrollTo.mock.calls
    .slice(1)
    .map(([command]) => command.top);

  return { scroller, commands };
};

it('saves the partly visible anchor and measured sizes on teardown and clears the range', async () => {
  const heights: Record<string, number> = { a: 90, b: 110 };
  const list = await mountList((key) => heights[key] ?? ROW_HEIGHT);
  expect(await hideAt(list, 225)).toEqual(BASE_ROWS);

  expect(list.restore.save).toHaveBeenCalledExactlyOnceWith({
    anchor: expect.objectContaining({
      first: 2,
      offset: 225,
      rows: [
        expect.objectContaining({ key: 'c', start: 200, end: 300 }),
        expect.objectContaining({ key: 'd', start: 300, end: 400 }),
      ],
    }),
    sizes: [
      expect.objectContaining({ key: 'a', size: 90 }),
      expect.objectContaining({ key: 'b', size: 110 }),
    ],
  });
  expect(list.reportRange).toHaveBeenLastCalledWith(
    { start: 0, end: -1 },
    null
  );
});

it('restores the same visible rows and offsets after remount', async () => {
  const list = await mountList();
  expect(await hideAt(list, 225)).toEqual(BASE_ROWS);

  const { scroller, commands } = await remount(list);

  expect(scroller.scrollTop).toBe(225);
  expect(visibleRows(scroller)).toEqual(BASE_ROWS);
  expect(commands).toEqual([225]);
});

it('keeps the first visible row fixed after two rows are prepended', async () => {
  const list = await mountList();
  expect(await hideAt(list, 225)).toEqual(BASE_ROWS);

  const { scroller, commands } = await remount(list, { keys: PREPENDED });

  expect(scroller.scrollTop).toBe(425);
  expect(visibleRows(scroller)).toEqual(BASE_ROWS);
  expect(commands).toEqual([425]);
});

it('end-aligns a reveal target below the restored viewport with one command', async () => {
  const list = await mountList();
  await hideAt(list, 225);

  const { scroller, commands } = await remount(list, { revealKey: 'f' });

  expect(scroller.scrollTop).toBe(450);
  expect(visibleRows(scroller)).toEqual([
    ['e', -50],
    ['f', 50],
  ]);
  expect(commands).toEqual([450]);
});

it.each([
  {
    position: 'fully inside the viewport',
    top: 260,
    rows: [
      ['c', -60],
      ['d', 40],
      ['e', 140],
    ],
  },
  {
    position: 'exactly at the bottom edge',
    top: 250,
    rows: [
      ['c', -50],
      ['d', 50],
    ],
  },
])(
  'keeps the anchor when the reveal target is $position',
  async ({ top, rows }) => {
    const list = await mountList();
    expect(await hideAt(list, top)).toEqual(rows);

    const { scroller, commands } = await remount(list, { revealKey: 'd' });

    expect(scroller.scrollTop).toBe(top);
    expect(visibleRows(scroller)).toEqual(rows);
    expect(commands).toEqual([top]);
    expect(list.metrics.scrollTo).toHaveBeenLastCalledWith({
      top,
      behavior: 'instant',
    });
  }
);

it('restores only the anchor when the reveal key is missing', async () => {
  const list = await mountList();
  await hideAt(list, 225);

  const { scroller, commands } = await remount(list, { revealKey: 'missing' });

  expect(scroller.scrollTop).toBe(225);
  expect(visibleRows(scroller)).toEqual(BASE_ROWS);
  expect(commands).toEqual([225]);
});

it('stays at the top after prepending to a snapshot taken one pixel from the top', async () => {
  const list = await mountList();
  await hideAt(list, 1);
  expect(list.restore.save).toHaveBeenCalledExactlyOnceWith(
    expect.objectContaining({ anchor: undefined })
  );

  const { scroller, commands } = await remount(list, { keys: PREPENDED });

  expect(scroller.scrollTop).toBe(0);
  expect(visibleRows(scroller)).toEqual([
    ['x', 0],
    ['y', 100],
  ]);
  expect(commands).toEqual([]);
});

it('reveals the active row instead of the queued reveal key with one command', async () => {
  const list = await mountList();
  await hideAt(list, 225);

  const { scroller, commands } = await remount(list, {
    activeKey: 'g',
    revealKey: 'f',
  });

  expect(scroller.scrollTop).toBe(550);
  expect(visibleRows(scroller)).toEqual([
    ['f', -50],
    ['g', 50],
  ]);
  expect(commands).toEqual([550]);
});

it('keeps the next surviving anchor row at its saved offset', async () => {
  const list = await mountList();
  expect(await hideAt(list, 225)).toEqual(BASE_ROWS);

  const { scroller, commands } = await remount(list, {
    keys: KEYS.filter((key) => key !== 'c'),
  });

  expect(scroller.scrollTop).toBe(125);
  expect(visibleRows(scroller)).toEqual([
    ['b', -25],
    ['d', 75],
  ]);
  expect(commands).toEqual([125]);
});

it('restores the first visible row at its offset after reordering variable-height rows', async () => {
  const heights: Record<string, number> = { a: 80, b: 120, c: 130, d: 70 };
  const list = await mountList((key) => heights[key] ?? ROW_HEIGHT);
  expect(await hideAt(list, 225)).toEqual([
    ['c', -25],
    ['d', 105],
  ]);
  expect(
    list.restore.save.mock.calls[0]?.[0].sizes.map(({ key, size }) => [
      key,
      size,
    ])
  ).toEqual([
    ['a', 80],
    ['b', 120],
    ['c', 130],
    ['d', 70],
  ]);

  const { scroller, commands } = await remount(list, {
    keys: ['d', 'b', 'c', 'a', ...KEYS.slice(4)],
  });

  expect(scroller.scrollTop).toBe(215);
  expect(visibleRows(scroller)).toEqual([
    ['c', -25],
    ['a', 105],
  ]);
  expect(commands).toEqual([215]);
});
