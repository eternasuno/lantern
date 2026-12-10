import { render } from '@solidjs/web';
import { createSignal, Show } from 'solid-js';
import { onTestFinished, vi } from 'vitest';
import { VirtualList, type VirtualListProps } from '../../src/ui/VirtualList';
import {
  installRestoreMetrics,
  ROW_HEIGHT,
  SCROLLER_CLASS,
  settleLayout,
} from './restore-helpers';

export const KEYS = ['a', 'b', 'c', 'd', 'e', 'f', 'g', 'h'];

export const mountRestoreList = async (
  restore?: VirtualListProps['restore'],
  heightOf: (key: string) => number = () => ROW_HEIGHT
) => {
  const metrics = installRestoreMetrics(heightOf);
  const reportRange = vi.fn<NonNullable<VirtualListProps['onRangeChange']>>();
  const [shown, setShown] = createSignal(true, { name: 'restoreTestShown' });
  const [keys, setKeys] = createSignal<ReadonlyArray<string>>(KEYS, {
    name: 'restoreTestKeys',
  });
  const [activeKey, setActiveKey] = createSignal<string | undefined>(
    undefined,
    {
      name: 'restoreTestActiveKey',
    }
  );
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
          onRangeChange={reportRange}
          activeKey={activeKey()}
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

  return { host, metrics, reportRange, setShown, setKeys, setActiveKey };
};
