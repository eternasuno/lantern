import { readFile } from 'node:fs/promises';
import { expect, test } from '@playwright/test';
import { FIXTURE_URL } from './env';
import { seedFeed } from './helpers';

const goBlog = `${FIXTURE_URL}/feeds/go-blog.xml`;
const rustBlog = `${FIXTURE_URL}/feeds/rust-blog.xml`;

const opml = `<?xml version="1.0" encoding="UTF-8"?>
<opml version="2.0"><head><title>Subscriptions</title></head><body>
<outline text="Tech" title="Tech">
<outline type="rss" text="Go Blog" title="Go Blog" xmlUrl="${goBlog}"/>
<outline type="rss" text="Rust Blog" title="Rust Blog" xmlUrl="${rustBlog}"/>
</outline>
</body></opml>`;

test('FD-OPML: import skips followed feeds and creates folders; export lists them', async ({
  page,
}) => {
  await seedFeed(page.request, { url: goBlog, title: 'Go Blog' });

  await page.goto('/settings');
  await page.getByRole('button', { name: '文章与订阅' }).click();
  const chooser = page.waitForEvent('filechooser');
  await page.getByRole('button', { name: '导入 OPML' }).click();
  await (await chooser).setFiles({
    name: 'subscriptions.opml',
    mimeType: 'text/xml',
    buffer: Buffer.from(opml),
  });
  await expect(page.getByText('已导入 1 个订阅源，跳过 1 个')).toBeVisible();

  const download = page.waitForEvent('download');
  await page.getByRole('link', { name: '导出 OPML' }).click();
  const file = await (await download).path();
  const exported = await readFile(file, 'utf8');
  const locations = await page.evaluate((xml) => {
    const doc = new DOMParser().parseFromString(xml, 'application/xml');

    return Array.from(doc.querySelectorAll('outline[xmlUrl]'), (feed) => ({
      url: feed.getAttribute('xmlUrl'),
      root: feed.matches('opml > body > outline'),
      tech: feed.matches('opml > body > outline[text="Tech"] > outline'),
    }));
  }, exported);
  expect(locations.filter(({ url }) => url === goBlog)).toEqual([
    { url: goBlog, root: true, tech: false },
  ]);
  expect(locations.filter(({ url }) => url === rustBlog)).toEqual([
    { url: rustBlog, root: false, tech: true },
  ]);

  await page.goto('/all');
  const sidebar = page.getByRole('complementary', { name: 'Lantern' });
  await expect(
    sidebar.getByRole('button', { name: 'Tech', exact: true })
  ).toBeVisible();
  await expect(
    sidebar.getByRole('button', { name: 'Rust Blog' })
  ).toBeVisible();
});
