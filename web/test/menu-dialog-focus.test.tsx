import { beforeEach, expect, it, vi } from 'vitest';
import type { SavedPage } from '../src/api';
import { button } from './support/a2-dom';
import { createAppHarness } from './support/app-harness';
import { makeFeed } from './support/state-fixture';

beforeEach(() => {
  if (!HTMLElement.prototype.showPopover)
    HTMLElement.prototype.showPopover = () => undefined;
});

const harness = createAppHarness();

const feed = makeFeed({ id: 'feed-1', title: 'Example feed' });

async function chooseBookmarks(html: string): Promise<HTMLButtonElement> {
  const { container } = harness.mountApp('/later');
  await harness.settle();
  const input = container.querySelector<HTMLInputElement>(
    'input[accept=".html,.htm"]'
  );
  const trigger = button(
    '稍后阅读'
  ).parentElement?.querySelector<HTMLButtonElement>(
    'button[aria-label="更多操作"]'
  );
  if (!input || !trigger) throw new Error('Missing bookmark controls');

  const picker = vi.spyOn(input, 'click');
  harness.click(trigger);
  harness.click(button('导入…'));
  expect(picker).toHaveBeenCalledOnce();
  expect(input.isConnected).toBe(true);
  const file = new File([html], 'bookmarks.html');
  Object.defineProperty(input, 'files', { value: [file] });
  input.dispatchEvent(new Event('change', { bubbles: true }));
  await harness.settle();

  return trigger;
}

it('keeps the empty file notice visible after a menu import', async () => {
  await chooseBookmarks('');
  expect(document.body.textContent).toContain('文件中没有可导入的链接');
});

it('shows disabled bookmark progress in the menu until the import ends', async () => {
  const pending = Promise.withResolvers<SavedPage>();
  const { savedPagesApi, ApiError } = harness.api;
  vi.mocked(savedPagesApi.create).mockReturnValueOnce(pending.promise);
  const trigger = await chooseBookmarks('<a href="https://example.org/">A</a>');
  expect(document.body.textContent).toContain(
    '正在导入书签，可在设置中查看进度和失败的链接'
  );
  harness.click(trigger);
  await harness.settle();
  expect(button('正在导入 1/1').disabled).toBe(true);
  pending.reject(new ApiError('WebpageFetcherError', 422));
  await harness.settle();
  expect(button('导入…').disabled).toBe(false);
});

const openFolderDialog = async (): Promise<HTMLButtonElement> => {
  vi.mocked(harness.api.feedsApi.list).mockResolvedValue([feed]);
  harness.mountApp('/later');
  await harness.settle();
  const row = button('Example feed').parentElement;
  const trigger = row?.querySelector<HTMLButtonElement>(
    'button[aria-label="更多操作"]'
  );
  if (!trigger) throw new Error('Missing menu trigger');
  trigger.focus();
  trigger.click();
  await harness.settle();
  button('移动到').click();
  await harness.settle();
  const item = button('新建目录');
  item.focus();
  item.click();
  await harness.settle();
  expect(document.querySelector('[role="dialog"]')).not.toBeNull();
  return trigger;
};

it('returns focus to the menu trigger after closing the folder dialog', async () => {
  const trigger = await openFolderDialog();
  button('关闭').click();
  await harness.settle();
  expect(document.activeElement).toBe(trigger);
});

it('focuses the main landmark when the menu trigger is removed', async () => {
  const trigger = await openFolderDialog();
  trigger.remove();
  button('关闭').click();
  await harness.settle();
  expect(document.activeElement).toBe(document.querySelector('main'));
});

it('falls back to the main landmark when the menu trigger is not focusable', async () => {
  const trigger = await openFolderDialog();
  trigger.disabled = true;
  button('关闭').click();
  await harness.settle();
  expect(document.activeElement).toBe(document.querySelector('main'));
});
