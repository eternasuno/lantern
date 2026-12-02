import { readFile } from 'node:fs/promises';
import { expect, test } from '@playwright/test';
import { APP_URL, FIXTURE_URL } from './env';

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
  const created = await page.request.post('/api/feeds', {
    data: { url: goBlog },
    headers: { Origin: APP_URL },
  });
  expect(created.status()).toBe(201);

  await page.goto('/settings');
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
  expect(exported).toContain(goBlog);
  expect(exported).toMatch(/<outline[^>]*text="Tech"/);
  expect(exported).toContain(rustBlog);

  await page.goto('/all');
  const sidebar = page.getByRole('complementary', { name: 'Lantern' });
  await expect(
    sidebar.getByRole('button', { name: 'Tech', exact: true })
  ).toBeVisible();
  await expect(
    sidebar.getByRole('button', { name: 'Rust Blog' })
  ).toBeVisible();
});
