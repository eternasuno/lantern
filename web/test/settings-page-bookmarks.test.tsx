import { afterEach, expect, it, vi } from 'vitest';
import type { SavedPage } from '../src/api';
import { findButton } from './support/a2-dom';
import { settingsWithoutBrowserless } from './support/a2-settings';
import { createAppHarness } from './support/app-harness';

const harness = createAppHarness();

afterEach(() => {
  vi.useRealTimers();
});

it('shows bookmark progress, stop controls, failed links and the export download', async () => {
  vi.useFakeTimers();
  const { settingsApi, savedPagesApi, ApiError } = harness.api;
  vi.mocked(settingsApi.get).mockResolvedValue(settingsWithoutBrowserless);
  const { container } = harness.mountApp('/settings');
  await vi.advanceTimersByTimeAsync(0);
  harness.modules.solid.flush();
  const section = container.querySelector('section[aria-label="文章与订阅"]');
  if (!section) throw new Error('missing article settings');

  const download = section.querySelector('a[download="saved-pages.html"]');
  expect(download?.textContent).toBe('导出书签');
  expect(download?.getAttribute('href')).toBe('/api/saved-pages/bookmarks');
  const input = section.querySelector('input[accept=".html,.htm"]');
  if (!input) throw new Error('missing bookmark picker');

  const pending = Promise.withResolvers<SavedPage>();
  vi.mocked(savedPagesApi.create).mockReturnValueOnce(pending.promise);
  const failed = 'https://example.org/missing';
  const html = `<a href="${failed}">Missing</a><a href="https://example.org/next">Next</a>`;
  const file = new File([html], 'bookmarks.html');
  Object.defineProperty(input, 'files', { value: [file] });
  input.dispatchEvent(new Event('change', { bubbles: true }));
  await vi.advanceTimersByTimeAsync(0);
  harness.modules.solid.flush();
  expect(section.textContent).toContain('正在导入 1/2');
  expect(section.querySelector('progress')).toMatchObject({ value: 0, max: 2 });
  expect(findButton(section, '导入书签').disabled).toBe(true);
  const stop = findButton(section, '停止导入');
  expect(stop.disabled).toBe(false);
  harness.click(stop);
  expect(findButton(section, '正在停止…').disabled).toBe(true);

  pending.reject(new ApiError('WebpageFetcherError', 422));
  await vi.advanceTimersByTimeAsync(0);
  harness.modules.solid.flush();
  expect(
    Array.from(section.querySelectorAll('p'), (p) => p.textContent)
  ).toContain('已导入 0 篇，跳过 0 篇，失败 1 篇');
  expect(findButton(section, '导入书签').disabled).toBe(false);
  const link = section.querySelector(`a[href="${failed}"]`);
  expect(link?.textContent).toBe(failed);
  expect(link?.getAttribute('target')).toBe('_blank');
});
