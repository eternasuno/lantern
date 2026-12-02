import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  authApi,
  feedItemsApi,
  feedsApi,
  foldersApi,
  savedPagesApi,
} from '../src/api';
import { jsonResponse, noContentResponse } from './support/api-responses';
import { makeFeed, makePage } from './support/state-fixture';

vi.unmock(import('../src/api/client'));
vi.unmock(import('../src/api/feeds'));

const SAVED = '/api/saved-pages';
const FEEDS = '/api/feeds';
const ITEMS = '/api/feed-items';
const FOLDERS = '/api/folders';
const PAGE = 'https://example.com/a';
const PRIVATE_FEED_URL = 'https://lantern:example-password@example.com/feed';
const B = '019363b8-0000-7000-8000-000000000000';
const BEFORE = { before: B };
const FOLDER_ID = '019363b8-0000-7000-8000-000000000001';
const IDS = [B, '019363b8-0000-7000-8000-000000000002'];
const IDS_QUERY = `ids=${IDS.join(',')}`;
const SAVED_ORDER = `${SAVED}/order?unread=true`;
const FEED_ORDER = `${FEEDS}/f/items/order?unread=false&order=oldest`;
const ALL_ORDER = `${ITEMS}/order`;
const FOLDER_ORDER = `${FOLDERS}/f/items/order?unread=true`;
const UNREAD_WITH_KEEP = `unread=true&keep=${B}`;
const EMPTY_GROUPS = { groups: [], boundary: B };
const sp = savedPagesApi;
const fa = feedsApi;
const fi = feedItemsApi;
const fo = foldersApi;
const VALID_PAGE = makePage({ id: 'p', url: PAGE, title: 'P' });
const VALID_FEED = makeFeed({ id: 'f', url: PAGE, title: 'F' });
const VALID_ITEM = { id: 'i', feedId: 'f', url: PAGE, title: 'I', read: false };

const SHAPE_RESPONSES: Record<string, unknown> = {
  'GET /api/auth/session': { authenticated: true },
  [`GET ${SAVED_ORDER}`]: { ids: [], boundary: B },
  [`GET ${SAVED}/order?unread=false`]: { ids: [], boundary: B },
  [`GET ${SAVED}/order?${UNREAD_WITH_KEEP}`]: { ids: [], boundary: B },
  [`GET ${SAVED}?${IDS_QUERY}`]: { items: [] },
  [`GET ${SAVED}/unread-count`]: { count: 0, boundary: B },
  [`GET ${SAVED}/p%2F1`]: { item: null },
  [`POST ${SAVED}`]: { item: VALID_PAGE },
  [`POST ${ITEMS}/i/save`]: { item: VALID_PAGE },
  [`GET ${FEEDS}`]: { items: [] },
  [`POST ${FEEDS}/preview`]: {
    preview: { url: PAGE, title: 'F', titles: ['Post 1'] },
  },
  [`POST ${FEEDS}`]: { item: VALID_FEED },
  [`GET ${FEEDS}/unread-counts`]: { items: [], boundary: B },
  [`GET ${FEED_ORDER}`]: EMPTY_GROUPS,
  [`GET ${FEEDS}/f/items/order?unread=true`]: EMPTY_GROUPS,
  [`GET ${FEEDS}/f/items/order?unread=false`]: EMPTY_GROUPS,
  [`GET ${ALL_ORDER}?unread=true`]: EMPTY_GROUPS,
  [`GET ${ALL_ORDER}?unread=false`]: EMPTY_GROUPS,
  [`GET ${ALL_ORDER}?${UNREAD_WITH_KEEP}`]: EMPTY_GROUPS,
  [`GET ${ALL_ORDER}`]: EMPTY_GROUPS,
  [`GET ${ITEMS}?${IDS_QUERY}`]: { items: [] },
  [`GET ${ITEMS}/i%2F1`]: { item: VALID_ITEM },
  [`POST ${ITEMS}/i/extract`]: {
    item: { ...VALID_ITEM, extractedContent: '<p>extracted</p>' },
  },
  [`GET ${FOLDERS}`]: { items: [] },
  [`POST ${FOLDERS}`]: { item: { id: 'f', name: 't' } },
  [`GET ${FOLDER_ORDER}`]: EMPTY_GROUPS,
  [`GET ${FOLDERS}/f/items/order?unread=false`]: EMPTY_GROUPS,
  'POST /api/opml': { importedFeeds: 1, skippedFeeds: 0, createdFolders: 0 },
};

type Shape = [string, () => Promise<unknown>, string, string, unknown?];

let fetchMock: ReturnType<typeof vi.fn<typeof fetch>>;

const recorded = () =>
  fetchMock.mock.calls.map(([url, init]) => {
    const { body, method } = init ?? {};
    const head = [String(url), String(method)];

    return body == null ? head : [...head, body];
  });

beforeEach(() => {
  fetchMock = vi.fn<typeof fetch>().mockImplementation(async (input, init) => {
    const key = `${init?.method ?? 'GET'} ${String(input)}`;
    if (key in SHAPE_RESPONSES) return jsonResponse(SHAPE_RESPONSES[key]);

    return key === 'POST /api/feeds/f/refresh'
      ? new Response(null, { status: 202 })
      : noContentResponse();
  });
  vi.stubGlobal('fetch', fetchMock);
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

const SHAPES: Array<Shape> = [
  ['session', () => authApi.getSession(), '/api/auth/session', 'GET'],
  [
    'login',
    () => authApi.login('pw'),
    '/api/auth/login',
    'POST',
    { password: 'pw' },
  ],
  ['logout', () => authApi.logout(), '/api/auth/logout', 'POST'],
  ['saved batch', () => sp.byIds(IDS), `${SAVED}?${IDS_QUERY}`, 'GET'],
  ['saved order', () => sp.order({ unread: true }), SAVED_ORDER, 'GET'],
  ['count', () => sp.unreadCount(), `${SAVED}/unread-count`, 'GET'],
  ['page', () => sp.getById('p/1'), `${SAVED}/p%2F1`, 'GET'],
  ['add', () => sp.create(PAGE), SAVED, 'POST', { url: PAGE }],
  ['save', () => sp.saveFeedItem('i'), `${ITEMS}/i/save`, 'POST'],
  ['read', () => sp.setRead('p', true), `${SAVED}/p`, 'PATCH', { read: true }],
  [
    'unread page',
    () => sp.setRead('p', false),
    `${SAVED}/p`,
    'PATCH',
    { read: false },
  ],
  ['ids', () => sp.markIdsRead(['a']), `${SAVED}/read`, 'POST', { ids: ['a'] }],
  ['all read', () => sp.markAllRead(B), `${SAVED}/read-all`, 'POST', BEFORE],
  ['drop', () => sp.remove('p'), `${SAVED}/p`, 'DELETE'],
  ['feeds', () => fa.list(), FEEDS, 'GET'],
  [
    'preview',
    () => fa.preview(PAGE),
    `${FEEDS}/preview`,
    'POST',
    { url: PAGE },
  ],
  [
    'preview a feed with URL credentials',
    () => fa.preview(PRIVATE_FEED_URL),
    `${FEEDS}/preview`,
    'POST',
    { url: PRIVATE_FEED_URL },
  ],
  ['add feed', () => fa.create({ url: PAGE }), FEEDS, 'POST', { url: PAGE }],
  [
    'add a titled feed to a folder',
    () => fa.create({ url: PAGE, title: 'Feed title', folderId: FOLDER_ID }),
    FEEDS,
    'POST',
    { url: PAGE, title: 'Feed title', folderId: FOLDER_ID },
  ],
  [
    'add a titled feed with a null folder',
    () => fa.create({ url: PAGE, title: 'Feed title', folderId: null }),
    FEEDS,
    'POST',
    { url: PAGE, title: 'Feed title', folderId: null },
  ],
  ['refresh', () => fa.refresh('f'), `${FEEDS}/f/refresh`, 'POST'],
  [
    'mode',
    () => fa.setReaderMode('f', 'extracted'),
    `${FEEDS}/f/reader-mode`,
    'PUT',
    { readerMode: 'extracted' },
  ],
  [
    'order',
    () => fa.setOrder('f', 'oldest'),
    `${FEEDS}/f/order`,
    'PUT',
    { order: 'oldest' },
  ],
  [
    'move',
    () => fa.moveToFolder('f', null),
    `${FEEDS}/f`,
    'PATCH',
    { folderId: null },
  ],
  [
    'move to a folder',
    () => fa.moveToFolder('f', FOLDER_ID),
    `${FEEDS}/f`,
    'PATCH',
    { folderId: FOLDER_ID },
  ],
  [
    'feed read',
    () => fa.markAllRead('f', B),
    `${FEEDS}/f/read-all`,
    'POST',
    BEFORE,
  ],
  ['feed drop', () => fa.remove('f'), `${FEEDS}/f`, 'DELETE'],
  ['unread', () => fa.unreadCounts(), `${FEEDS}/unread-counts`, 'GET'],
  [
    'feed order',
    () => fa.itemsOrder('f', { unread: false, order: 'oldest' }),
    FEED_ORDER,
    'GET',
  ],
  [
    'feed order without a sort override',
    () => fa.itemsOrder('f', { unread: false }),
    `${FEEDS}/f/items/order?unread=false`,
    'GET',
  ],
  ['all order', () => fi.order(), ALL_ORDER, 'GET'],
  [
    'all unread order',
    () => fi.order({ unread: true }),
    `${ALL_ORDER}?unread=true`,
    'GET',
  ],
  ['feed batch', () => fi.byIds(IDS), `${ITEMS}?${IDS_QUERY}`, 'GET'],
  ['item detail', () => fi.getById('i/1'), `${ITEMS}/i%2F1`, 'GET'],
  ['extract', () => fi.extract('i'), `${ITEMS}/i/extract`, 'POST'],
  ['item', () => fi.setRead('i', true), `${ITEMS}/i`, 'PATCH', { read: true }],
  [
    'unread item',
    () => fi.setRead('i', false),
    `${ITEMS}/i`,
    'PATCH',
    { read: false },
  ],
  [
    'item ids',
    () => fi.markIdsRead(['a']),
    `${ITEMS}/read`,
    'POST',
    { ids: ['a'] },
  ],
  ['item all', () => fi.markAllRead(B), `${ITEMS}/read-all`, 'POST', BEFORE],
  ['folders', () => fo.list(), FOLDERS, 'GET'],
  ['new folder', () => fo.create('t'), FOLDERS, 'POST', { name: 't' }],
  ['rename', () => fo.rename('f', 't'), `${FOLDERS}/f`, 'PATCH', { name: 't' }],
  ['folder drop', () => fo.remove('f'), `${FOLDERS}/f`, 'DELETE'],
  [
    'folder read',
    () => fo.markAllRead('f', B),
    `${FOLDERS}/f/read-all`,
    'POST',
    BEFORE,
  ],
  [
    'folder order',
    () => fo.itemsOrder('f', { unread: true }),
    FOLDER_ORDER,
    'GET',
  ],
];

describe('request shapes', () => {
  it.each([
    ['saved', sp.order, `${SAVED}/order`],
    ['all feed items', fi.order, ALL_ORDER],
  ] as const)(
    'serializes unread and keep for %s snapshots',
    async (_, order, path) => {
      await order({ unread: false });
      await order({ unread: true, keep: B });
      expect(recorded()).toEqual([
        [`${path}?unread=false`, 'GET'],
        [`${path}?${UNREAD_WITH_KEEP}`, 'GET'],
      ]);
    }
  );

  it('serializes unread for scoped feed snapshots', async () => {
    await fa.itemsOrder('f', { unread: true });
    await fo.itemsOrder('f', { unread: false });
    expect(recorded()).toEqual([
      [`${FEEDS}/f/items/order?unread=true`, 'GET'],
      [`${FOLDERS}/f/items/order?unread=false`, 'GET'],
    ]);
  });

  it('uploads OPML as a file in multipart form data', async () => {
    const file = new File(['<opml/>'], 'feeds.opml', { type: 'text/xml' });
    await fa.importOpml(file);

    expect(recorded()).toEqual([['/api/opml', 'POST', expect.any(FormData)]]);
    const body = fetchMock.mock.calls[0]?.[1]?.body;
    expect.assert(body instanceof FormData);
    expect([...body.keys()]).toEqual(['file']);
    expect(body.get('file')).toBe(file);
  });

  it.each(SHAPES)('%s', async (_, run, url, method, body) => {
    await run();
    expect(recorded()).toEqual([
      body === undefined ? [url, method] : [url, method, JSON.stringify(body)],
    ]);
  });
});
