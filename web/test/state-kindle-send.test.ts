import { beforeEach, expect, it, vi } from 'vitest';
import type { Settings } from '../src/api';
import { deferResult } from './support/d-state-mocks';
import {
  createStateTestContext,
  makeKindleSettings as makeSettings,
} from './support/state-fixture';

const ctx = createStateTestContext();

beforeEach(async () => {
  await ctx.reset();
});

const load = async (loaded: Settings = makeSettings()): Promise<void> => {
  vi.mocked(ctx.api.settingsApi.get).mockResolvedValueOnce(loaded);
  vi.mocked(ctx.api.kindleApi.listSends).mockResolvedValueOnce({
    running: false,
    items: [],
  });
  await ctx.state.loadSettings();
  ctx.solid.flush();
};

it('queues a manual Kindle send and prepends it to the history', async () => {
  await load();
  const record = {
    id: 's1',
    trigger: 'manual' as const,
    status: 'running' as const,
    articleCount: 0,
    bookCount: 0,
    startedAt: '2026-11-19T08:00:00Z',
  };
  vi.mocked(ctx.api.kindleApi.sendNow).mockResolvedValueOnce(record);

  await ctx.state.triggerKindleSend();
  ctx.solid.flush();

  expect(ctx.api.kindleApi.sendNow).toHaveBeenCalledWith();
  expect(ctx.state.kindleSends().map((send) => send.id)).toEqual(['s1']);
  expect(ctx.state.kindleRunning()).toBe(true);
  expect(ctx.state.kindleSending()).toBe(false);
  expect(ctx.ui.currentToast()?.message).toBe(
    String(ctx.i18n.t('kindle.queuedToast'))
  );
});

it.each(['send first', 'history first', 'full history'])(
  'keeps the queued send once in the latest 20 records (%s)',
  async (order) => {
    await load();
    const record = {
      id: 'new',
      trigger: 'manual' as const,
      status: 'running' as const,
      articleCount: 0,
      bookCount: 0,
      startedAt: '2026-11-19T08:00:00Z',
    };
    const previous = Array.from({ length: 20 }, (_, index) => ({
      ...record,
      id: String(index),
      status: 'succeeded' as const,
    }));
    const history = deferResult(ctx.api.kindleApi.listSends);
    const send = deferResult(ctx.api.kindleApi.sendNow);
    const latest = [record, ...previous.slice(0, 19)];
    const refreshing = ctx.state.refreshKindleSends();
    const reread = deferResult(ctx.api.kindleApi.listSends);
    const sending = ctx.state.triggerKindleSend();
    if (order === 'send first') {
      send.resolve(record);
      await sending;
      history.resolve({ running: false, items: previous });
      await refreshing;
    } else {
      const running = order === 'history first';
      history.resolve({ running, items: running ? latest : previous });
      await refreshing;
      send.resolve(record);
      await sending;
    }

    ctx.solid.flush();
    expect(ctx.state.kindleSends()).toEqual(
      order === 'send first' ? [record] : latest
    );
    expect(ctx.state.kindleRunning()).toBe(true);

    reread.resolve({ running: false, items: previous });
    await vi.waitFor(() => expect(ctx.state.kindleRunning()).toBe(false));
    expect(ctx.state.kindleSends()).toEqual(previous);
  }
);

it('recovers the running state after a 409 send conflict', async () => {
  await load();
  const running = {
    id: 's1',
    trigger: 'scheduled' as const,
    status: 'running' as const,
    articleCount: 0,
    bookCount: 0,
    startedAt: '2026-11-19T08:00:00Z',
  };
  vi.mocked(ctx.api.kindleApi.sendNow).mockRejectedValueOnce(
    new ctx.api.ApiError('KindleSendInProgress', 409)
  );
  const history = deferResult(ctx.api.kindleApi.listSends);

  const sending = ctx.state.triggerKindleSend();
  await vi.waitFor(() =>
    expect(ctx.api.kindleApi.listSends).toHaveBeenCalledTimes(2)
  );
  expect(ctx.state.kindleSending()).toBe(false);

  history.resolve({ running: true, items: [running] });
  await sending;
  ctx.solid.flush();

  expect(ctx.api.kindleApi.listSends).toHaveBeenCalledTimes(2);
  expect(
    vi.mocked(ctx.api.kindleApi.listSends).mock.invocationCallOrder[1]
  ).toBeGreaterThan(
    vi.mocked(ctx.api.kindleApi.sendNow).mock.invocationCallOrder[0]
  );
  expect(ctx.state.kindleRunning()).toBe(true);
  expect(ctx.state.kindleSends()).toHaveLength(1);
  expect(ctx.ui.currentToast()?.message).toBe(
    ctx.i18n.translateErrorCode('KindleSendInProgress')
  );
});

it('does not queue a second send while one is in flight', async () => {
  await load();
  const slow = deferResult(ctx.api.kindleApi.sendNow);
  const sending = ctx.state.triggerKindleSend();
  ctx.solid.flush();
  expect(ctx.state.kindleSending()).toBe(true);

  await ctx.state.triggerKindleSend();
  expect(ctx.api.kindleApi.sendNow).toHaveBeenCalledTimes(1);
  expect(ctx.api.settingsApi.get).toHaveBeenCalledTimes(1);
  expect(ctx.api.kindleApi.listSends).toHaveBeenCalledTimes(1);

  slow.resolve({
    id: 's1',
    trigger: 'manual',
    status: 'running',
    articleCount: 0,
    bookCount: 0,
    startedAt: '2026-11-19T08:00:00Z',
  });
  await sending;
  ctx.solid.flush();
  expect(ctx.state.kindleSending()).toBe(false);
});

it('Kindle history refresh: re-reads send history and running state, keeping snapshot on failure', async () => {
  await load();
  const done = {
    id: 's2',
    trigger: 'scheduled' as const,
    status: 'succeeded' as const,
    articleCount: 2,
    bookCount: 1,
    startedAt: '2026-11-20T08:00:00Z',
  };
  vi.mocked(ctx.api.kindleApi.listSends).mockResolvedValueOnce({
    running: false,
    items: [done],
  });

  await ctx.state.refreshKindleSends();
  ctx.solid.flush();

  expect(ctx.api.kindleApi.listSends).toHaveBeenCalledTimes(2);
  expect(ctx.state.kindleRunning()).toBe(false);
  expect(ctx.state.kindleSends().map((send) => send.id)).toEqual(['s2']);

  vi.mocked(ctx.api.kindleApi.listSends).mockRejectedValueOnce(
    new ctx.api.ApiError('SettingRepositoryError', 500)
  );
  await ctx.state.refreshKindleSends();
  ctx.solid.flush();
  expect(ctx.state.kindleSends().map((send) => send.id)).toEqual(['s2']);
});
