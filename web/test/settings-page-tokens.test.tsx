import { afterEach, expect, it, vi } from 'vitest';
import type { ApiToken } from '../src/api';
import { findButton, must } from './support/a2-dom';
import { createAppHarness } from './support/app-harness';
import { uuid } from './support/state-fixture';

const harness = createAppHarness({ settleTimes: 1 });
const { click, settle } = harness;
harness.installHarnessLifecycle();
afterEach(() => vi.unstubAllGlobals());

const tokenOf = (index: number): ApiToken => ({
  id: uuid(index),
  name: `Shortcut ${index}`,
  createdAt: '2026-12-10T12:00:00Z',
});
const dialog = () => must(document.body, '[role="dialog"]');
const apiTab = (container: ParentNode) =>
  findButton(must(container, 'nav'), 'API');
const toast = (message: string, variant: 'success' | 'error') => {
  expect(harness.modules.ui.currentToast()).toMatchObject({ message, variant });
};

const mountTokenSettings = async (tokens: Array<ApiToken> = []) => {
  vi.mocked(harness.api.settingsApi.listTokens).mockResolvedValue(tokens);
  const { container } = harness.mountApp('/settings');
  await settle();

  return container;
};

const enterApiSection = async (container: ParentNode) => {
  click(apiTab(container));
  await settle();

  return must(container, 'section[aria-label="API"]');
};

const mountTokens = async (tokens: Array<ApiToken> = []) => {
  const container = await mountTokenSettings(tokens);

  return { container, panel: await enterApiSection(container) };
};

const startCreate = (panel: ParentNode): HTMLInputElement => {
  click(findButton(panel, '生成 Token'));
  return must<HTMLInputElement>(dialog(), 'input[name="name"]');
};

it('loads on every entry and switches without a draft prompt', async () => {
  const confirm = vi.spyOn(window, 'confirm');
  const { listTokens } = harness.api.settingsApi;
  const container = await mountTokenSettings();
  expect(listTokens).not.toHaveBeenCalled();
  const panel = await enterApiSection(container);
  expect(listTokens).toHaveBeenCalledTimes(1);
  expect(panel.textContent).toContain('还没有 Token');
  expect(must(panel, 'pre code').textContent).toContain(
    `${window.location.origin}/external/api/saved-pages`
  );
  click(findButton(must(container, 'nav'), '文章与订阅'));
  click(apiTab(container));
  await settle();
  expect(listTokens).toHaveBeenCalledTimes(2);
  expect(confirm).not.toHaveBeenCalled();
});

it('shows the secret once, copies it, reports clipboard errors, and clears it on close', async () => {
  const { panel } = await mountTokens();
  const item = tokenOf(1);
  const token = 'lt_test_secret';
  const writeText = vi
    .fn<(text: string) => Promise<void>>()
    .mockResolvedValueOnce(undefined)
    .mockRejectedValueOnce(new Error('clipboard denied'));
  vi.stubGlobal('navigator', { clipboard: { writeText } });
  vi.mocked(harness.api.settingsApi.createToken).mockResolvedValue({
    item,
    token,
  });

  const name = startCreate(panel);
  expect(name.required).toBe(true);
  name.value = item.name;
  click(findButton(dialog(), '生成'));
  await settle();

  expect(dialog().textContent).toContain('Token 已生成');
  const field = must<HTMLInputElement>(dialog(), 'input[readonly]');
  expect(field.value).toBe(token);
  expect(field.selectionEnd).toBe(token.length);
  click(findButton(dialog(), '复制'));
  await settle();
  expect(writeText).toHaveBeenCalledExactlyOnceWith(token);
  toast('已复制', 'success');
  click(findButton(dialog(), '复制'));
  await settle();
  toast('复制失败，请手动选择复制', 'error');
  click(findButton(dialog(), '完成'));
  expect(document.querySelector('[role="dialog"]')).toBeNull();
  expect(startCreate(panel).value).toBe('');
  expect(dialog().querySelector('input[readonly]')).toBeNull();
});

it('keeps the name form open on generation failure', async () => {
  const { panel } = await mountTokens();
  const { ApiError, settingsApi } = harness.api;
  vi.mocked(settingsApi.createToken).mockRejectedValue(
    new ApiError('InvalidAPITokenName', 400)
  );
  const name = startCreate(panel);
  name.value = '   ';
  click(findButton(dialog(), '生成'));
  await settle();

  expect(dialog().contains(name)).toBe(true);
  expect(name.disabled).toBe(false);
  toast('请输入 1–64 个字符的名称', 'error');
});

it('requires confirmation to revoke and updates the row and count', async () => {
  const item = tokenOf(1);
  const { panel } = await mountTokens([item]);
  const remove = vi
    .mocked(harness.api.settingsApi.deleteToken)
    .mockResolvedValue(undefined);
  const confirm = vi
    .spyOn(window, 'confirm')
    .mockReturnValueOnce(false)
    .mockReturnValueOnce(true);
  const revoke = must<HTMLButtonElement>(
    panel,
    'button[aria-label="撤销 Token「Shortcut 1」"]'
  );
  expect(panel.textContent).toContain('1 / 20');
  expect(panel.textContent).toContain('创建于');
  click(revoke);
  expect(remove).not.toHaveBeenCalled();
  expect(confirm).toHaveBeenCalledExactlyOnceWith(
    '撤销 Token「Shortcut 1」？使用它的应用将无法再调用 API。'
  );

  click(revoke);
  await settle();
  expect(remove).toHaveBeenCalledExactlyOnceWith(item.id);
  expect(panel.textContent).toContain('还没有 Token');
  expect(panel.textContent).toContain('0 / 20');
  toast('Token 已撤销', 'success');
});

it('disables generation at the token limit', async () => {
  const { panel } = await mountTokens(
    Array.from({ length: 20 }, (_, index) => tokenOf(index))
  );
  expect(findButton(panel, '生成 Token').disabled).toBe(true);
  expect(panel.textContent).toContain('20 / 20');
  expect(panel.textContent).toContain(
    '最多 20 个 Token，请先撤销不再使用的 Token。'
  );
});
