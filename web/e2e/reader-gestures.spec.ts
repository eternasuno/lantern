import { type CDPSession, expect, type Page, test } from '@playwright/test';
import { APP_URL, FIXTURE_URL } from './env';

test.use({
  hasTouch: true,
  isMobile: true,
  viewport: { width: 390, height: 700 },
});

type TouchPoint = { x: number; y: number };

const swipeNextFrom = { x: 300, y: 350 };
const swipeNextTo = { x: 60, y: 350 };
const swipeBackTo = { x: 330, y: 350 };
const articleTitle = /^Gesture (First|Second|Third)$/;

let feedListURL: string;

const drag = async (
  cdp: CDPSession,
  from: TouchPoint,
  to: TouchPoint,
  steps: number
) => {
  await cdp.send('Input.dispatchTouchEvent', {
    type: 'touchStart',
    touchPoints: [from],
  });
  for (let step = 1; step <= steps; step++) {
    await cdp.send('Input.dispatchTouchEvent', {
      type: 'touchMove',
      touchPoints: [
        {
          x: from.x + ((to.x - from.x) * step) / steps,
          y: from.y + ((to.y - from.y) * step) / steps,
        },
      ],
    });
  }
};

const release = async (cdp: CDPSession) => {
  await cdp.send('Input.dispatchTouchEvent', {
    type: 'touchEnd',
    touchPoints: [],
  });
};

const swipe = async (cdp: CDPSession, from: TouchPoint, to: TouchPoint) => {
  await drag(cdp, from, to, 8);
  await release(cdp);
};

const openFirstArticle = async (page: Page) => {
  await page.goto(feedListURL);
  const list = page.getByRole('region', { name: 'Gesture Notes', exact: true });
  const rows = list.getByRole('link').filter({
    has: page.getByText(articleTitle),
  });
  await expect(rows).toHaveCount(3);
  const [first, second, third] = await rows
    .getByText(articleTitle)
    .allTextContents();
  await rows.first().tap();
  const reader = page.getByRole('main');
  const heading = reader.getByRole('heading', { level: 1 });
  await expect(heading).toHaveText(first);
  const cdp = await page.context().newCDPSession(page);

  return { cdp, first, second, third, heading, list, reader };
};

test.beforeAll(async ({ request }) => {
  const response = await request.post('/api/feeds', {
    data: {
      url: `${FIXTURE_URL}/feeds/gesture-notes.xml`,
      title: 'Gesture Notes',
    },
    headers: { Origin: APP_URL },
  });
  expect(response.status()).toBe(201);
  const { item } = await response.json();
  feedListURL = `${APP_URL}/feed/${item.id}?all`;
});

test('RD-GESTURE-1 swipe right-to-left opens the next article and left-to-right returns to the list', async ({
  page,
}) => {
  const { cdp, second, heading, list } = await openFirstArticle(page);
  const firstArticleURL = page.url();
  await swipe(cdp, swipeNextFrom, swipeNextTo);
  await expect(heading).toHaveText(second);
  await expect(page).not.toHaveURL(firstArticleURL);

  await swipe(cdp, swipeNextTo, swipeBackTo);
  await expect(page).toHaveURL(feedListURL);
  await expect(list).toBeVisible();
});

test('RD-NAV-1 browser back after switching articles returns to the list', async ({
  page,
}) => {
  const { cdp, second, third, heading, list, reader } =
    await openFirstArticle(page);
  await reader.getByRole('button', { name: '下一篇', exact: true }).click();
  await expect(heading).toHaveText(second);
  await swipe(cdp, swipeNextFrom, swipeNextTo);
  await expect(heading).toHaveText(third);

  await page.goBack();
  await expect(page).toHaveURL(feedListURL);
  await expect(list).toBeVisible();
  await expect(heading).toHaveCount(0);
});

test('RD-GESTURE-2 pulling up at the end of the article opens the next article', async ({
  page,
}) => {
  const { cdp, second, heading, reader } = await openFirstArticle(page);
  const scroller = reader.locator('.overflow-y-auto');
  const scrollTop = await scroller.evaluate((element) => {
    element.scrollTop = element.scrollHeight;

    return element.scrollTop;
  });
  expect(scrollTop).toBeGreaterThan(0);

  await drag(cdp, { x: 195, y: 550 }, { x: 195, y: 300 }, 16);
  await expect(page.getByText('松开查看下一篇', { exact: true })).toBeVisible();
  await release(cdp);
  await expect(heading).toHaveText(second);
});

test('RD-GESTURE-1 a swipe starting at the screen edge stays on the article', async ({
  page,
}) => {
  const { cdp, first, heading } = await openFirstArticle(page);
  const firstArticleURL = page.url();
  await swipe(cdp, { x: 10, y: 350 }, swipeBackTo);
  await expect(heading).toHaveText(first);
  await expect(page).toHaveURL(firstArticleURL);
});
