import { expect, it, vi } from 'vitest';
import { must, typeInto } from './support/a2-dom';
import {
  browserlessUrl,
  settingsWithBrowserless,
  settingsWithoutBrowserless,
} from './support/a2-settings';
import { createAppHarness } from './support/app-harness';

const harness = createAppHarness({ settleTimes: 1 });
const { settle, mountApp } = harness;
harness.installHarnessLifecycle();

const SAVE = '保存 Browserless 设置';
const CLEAR = '清除 Browserless 设置';
const DELETE_TOKEN = '删除 Token';

const click = (element: HTMLElement): void => {
  element.click();
  harness.modules.solid.flush();
};

const btn = (root: ParentNode, text: string): HTMLButtonElement => {
  const found = Array.from(root.querySelectorAll('button')).find((el) =>
    el.textContent?.includes(text)
  );
  if (found === undefined) throw new Error(`button ${text} missing`);

  return found;
};

const buttonTexts = (root: ParentNode): Array<string> =>
  Array.from(root.querySelectorAll('button'), (el) =>
    String(el.textContent).trim()
  );

const toastMessage = (): string | undefined =>
  harness.modules.ui.currentToast()?.message;

const mountBrowserless = async (settings = settingsWithBrowserless) => {
  vi.mocked(harness.api.settingsApi.get).mockResolvedValue(settings);
  const { container } = mountApp('/settings');
  await settle(4);
  click(must<HTMLButtonElement>(container, 'nav button:nth-of-type(3)'));
  const card = must<HTMLFormElement>(
    container,
    'section[aria-label="外部服务"] form:first-child'
  );

  return { container, card };
};

it('settings browserless: renders the saved settings as the first services card', async () => {
  const { container, card } = await mountBrowserless();
  const forms = container.querySelectorAll(
    'section[aria-label="外部服务"] form'
  );
  expect(forms[0]).toBe(card);
  expect(card.textContent).toContain('Browserless：已保存');
  expect(card.textContent).toContain(
    '直接抓取失败（如遇到人机验证）时，自动改用 Browserless 抓取。'
  );

  const url = must<HTMLInputElement>(card, 'input[type="url"]');
  expect([url.value, url.required, url.placeholder]).toEqual([
    browserlessUrl,
    true,
    'https://production-sfo.browserless.io',
  ]);
  const token = must<HTMLInputElement>(card, 'input[type="password"]');
  expect([token.value, token.placeholder, token.autocomplete]).toEqual([
    '',
    '留空则保持已保存的 Token',
    'new-password',
  ]);
  const proxy = must<HTMLInputElement>(card, 'input[type="checkbox"]');
  expect(proxy.checked).toBe(false);
  expect(proxy.classList.contains('toggle')).toBe(true);
  expect(must(card, `label[for="${proxy.id}"]`).textContent).toBe(
    '使用住宅代理'
  );
  expect(card.textContent).toContain(
    '提高通过人机验证的成功率，Browserless 云服务会额外计费。'
  );
  expect(buttonTexts(card)).toEqual([DELETE_TOKEN, CLEAR, SAVE]);
});

it('settings browserless: shows delete-token and clear buttons only when they apply', async () => {
  const none = await mountBrowserless(settingsWithoutBrowserless);
  expect(none.card.textContent).toContain('Browserless：未保存');
  expect(must<HTMLInputElement>(none.card, 'input[type="url"]').value).toBe('');
  expect(
    must<HTMLInputElement>(none.card, 'input[type="checkbox"]').checked
  ).toBe(false);
  expect(buttonTexts(none.card)).toEqual([SAVE]);

  const tokenless = await mountBrowserless({
    ...settingsWithBrowserless,
    browserless: {
      url: browserlessUrl,
      tokenConfigured: false,
      residentialProxy: true,
    },
  });
  expect(tokenless.card.textContent).toContain('Browserless：已保存');
  expect(
    must<HTMLInputElement>(tokenless.card, 'input[type="checkbox"]').checked
  ).toBe(true);
  expect(buttonTexts(tokenless.card)).toEqual([CLEAR, SAVE]);
});

it('settings browserless: saves the typed URL, token and proxy flag', async () => {
  const saveBrowserless = vi.mocked(harness.api.settingsApi.saveBrowserless);
  saveBrowserless.mockResolvedValue(undefined);
  const { card } = await mountBrowserless(settingsWithoutBrowserless);

  typeInto(card, 'input[type="url"]', browserlessUrl);
  harness.modules.solid.flush();
  typeInto(card, 'input[type="password"]', 'bl-secret');
  harness.modules.solid.flush();
  click(must<HTMLInputElement>(card, 'input[type="checkbox"]'));
  click(btn(card, SAVE));
  await settle(4);

  expect(saveBrowserless.mock.calls).toStrictEqual([
    [{ url: browserlessUrl, token: 'bl-secret', residentialProxy: true }],
  ]);
  expect(must<HTMLInputElement>(card, 'input[type="password"]').value).toBe('');
  expect(must<HTMLInputElement>(card, 'input[type="url"]').value).toBe(
    browserlessUrl
  );
  expect(card.textContent).toContain('Browserless：已保存');
  expect(buttonTexts(card)).toEqual([DELETE_TOKEN, CLEAR, SAVE]);
  expect(toastMessage()).toBe('Browserless 设置已保存');
});

it('settings browserless: omits a blank token so the stored one is kept', async () => {
  const saveBrowserless = vi.mocked(harness.api.settingsApi.saveBrowserless);
  saveBrowserless.mockResolvedValue(undefined);
  const { card } = await mountBrowserless();

  click(must<HTMLInputElement>(card, 'input[type="checkbox"]'));
  click(btn(card, SAVE));
  await settle(4);

  expect(saveBrowserless.mock.calls).toStrictEqual([
    [{ url: browserlessUrl, token: undefined, residentialProxy: true }],
  ]);
  expect(buttonTexts(card)).toEqual([DELETE_TOKEN, CLEAR, SAVE]);
});

it('settings browserless: deletes only the token, without confirmation', async () => {
  const confirm = vi.spyOn(window, 'confirm');
  const { deleteBrowserlessToken, deleteBrowserless } = harness.api.settingsApi;
  vi.mocked(deleteBrowserlessToken).mockResolvedValue(undefined);
  const { card } = await mountBrowserless();

  click(btn(card, DELETE_TOKEN));
  await settle(4);

  expect(deleteBrowserlessToken).toHaveBeenCalledExactlyOnceWith();
  expect(deleteBrowserless).not.toHaveBeenCalled();
  expect(confirm).not.toHaveBeenCalled();
  expect(buttonTexts(card)).toEqual([CLEAR, SAVE]);
  expect(card.textContent).toContain('Browserless：已保存');
  expect(must<HTMLInputElement>(card, 'input[type="url"]').value).toBe(
    browserlessUrl
  );
  expect(toastMessage()).toBe('Browserless Token 已删除');
});

it('settings browserless: clears the settings only after confirmation', async () => {
  const confirm = vi
    .spyOn(window, 'confirm')
    .mockReturnValueOnce(false)
    .mockReturnValueOnce(true);
  const { deleteBrowserlessToken, deleteBrowserless } = harness.api.settingsApi;
  vi.mocked(deleteBrowserless).mockResolvedValue(undefined);
  const { card } = await mountBrowserless();

  click(btn(card, CLEAR));
  await settle(2);
  expect(confirm.mock.calls[0]?.[0]).toContain('清除 Browserless 设置？');
  expect(deleteBrowserless).not.toHaveBeenCalled();
  expect(deleteBrowserlessToken).not.toHaveBeenCalled();
  expect(card.textContent).toContain('Browserless：已保存');

  click(btn(card, CLEAR));
  await settle(4);
  expect(deleteBrowserless).toHaveBeenCalledExactlyOnceWith();
  expect(deleteBrowserlessToken).not.toHaveBeenCalled();
  expect(card.textContent).toContain('Browserless：未保存');
  expect(must<HTMLInputElement>(card, 'input[type="url"]').value).toBe('');
  expect(must<HTMLInputElement>(card, 'input[type="checkbox"]').checked).toBe(
    false
  );
  expect(buttonTexts(card)).toEqual([SAVE]);
  expect(toastMessage()).toBe('Browserless 设置已清除');
});

it('settings browserless: leaving the section discards unsaved edits', async () => {
  const confirm = vi.spyOn(window, 'confirm').mockReturnValue(true);
  const { container, card } = await mountBrowserless();

  typeInto(card, 'input[type="url"]', 'https://other.example.com');
  harness.modules.solid.flush();
  typeInto(card, 'input[type="password"]', 'typed-secret');
  harness.modules.solid.flush();
  click(must<HTMLInputElement>(card, 'input[type="checkbox"]'));
  click(must<HTMLButtonElement>(container, 'nav button:nth-of-type(1)'));
  expect(confirm).toHaveBeenCalledTimes(1);
  expect(
    must(container, 'nav button[aria-current="page"]').textContent
  ).toContain('文章与订阅');

  click(must<HTMLButtonElement>(container, 'nav button:nth-of-type(3)'));
  expect(must<HTMLInputElement>(card, 'input[type="url"]').value).toBe(
    browserlessUrl
  );
  expect(must<HTMLInputElement>(card, 'input[type="password"]').value).toBe('');
  expect(must<HTMLInputElement>(card, 'input[type="checkbox"]').checked).toBe(
    false
  );
});
