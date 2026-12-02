import { render } from '@solidjs/web';
import { createSignal, flush } from 'solid-js';
import { afterEach, expect, it, vi } from 'vitest';
import { VirtualList } from '../src/ui';
import { installResizeObserver, sizeScroller } from './support/virtual-helpers';

interface MountedRows {
  scroller: HTMLDivElement;
  /** Reports a row's measured height the way a ResizeObserver would, then re-renders. */
  notifyRow: (id: string, height: number) => void;
}

let disposers: Array<() => void> = [];

const mountRows = (keys: () => ReadonlyArray<string>): MountedRows => {
  const notifyResize = installResizeObserver();
  const wrapper = document.createElement('div');
  document.body.append(wrapper);

  disposers.push(
    render(
      () => (
        <VirtualList
          keys={keys()}
          estimateSize={() => 100}
          renderItem={(key) => <div data-row-id={key}>{key}</div>}
        />
      ),
      wrapper
    )
  );
  flush();

  const scroller = wrapper.querySelector<HTMLDivElement>('.overflow-y-auto');
  if (scroller === null) throw new Error('missing scroller');
  sizeScroller(scroller, 600);
  notifyResize(scroller, 600);
  flush();
  return {
    scroller,
    notifyRow: (id, height) => {
      const row = rowNode(scroller, id)?.parentElement;
      if (!row) throw new Error(`missing row ${id}`);
      notifyResize(row, height);
      flush();
    },
  };
};

const rowNode = (scroller: HTMLDivElement, id: string): Element | null =>
  scroller.querySelector(`[data-row-id="${id}"]`);

/** Offset the row's positioning wrapper renders (`translateY`), in px. */
const offsetOf = (scroller: HTMLDivElement, id: string): number => {
  const transform = rowNode(scroller, id)?.parentElement?.style.transform ?? '';
  return Number(/translateY\((\d+(?:\.\d+)?)px\)/.exec(transform)?.[1]);
};

/** Lets queued microtasks run, so rows are measured before the test reports heights. */
const nextTask = (): Promise<void> =>
  new Promise((resolve) => setTimeout(resolve, 0));

afterEach(() => {
  for (const dispose of disposers) dispose();
  disposers = [];
  document.body.innerHTML = '';
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

it('VirtualList keeps row DOM and measured offsets per key across prepends, appends, and removals', async () => {
  const [keys, setKeys] = createSignal(['k0', 'k1', 'k2'], {
    name: 'offsetKeys',
  });
  const { scroller, notifyRow } = mountRows(keys);
  const before = keys().map((id) => rowNode(scroller, id));
  await nextTask();
  notifyRow('k0', 40);
  notifyRow('k1', 120);
  notifyRow('k2', 70);

  setKeys((current) => ['k9', ...current, 'k8']);
  flush();
  await nextTask();
  notifyRow('k9', 90);
  notifyRow('k8', 50);

  ['k0', 'k1', 'k2'].forEach((id, index) => {
    expect(rowNode(scroller, id)).toBe(before[index]);
    expect(rowNode(scroller, id)?.parentElement?.dataset.index).toBe(
      String(index + 1)
    );
  });
  expect(rowNode(scroller, 'k9')?.parentElement?.dataset.index).toBe('0');
  expect(rowNode(scroller, 'k8')?.parentElement?.dataset.index).toBe('4');
  expect(offsetOf(scroller, 'k0')).toBe(90);
  expect(offsetOf(scroller, 'k1')).toBe(130);
  expect(offsetOf(scroller, 'k2')).toBe(250);
  expect(offsetOf(scroller, 'k8')).toBe(320);

  setKeys((current) => current.filter((key) => key !== 'k1'));
  flush();

  expect(rowNode(scroller, 'k1')).toBeNull();
  expect(offsetOf(scroller, 'k0')).toBe(90);
  expect(offsetOf(scroller, 'k2')).toBe(130);
  expect(offsetOf(scroller, 'k8')).toBe(200);
});

it('VirtualList drops trailing rows cleanly when keys shrink', () => {
  const [keys, setKeys] = createSignal(['b0', 'b1', 'b2', 'b3', 'b4'], {
    name: 'shrinkKeys',
  });
  const { scroller } = mountRows(keys);

  const firstRow = rowNode(scroller, 'b0');
  const secondRow = rowNode(scroller, 'b1');
  expect(scroller.querySelectorAll('[data-index]')).toHaveLength(5);

  setKeys((current) => current.slice(0, 2));
  flush();

  expect(scroller.querySelectorAll('[data-index]')).toHaveLength(2);
  expect(firstRow?.isConnected).toBe(true);
  expect(rowNode(scroller, 'b0')).toBe(firstRow);
  expect(secondRow?.isConnected).toBe(true);
  expect(rowNode(scroller, 'b1')).toBe(secondRow);
});
