import { readFile } from 'node:fs/promises';
import { expect, test } from '@playwright/test';
import { APP_URL, FIXTURE_URL } from './env';

const existing = `${FIXTURE_URL}/articles/bookmark-existing`;

const unread = `${FIXTURE_URL}/articles/bookmark-unread`;

const read = `${FIXTURE_URL}/articles/bookmark-read`;

const missing = `${FIXTURE_URL}/articles/bookmark-missing`;

test('SP-BOOKMARK: import skips duplicates, reports failures and exports read states', async ({
  page,
}) => {
  const response = await page.request.post('/api/saved-pages', {
    headers: { Origin: APP_URL },
    data: { url: existing },
  });
  expect(response.ok()).toBe(true);

  await page.goto('/settings');
  await page.getByRole('button', { name: '文章与订阅' }).click();
  const chooser = page.waitForEvent('filechooser');
  await page.getByRole('button', { name: '导入书签' }).click();
  await (await chooser).setFiles({
    name: 'bookmarks.html',
    mimeType: 'text/html',
    buffer: Buffer.from(`<!DOCTYPE NETSCAPE-Bookmark-file-1>
      <DL><p>
        <DT><A HREF="${existing}">Existing</A>
        <DT><A HREF="${unread}">Unread</A>
        <DT><A HREF="${missing}">Missing</A>
        <DT><A HREF="${read}" TOREAD="0">Read</A>
      </DL><p>`),
  });
  const settings = page.getByRole('region', { name: '文章与订阅' });
  await expect(
    settings
      .getByRole('paragraph')
      .filter({ hasText: '已导入 2 篇，跳过 1 篇，失败 1 篇' })
  ).toBeVisible();
  await expect(settings.getByRole('link', { name: missing })).toHaveAttribute(
    'href',
    missing
  );

  const download = page.waitForEvent('download');
  await page.getByRole('link', { name: '导出书签' }).click();
  const file = await (await download).path();
  const exported = await readFile(file, 'utf8');
  const links = await page.evaluate((html) => {
    const doc = new DOMParser().parseFromString(html, 'text/html');

    return Array.from(doc.links, (link) => ({
      url: link.href,
      toRead: link.getAttribute('TOREAD'),
    }));
  }, exported);
  expect(links).toContainEqual({ url: unread, toRead: '1' });
  expect(links).toContainEqual({ url: read, toRead: '0' });
  expect(exported).not.toContain(missing);
});
