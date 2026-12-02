import { beforeEach, expect, it, vi } from 'vitest';
import { createAppHarness } from './support/app-harness';
import { makeFeed } from './support/state-fixture';

const harness = createAppHarness();
harness.installHarnessLifecycle();

const feeds = ['A', 'B'].map((id) => makeFeed({ id }));

beforeEach(() => {
  if (!HTMLElement.prototype.showPopover)
    HTMLElement.prototype.showPopover = () => undefined;
  vi.spyOn(window, 'confirm').mockReturnValue(true);
});

const button = (
  name: string,
  root: ParentNode = document
): HTMLButtonElement => {
  const found = [...root.querySelectorAll('button')].find(
    (item) =>
      item.textContent?.trim() === name ||
      item.getAttribute('aria-label') === name
  );
  if (!found) throw new Error(`Missing button ${name}`);
  return found;
};

const setup = async (path: string) => {
  const { feedsApi } = harness.api;
  const deletion = Promise.withResolvers<void>();
  vi.mocked(feedsApi.remove).mockReturnValue(deletion.promise);
  vi.mocked(feedsApi.list).mockResolvedValue(feeds);
  const app = harness.mountApp(path);
  await harness.settle();
  return { ...app, resolveDelete: deletion.resolve };
};

const deleteFromRowMenu = async (name: string): Promise<void> => {
  const row = button(`Feed ${name}`).parentElement;
  if (!row) throw new Error('Missing feed row');
  button('更多操作', row).click();
  await harness.settle();
  button('删除 RSS 源').click();
  await harness.settle();
};

it('preserves a changed unread filter when a pending delete navigates', async () => {
  const { resolveDelete, history } = await setup('/feed/A');
  await deleteFromRowMenu('A');
  button('只显示未读').click();
  await harness.settle();
  expect(harness.api.feedsApi.remove).toHaveBeenCalledExactlyOnceWith('A');
  resolveDelete();
  await harness.settle();
  expect(history.get()).toBe('/all?all');
});
