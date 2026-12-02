import { expect, it, vi } from 'vitest';
import type { KindleSendRecord, KindleSends } from '../src/api';
import { must, typeInto } from './support/a2-dom';
import { kindleSettings, settingsWithBrowserless } from './support/a2-settings';
import { createAppHarness } from './support/app-harness';

vi.mock('../src/state/browserTimezone', () => ({
  browserTimezone: () => 'Asia/Shanghai',
}));

const harness = createAppHarness({ settleTimes: 1 });
const { settle, mountApp } = harness;
harness.installHarnessLifecycle();

const inputValue = (root: ParentNode, selector: string): string =>
  must<HTMLInputElement>(root, selector).value;

const click = (element: HTMLElement): void => {
  element.click();
  harness.modules.solid.flush();
};

const SENDS: Array<KindleSendRecord> = [
  {
    id: 'send-1',
    startedAt: '2026-11-24T08:00:00Z',
    trigger: 'manual',
    status: 'succeeded',
    articleCount: 3,
    bookCount: 1,
  },
  {
    id: 'send-2',
    startedAt: '2026-11-24T09:00:00Z',
    trigger: 'scheduled',
    status: 'failed',
    articleCount: 0,
    bookCount: 0,
    error: 'smtp: connection refused',
  },
];

const mountSettings = async (
  settings = settingsWithBrowserless,
  sends: KindleSends = { running: false, items: SENDS }
) => {
  vi.mocked(harness.api.settingsApi.get).mockResolvedValue(settings);
  vi.mocked(harness.api.kindleApi.listSends).mockResolvedValue(sends);
  const m = mountApp('/settings');
  await settle(4);
  return m;
};

const sec = (r: ParentNode, l: string) => must(r, `section[aria-label="${l}"]`);

const tab = (r: ParentNode, i: number, l: string) => {
  click(must<HTMLButtonElement>(r, `nav button:nth-of-type(${i + 1})`));
  return sec(r, l);
};

const btn = (r: ParentNode, text: string) => {
  const b = Array.from(r.querySelectorAll('button')).find(
    (el) =>
      el.textContent?.includes(text) || el.getAttribute('aria-label') === text
  );
  if (!b) throw new Error(`button ${text} missing`);
  return b;
};

const currentTab = (r: ParentNode) =>
  must(r, 'nav button[aria-current="page"]').textContent;

const confirmPair = () =>
  vi
    .spyOn(window, 'confirm')
    .mockReturnValueOnce(false)
    .mockReturnValueOnce(true);

it('settings: mounts 3 sections, renders Kindle history, and guards edits', async () => {
  const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false);
  const { container, history } = await mountSettings();
  expect(container.textContent).toContain('已发送 3 篇（1 封邮件）');
  expect(container.textContent).toContain('smtp: connection refused');
  expect(inputValue(container, 'input[name="retention"]')).toBe('50');
  typeInto(container, 'input[name="retention"]', '25');
  harness.modules.solid.flush();
  tab(container, 1, 'Kindle');
  expect(confirm.mock.calls[0]?.[0]).toContain('当前分区有未保存的修改');
  click(btn(container, '返回阅读器'));
  expect(confirm.mock.calls[1]?.[0]).toContain('有未保存的修改');
  expect(history.get()).toBe('/settings');
});

const labelled = <T extends HTMLElement>(root: ParentNode, text: string): T => {
  const label = Array.from(root.querySelectorAll('label')).find(
    (el) => el.textContent === text
  );
  if (label === undefined) throw new Error(`label ${text} missing`);

  return must<T>(root, `[id="${label.htmlFor}"]`);
};
const optionTexts = (select: HTMLSelectElement): Array<string | null> =>
  Array.from(select.options, (o) => o.textContent);
const choose = (select: HTMLSelectElement, value: string): void => {
  select.value = value;
  select.dispatchEvent(new Event('change', { bubbles: true }));
  harness.modules.solid.flush();
};
const MINUTE_STEPS = Array.from({ length: 12 }, (_, i) =>
  String(i * 5).padStart(2, '0')
);

const mountKindle = async (settings = settingsWithBrowserless) => {
  const { container } = await mountSettings(settings);
  const kindle = tab(container, 1, 'Kindle');

  return {
    kindle,
    toggle: labelled<HTMLInputElement>(kindle, '每日定时发送'),
    hour: labelled<HTMLSelectElement>(kindle, '小时'),
    minute: labelled<HTMLSelectElement>(kindle, '分钟'),
    zone: labelled<HTMLSelectElement>(kindle, '时区'),
  };
};

const groupOf = (select: HTMLSelectElement, label: string) =>
  Array.from(select.querySelectorAll('optgroup')).find(
    (group) => group.label === label
  );
const groupTexts = (select: HTMLSelectElement, label: string) =>
  Array.from(groupOf(select, label)?.querySelectorAll('option') ?? [], (o) =>
    String(o.textContent)
  );
const offsetOf = (text: string): number => {
  const match = /^UTC([+-])(\d{2}):(\d{2})/.exec(text);
  if (!match) throw new Error(`no offset in ${text}`);
  const minutes = Number(match[2]) * 60 + Number(match[3]);
  return match[1] === '-' ? -minutes : minutes;
};

it('settings kindle: schedule selects list hours, 5-minute steps and pinned, offset-sorted common zones, disabled while the toggle is off', async () => {
  const { kindle, toggle, hour, minute, zone } = await mountKindle();

  expect(toggle.type).toBe('checkbox');
  expect(toggle.checked).toBe(false);
  expect([hour, minute, zone].map((select) => select.disabled)).toEqual([
    true,
    true,
    true,
  ]);
  expect(btn(kindle, '显示全部时区').disabled).toBe(true);
  expect(optionTexts(hour)).toHaveLength(24);
  expect(optionTexts(hour).slice(0, 2)).toEqual(['00', '01']);
  expect(optionTexts(hour).at(-1)).toBe('23');
  expect(optionTexts(minute)).toEqual(MINUTE_STEPS);

  expect([hour.value, minute.value, zone.value]).toEqual([
    '8',
    '0',
    'Asia/Shanghai',
  ]);
  expect(groupTexts(zone, '当前')).toEqual(['UTC+08:00 · 北京 / 上海（本机）']);
  const common = groupTexts(zone, '常用');
  expect(common).toHaveLength(27);
  expect(common).toContain('UTC+09:00 · 东京');
  expect(common.some((text) => text.includes('北京'))).toBe(false);
  const offsets = common.map(offsetOf);
  expect(offsets).toEqual([...offsets].sort((a, b) => a - b));
  expect(groupOf(zone, '其他时区')).toBeUndefined();
});

it('settings kindle: shows every other zone on demand without losing the selection', async () => {
  const { kindle, toggle, zone } = await mountKindle();
  click(toggle);
  click(btn(kindle, '显示全部时区'));

  const others = groupOf(zone, '其他时区');
  expect(
    others?.querySelector('option[value="Europe/Zurich"]')?.textContent
  ).toBe('UTC+01:00 · Europe/Zurich');
  const values = Array.from(zone.options, (o) => o.value);
  expect(values.length).toBeGreaterThan(300);
  expect(new Set(values).size).toBe(values.length);
  expect(zone.value).toBe('Asia/Shanghai');

  click(btn(kindle, '只显示常用时区'));
  expect(groupOf(zone, '其他时区')).toBeUndefined();
  expect(zone.value).toBe('Asia/Shanghai');
});

it('settings kindle: toggling enables the selects and saves the timezone inside the schedule', async () => {
  const updateKindle = vi.mocked(harness.api.settingsApi.updateKindle);
  updateKindle.mockResolvedValue(undefined);
  const { kindle, toggle, hour, minute, zone } = await mountKindle();

  click(toggle);
  expect(toggle.checked).toBe(true);
  expect([hour, minute, zone].map((select) => select.disabled)).toEqual([
    false,
    false,
    false,
  ]);
  choose(hour, '21');
  choose(minute, '45');
  choose(zone, 'Asia/Tokyo');
  choose(labelled<HTMLSelectElement>(kindle, 'EPUB 主语言'), 'ja');
  click(btn(kindle, '保存 Kindle 设置'));
  await settle(4);

  expect(updateKindle).toHaveBeenCalledExactlyOnceWith({
    kindleEmail: 'k@b',
    language: 'ja',
    schedule: { hour: 21, minute: 45, timezone: 'Asia/Tokyo' },
  });
});

it('settings kindle: shows the saved schedule and keeps an unlisted saved timezone selectable', async () => {
  const { toggle, hour, minute, zone } = await mountKindle({
    ...settingsWithBrowserless,
    kindle: {
      ...kindleSettings,
      schedule: { hour: 6, minute: 5, timezone: 'Legacy/Zone' },
      nextSendAt: '2026-11-25T06:05:00Z',
    },
  });

  expect(toggle.checked).toBe(true);
  expect([hour.value, minute.value]).toEqual(['6', '5']);
  expect(hour.disabled).toBe(false);
  expect(zone.value).toBe('Legacy/Zone');
  expect(zone.selectedOptions[0]?.textContent).toBe('Legacy/Zone');
});

it('settings sections: a declined switch keeps the draft and a confirmed switch discards it', async () => {
  const confirm = confirmPair();
  const { container } = await mountSettings();
  typeInto(container, 'input[name="retention"]', '25');
  harness.modules.solid.flush();
  tab(container, 1, 'Kindle');
  expect(confirm).toHaveBeenCalledTimes(1);
  expect(currentTab(container)).toContain('文章与订阅');
  expect(inputValue(container, 'input[name="retention"]')).toBe('25');
  tab(container, 1, 'Kindle');
  expect(confirm).toHaveBeenCalledTimes(2);
  expect(currentTab(container)).toContain('Kindle');
  expect(inputValue(container, 'input[name="retention"]')).toBe('50');
});

it('settings kindle: guards on SMTP, disables send while running, and imports OPML', async () => {
  const run = await mountSettings(settingsWithBrowserless, {
    running: true,
    items: [],
  });
  expect(btn(run.container, '正在发送中…').disabled).toBe(true);
  const ns = await mountSettings({
    ...settingsWithBrowserless,
    smtp: undefined,
  });
  const k = tab(ns.container, 1, 'Kindle');
  expect(must<HTMLFieldSetElement>(k, 'fieldset').disabled).toBe(true);
  expect(k.textContent).toContain('需要先在「外部服务」中配置 SMTP');
  expect(btn(k, '立即发送').disabled).toBe(true);
  click(btn(k, '前往外部服务'));
  expect(currentTab(ns.container)).toContain('外部服务');
  expect(sec(ns.container, '外部服务').textContent).toContain('Browserless');
  const importOpml = vi.mocked(harness.api.feedsApi.importOpml);
  importOpml.mockResolvedValue({
    importedFeeds: 3,
    skippedFeeds: 1,
    createdFolders: 1,
  });
  const opml = await mountSettings();
  const input = must<HTMLInputElement>(opml.container, 'input[type="file"]');
  const file = new File(['<opml/>'], 's.opml');
  Object.defineProperty(input, 'files', { value: [file] });
  input.dispatchEvent(new Event('change', { bubbles: true }));
  await settle(4);
  expect(importOpml).toHaveBeenCalledExactlyOnceWith(file);
  expect(harness.modules.ui.currentToast()?.message).toBe(
    '已导入 3 个订阅源，跳过 1 个'
  );
});

it('settings services: renders 2 cards and deletes SMTP only after confirmation', async () => {
  const confirm = confirmPair();
  const deleteSmtp = vi.mocked(harness.api.settingsApi.deleteSmtp);
  deleteSmtp.mockResolvedValue(undefined);
  const { container } = await mountSettings();
  const svc = tab(container, 2, '外部服务');
  expect(svc.querySelectorAll('form')).toHaveLength(2);
  expect(svc.textContent).toContain('Browserless：已保存');
  expect(svc.textContent).toContain('SMTP：已保存');
  click(btn(svc, '清除 SMTP 设置'));
  await settle(2);
  expect(confirm.mock.calls[0]?.[0]).toContain('清除 SMTP 设置？');
  expect(deleteSmtp).not.toHaveBeenCalled();
  click(btn(svc, '清除 SMTP 设置'));
  await settle(4);
  expect(deleteSmtp).toHaveBeenCalledExactlyOnceWith();
});
