import { expect, it, vi } from 'vitest';
import { findButton, must, typeInto } from './support/a2-dom';
import { settingsWithBrowserless } from './support/a2-settings';
import { createAppHarness } from './support/app-harness';

const harness = createAppHarness({ settleTimes: 1 });
const { click, settle, mountApp } = harness;

const inputValue = (root: ParentNode, selector: string): string =>
  must<HTMLInputElement>(root, selector).value;

const mountSettings = async () => {
  vi.mocked(harness.api.settingsApi.get).mockResolvedValue(
    settingsWithBrowserless
  );
  const mounted = mountApp('/settings');
  await settle(4);

  return mounted;
};

const tab = (root: ParentNode, index: number, label: string) => {
  click(must<HTMLButtonElement>(root, `nav button:nth-of-type(${index + 1})`));

  return must(root, `section[aria-label="${label}"]`);
};

const currentTab = (root: ParentNode) =>
  must(root, 'nav button[aria-current="page"]').textContent;

it('settings sections: switching keeps and marks unsaved drafts until they are discarded', async () => {
  const confirm = vi.spyOn(window, 'confirm');
  const { container } = await mountSettings();
  const articles = tab(container, 1, '文章与订阅');
  typeInto(container, 'input[name="retention"]', '25');
  harness.modules.solid.flush();
  tab(container, 2, 'Kindle');
  await settle(2);

  expect(confirm).not.toHaveBeenCalled();
  expect(currentTab(container)).toBe('Kindle');
  const mark = '文章与订阅有未保存的修改';
  expect(must(container, 'nav').textContent).toContain(mark);
  expect(inputValue(container, 'input[name="retention"]')).toBe('25');

  tab(container, 1, '文章与订阅');
  click(findButton(articles, '放弃修改'));
  expect(document.activeElement).toBe(findButton(articles, '保存文章设置'));
  expect(inputValue(container, 'input[name="retention"]')).toBe('50');
  expect(must(container, 'nav').textContent).not.toContain(mark);
});

it('settings services: discarding one service keeps the other draft', async () => {
  const { container } = await mountSettings();
  const svc = tab(container, 3, '外部服务');
  typeInto(svc, 'input[type="url"]', 'https://edited.example.com');
  harness.modules.solid.flush();
  typeInto(svc, 'input[type="email"]', 'edited@example.com');
  harness.modules.solid.flush();

  click(findButton(must(svc, 'form:first-child'), '放弃修改'));
  expect(inputValue(svc, 'input[type="url"]')).not.toBe(
    'https://edited.example.com'
  );
  expect(inputValue(svc, 'input[type="email"]')).toBe('edited@example.com');
});

it('settings kindle: a draft can be discarded after SMTP is cleared', async () => {
  vi.spyOn(window, 'confirm').mockReturnValue(true);
  vi.mocked(harness.api.settingsApi.deleteSmtp).mockResolvedValue(undefined);
  const { container } = await mountSettings();
  const kindle = tab(container, 2, 'Kindle');
  typeInto(kindle, 'input[type="email"]', 'edited@kindle.com');
  harness.modules.solid.flush();
  click(findButton(tab(container, 3, '外部服务'), '清除 SMTP 设置'));
  await settle(4);

  tab(container, 2, 'Kindle');
  expect(findButton(kindle, '保存 Kindle 设置').disabled).toBe(true);
  click(findButton(kindle, '放弃修改'));
  expect(inputValue(kindle, 'input[type="email"]')).toBe('k@b');
});

it('settings appearance: applies and resets choices without saving', async () => {
  const { container } = await mountSettings();
  const appearance = tab(container, 0, '外观');
  const { state } = harness.modules;
  click(
    must<HTMLInputElement>(
      appearance,
      '[aria-label="字体大小"] input[aria-label="大"]'
    )
  );
  expect(state.readerAppearance().fontSize).toBe('lg');
  click(findButton(appearance, '恢复默认'));
  expect(state.isDefaultAppearance()).toBe(true);
});
