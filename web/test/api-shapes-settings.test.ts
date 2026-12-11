import { beforeEach, expect, it, vi } from 'vitest';
import { kindleApi, settingsApi } from '../src/api';
import type {
  BrowserlessSettingsInput,
  KindleSettings,
  SmtpSettingsInput,
} from '../src/api/types';
import { jsonResponse, noContentResponse } from './support/api-responses';

vi.unmock(import('../src/api/settings'));

const SETTINGS = '/api/settings';
const TOKENS = `${SETTINGS}/tokens`;

const SERVICES = `${SETTINGS}/services`;

const BROWSERLESS: BrowserlessSettingsInput = {
  url: 'https://browserless.example.com',
  residentialProxy: true,
};

const SMTP: SmtpSettingsInput = {
  senderEmail: 'a@b.c',
  host: 'h',
  port: 465,
  security: 'tls',
};

const KINDLE: KindleSettings = {
  kindleEmail: 'k@example.com',
  language: 'zh',
};

const SCHEDULED_KINDLE: KindleSettings = {
  ...KINDLE,
  schedule: { hour: 8, minute: 30, timezone: 'Asia/Shanghai' },
};

const VALID_SEND = {
  id: '019363b8-0000-7000-8000-000000000000',
  trigger: 'manual',
  status: 'running',
  startedAt: '2026-11-24T00:00:00Z',
  articleCount: 0,
  bookCount: 0,
};

const TOKEN_ITEM = {
  id: '019363b8-0000-7000-8000-000000000001',
  name: 'Shortcut',
  createdAt: '2026-12-10T00:00:00Z',
};
const CREATED_TOKEN = { item: TOKEN_ITEM, token: 'lt_test_secret' };

const RESPONSES: Record<string, unknown> = {
  [`GET ${TOKENS}`]: { items: [TOKEN_ITEM] },
  [`POST ${TOKENS}`]: CREATED_TOKEN,
  [`GET ${SETTINGS}`]: { retention: 100 },
  'POST /api/kindle/send': { item: VALID_SEND },
  'GET /api/kindle/sends': { running: false, items: [] },
};

let fetchMock: ReturnType<typeof vi.fn<typeof fetch>>;

beforeEach(() => {
  fetchMock = vi.fn<typeof fetch>().mockImplementation(async (url, init) => {
    const key = `${init?.method} ${String(url)}`;

    return key in RESPONSES
      ? jsonResponse(RESPONSES[key])
      : noContentResponse();
  });
  vi.stubGlobal('fetch', fetchMock);
});

type Shape = [string, () => Promise<unknown>, string, string, unknown?];

const SHAPES: Array<Shape> = [
  ['settings', () => settingsApi.get(), SETTINGS, 'GET'],
  ['list tokens', () => settingsApi.listTokens(), TOKENS, 'GET'],
  [
    'create token',
    () => settingsApi.createToken(TOKEN_ITEM.name),
    TOKENS,
    'POST',
    { name: TOKEN_ITEM.name },
  ],
  [
    'delete token',
    () => settingsApi.deleteToken('a/b'),
    `${TOKENS}/a%2Fb`,
    'DELETE',
  ],
  [
    'save retention',
    () => settingsApi.updateRetention(5),
    `${SETTINGS}/retention`,
    'PUT',
    { retention: 5 },
  ],
  [
    'save Browserless with a token',
    () => settingsApi.saveBrowserless({ ...BROWSERLESS, token: 'tok' }),
    `${SERVICES}/browserless`,
    'PUT',
    { ...BROWSERLESS, token: 'tok' },
  ],
  [
    'delete Browserless',
    () => settingsApi.deleteBrowserless(),
    `${SERVICES}/browserless`,
    'DELETE',
  ],
  [
    'delete Browserless token',
    () => settingsApi.deleteBrowserlessToken(),
    `${SERVICES}/browserless/token`,
    'DELETE',
  ],
  [
    'save SMTP with an undefined password',
    () => settingsApi.saveSmtp({ ...SMTP, password: undefined }),
    `${SERVICES}/smtp`,
    'PUT',
    SMTP,
  ],
  ['delete SMTP', () => settingsApi.deleteSmtp(), `${SERVICES}/smtp`, 'DELETE'],
  [
    'delete SMTP password',
    () => settingsApi.deleteSmtpPassword(),
    `${SERVICES}/smtp/password`,
    'DELETE',
  ],
  [
    'save Kindle with a schedule',
    () => settingsApi.updateKindle(SCHEDULED_KINDLE),
    `${SETTINGS}/kindle`,
    'PUT',
    SCHEDULED_KINDLE,
  ],
  ['send', () => kindleApi.sendNow(), '/api/kindle/send', 'POST'],
  ['sends', () => kindleApi.listSends(), '/api/kindle/sends', 'GET'],
];

it.each(SHAPES)('%s', async (_, run, url, method, body) => {
  await run();
  expect(
    fetchMock.mock.calls.map(([url, init]) => [url, init?.method, init?.body])
  ).toEqual([[url, method, JSON.stringify(body)]]);
});

it('decodes token metadata and returns the secret only on create', async () => {
  fetchMock.mockResolvedValueOnce(
    jsonResponse({ items: [{ ...TOKEN_ITEM, token: CREATED_TOKEN.token }] })
  );
  await expect(settingsApi.listTokens()).resolves.toEqual([TOKEN_ITEM]);
  await expect(settingsApi.createToken(TOKEN_ITEM.name)).resolves.toEqual(
    CREATED_TOKEN
  );
});

it('rejects a token list with a malformed ID', async () => {
  fetchMock.mockResolvedValueOnce(
    jsonResponse({ items: [{ ...TOKEN_ITEM, id: 'bad' }] })
  );
  await expect(settingsApi.listTokens()).rejects.toMatchObject({
    code: 'InvalidResponse',
  });
});

it('rejects a create response with an empty secret', async () => {
  fetchMock.mockResolvedValueOnce(
    jsonResponse({ item: TOKEN_ITEM, token: '' }, 201)
  );
  await expect(settingsApi.createToken(TOKEN_ITEM.name)).rejects.toMatchObject({
    code: 'InvalidResponse',
  });
});
