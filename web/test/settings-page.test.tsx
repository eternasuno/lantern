import { describe, expect, it, vi } from 'vitest';
import type { Settings } from '../src/api';
import { settingsWithoutBrowserless } from './support/a2-settings';
import { createAppHarness } from './support/app-harness';

const harness = createAppHarness();
const { settle } = harness;
harness.installHarnessLifecycle();

const mountSettings = async () => {
  vi.mocked(harness.api.settingsApi.get).mockResolvedValue(
    settingsWithoutBrowserless
  );
  const result = harness.mountApp('/settings');
  await settle(4);
  return result;
};

const navBtn = (root: ParentNode, index: number): HTMLButtonElement => {
  const btn = root.querySelector<HTMLButtonElement>(
    `nav button:nth-of-type(${index + 1})`
  );
  if (btn === null) throw new Error(`missing nav button ${index}`);

  return btn;
};

const findButton = (root: ParentNode, text: string): HTMLButtonElement => {
  const btn = Array.from(
    root.querySelectorAll<HTMLButtonElement>('button')
  ).find((el) => el.textContent?.includes(text));
  if (btn === undefined) throw new Error(`missing button ${text}`);

  return btn;
};

const setInput = (
  root: ParentNode,
  selector: string,
  value: string,
  index = 0
): void => {
  const el = root.querySelectorAll<HTMLInputElement>(selector)[index];
  if (el === undefined) throw new Error(`missing input ${selector}`);
  el.value = value;
  el.dispatchEvent(new Event('input', { bubbles: true }));
  harness.modules.solid.flush();
};

const sendsCalls = (): number =>
  vi.mocked(harness.api.kindleApi.listSends).mock.calls.length;

it('marks exactly one settings section as current when navigating', async () => {
  const { container } = await mountSettings();
  const names = ['文章与订阅', 'Kindle', '外部服务'];
  expect(
    Array.from(container.querySelectorAll('nav button'), (b) => b.textContent)
  ).toEqual(names);
  expect(container.querySelector('section[aria-label="提取"]')).toBeNull();
  for (const [index, name] of names.entries()) {
    if (index > 0) {
      navBtn(container, index).click();
      await settle();
    }
    const current = container.querySelectorAll(
      'nav button[aria-current="page"]'
    );
    expect(current).toHaveLength(1);
    expect(current[0]?.textContent).toContain(name);
    expect(
      container.querySelector(`section[aria-label="${name}"]`)
    ).not.toBeNull();
  }
});

describe('retention save', () => {
  it.each(['1e3', '12.7', '0', '10001', '-1', ''])(
    'sends no request for %j',
    async (value) => {
      const { container } = await mountSettings();
      setInput(container, 'input[name="retention"]', value);
      const save = findButton(container, '保存文章设置');
      save.click();
      await settle();

      expect(harness.api.settingsApi.updateRetention).not.toHaveBeenCalled();
      expect(save.disabled).toBe(true);
      expect(
        container.querySelector<HTMLInputElement>('input[name="retention"]')
          ?.value
      ).toBe(value);
    }
  );

  it.each([
    ['1000', 1000],
    [' 5 ', 5],
  ])('sends %j as %i', async (value, retention) => {
    const updateRetention = vi.mocked(harness.api.settingsApi.updateRetention);
    updateRetention.mockResolvedValue(undefined);
    const { container } = await mountSettings();
    setInput(container, 'input[name="retention"]', value);
    findButton(container, '保存文章设置').click();
    await settle();

    expect(updateRetention.mock.calls).toStrictEqual([[retention]]);
  });
});

describe('kindle history refresh on section entry', () => {
  it('refreshes sends once on entering Kindle and re-enables send when finished', async () => {
    const listSends = vi.mocked(harness.api.kindleApi.listSends);
    listSends.mockResolvedValue({ running: true, items: [] });
    const { container } = await mountSettings();
    const initialCalls = sendsCalls();

    navBtn(container, 1).click();
    await settle(3);
    expect(sendsCalls()).toBe(initialCalls + 1);
    expect(findButton(container, '正在发送中…').disabled).toBe(true);

    navBtn(container, 0).click();
    harness.modules.solid.flush();
    expect(sendsCalls()).toBe(initialCalls + 1);

    listSends.mockResolvedValue({ running: false, items: [] });
    navBtn(container, 1).click();
    await settle(3);

    expect(sendsCalls()).toBe(initialCalls + 2);
    expect(findButton(container, '立即发送').disabled).toBe(false);
  });

  it('does not fetch sends when switching into Kindle is cancelled', async () => {
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false);
    const { container } = await mountSettings();
    const initialCalls = sendsCalls();

    setInput(container, 'input[name="retention"]', '25');
    navBtn(container, 1).click();
    await settle(2);

    expect(confirm).toHaveBeenCalledTimes(1);
    expect(sendsCalls()).toBe(initialCalls);
  });
});

describe('settings leave guards', () => {
  it('guards beforeunload only while dirty and cleans up on unmount', async () => {
    const { container, history } = await mountSettings();
    const cleanEvent = new Event('beforeunload', { cancelable: true });
    window.dispatchEvent(cleanEvent);
    expect(cleanEvent.defaultPrevented).toBe(false);

    setInput(container, 'input[name="retention"]', '25');

    const dirtyEvent = new Event('beforeunload', { cancelable: true });
    window.dispatchEvent(dirtyEvent);
    expect(dirtyEvent.defaultPrevented).toBe(true);

    const confirm = vi.spyOn(window, 'confirm').mockReturnValueOnce(true);
    container
      .querySelector<HTMLButtonElement>('button[aria-label="返回阅读器"]')
      ?.click();
    await settle(4);

    expect(confirm).toHaveBeenCalledTimes(1);
    expect(history.get()).toBe('/all');

    const afterLeaveEvent = new Event('beforeunload', { cancelable: true });
    window.dispatchEvent(afterLeaveEvent);
    expect(afterLeaveEvent.defaultPrevented).toBe(false);
  });
});

describe('settings secret disposal', () => {
  it('disposes secret drafts on exit so secrets never persist across visits', async () => {
    const { container, history } = await mountSettings();
    navBtn(container, 2).click();
    harness.modules.solid.flush();

    const svc = container.querySelector('section[aria-label="外部服务"]');
    if (svc === null) throw new Error('missing services section');
    setInput(svc, 'input[type="password"]', 'browserless-secret', 0);
    setInput(svc, 'input[type="url"]', 'https://browserless.example.com');
    setInput(svc, 'input[type="password"]', 'smtp-secret', 1);

    const confirm = vi.spyOn(window, 'confirm').mockReturnValueOnce(true);
    container
      .querySelector<HTMLButtonElement>('button[aria-label="返回阅读器"]')
      ?.click();
    await settle(4);

    expect(confirm).toHaveBeenCalledTimes(1);
    expect(history.get()).toBe('/all');

    history.set({ value: '/settings' });
    await settle(4);
    navBtn(container, 2).click();
    harness.modules.solid.flush();

    const nextSvc = container.querySelector('section[aria-label="外部服务"]');
    const nextPasswords = nextSvc?.querySelectorAll<HTMLInputElement>(
      'input[type="password"]'
    );
    expect(nextPasswords?.[0]?.value).toBe('');
    expect(
      nextSvc?.querySelector<HTMLInputElement>('input[type="url"]')?.value
    ).toBe('');
    expect(nextPasswords?.[1]?.value).toBe('');

    container
      .querySelector<HTMLButtonElement>('button[aria-label="返回阅读器"]')
      ?.click();
    await settle(4);
    expect(confirm).toHaveBeenCalledTimes(1);
    expect(history.get()).toBe('/all');
  });
});

const mountPendingSettings = async () => {
  const { container } = harness.mountApp('/settings');
  await settle(3);
  return container;
};

/** The Browserless URL, token and proxy toggle: the first services card. */
const browserlessControls = (root: ParentNode) =>
  ['input[type="url"]', 'input[type="password"]', 'input[type="checkbox"]'].map(
    (selector) =>
      root.querySelector<HTMLInputElement>(
        `section[aria-label="外部服务"] form:first-child ${selector}`
      )
  );

describe('cold-visit editing gate', () => {
  it('disables settings controls until initial GET completes', async () => {
    const pending = Promise.withResolvers<Settings>();
    vi.mocked(harness.api.settingsApi.get).mockReturnValue(pending.promise);
    const container = await mountPendingSettings();

    const retentionInput = container.querySelector<HTMLInputElement>(
      'input[name="retention"]'
    );
    const controls = browserlessControls(container);
    expect(retentionInput?.disabled).toBe(true);
    expect(findButton(container, '保存文章设置').disabled).toBe(true);
    expect(findButton(container, '保存 Browserless 设置').disabled).toBe(true);
    expect(controls.map((el) => el?.disabled)).toEqual([true, true, true]);

    pending.resolve({ ...settingsWithoutBrowserless, retention: 75 });
    await settle(3);

    expect(retentionInput?.disabled).toBe(false);
    expect(retentionInput?.value).toBe('75');
    expect(findButton(container, '保存文章设置').disabled).toBe(false);
    expect(findButton(container, '保存 Browserless 设置').disabled).toBe(false);
    expect(controls.map((el) => el?.disabled)).toEqual([false, false, false]);
  });

  it('keeps controls disabled when initial GET fails', async () => {
    const { settingsApi, ApiError } = harness.api;
    vi.mocked(settingsApi.get).mockRejectedValue(
      new ApiError('SettingRepositoryError', 500)
    );
    const container = await mountPendingSettings();

    const retentionInput = container.querySelector<HTMLInputElement>(
      'input[name="retention"]'
    );
    expect(retentionInput?.disabled).toBe(true);
    expect(findButton(container, '保存文章设置').disabled).toBe(true);
    expect(harness.modules.state.settings()).toBeNull();
  });
});
