import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { kindleApi, settingsApi } from '../src/api';
import type {
  BrowserlessSettingsInput,
  KindleSettings,
  SmtpSettingsInput,
} from '../src/api/types';
import { jsonResponse, noContentResponse } from './support/api-responses';

vi.unmock(import('../src/api/settings'));

const SETTINGS = '/api/settings';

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
  id: 's',
  trigger: 'manual',
  status: 'running',
  startedAt: '2026-11-24T00:00:00Z',
  articleCount: 0,
  bookCount: 0,
};

const RESPONSES: Record<string, unknown> = {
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

afterEach(() => {
  vi.unstubAllGlobals();
});

type Shape = [string, () => Promise<unknown>, string, string, unknown?];

const SHAPES: Array<Shape> = [
  ['settings', () => settingsApi.get(), SETTINGS, 'GET'],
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
    'save Browserless with an undefined token',
    () => settingsApi.saveBrowserless({ ...BROWSERLESS, token: undefined }),
    `${SERVICES}/browserless`,
    'PUT',
    BROWSERLESS,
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
    'save SMTP',
    () => settingsApi.saveSmtp(SMTP),
    `${SERVICES}/smtp`,
    'PUT',
    SMTP,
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
  [
    'save Kindle with the schedule disabled',
    () => settingsApi.updateKindle(KINDLE),
    `${SETTINGS}/kindle`,
    'PUT',
    KINDLE,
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
