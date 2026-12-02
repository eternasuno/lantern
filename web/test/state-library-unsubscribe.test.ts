import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { deferResult } from './support/d-state-mocks';
import {
  createStateTestContext,
  feedOrder,
  makeFeed,
  makeItem,
  uuid,
} from './support/state-fixture';

const B = '019363b8-0000-7000-8000-000000000001';

const context = createStateTestContext();
const { queueLoadedLibrary } = context;
const queueItems = (items: Array<ReturnType<typeof makeItem>>): void => {
  vi.mocked(context.api.feedItemsApi.order).mockResolvedValueOnce(
    feedOrder(items, B)
  );
};

let state: typeof context.state;
let solid: typeof context.solid;
let i18n: typeof context.i18n;
let ui: typeof context.ui;
let releaseMount: () => void = () => {};

const unmountLibrary = (): void => {
  releaseMount();
  releaseMount = () => {};
};

beforeEach(async () => {
  await context.reset();
  ({ state, solid, i18n, ui } = context);
  releaseMount = state.trackLibraryMount();
});

afterEach(unmountLibrary);

describe('unsubscribeFeed reload', () => {
  it('reloads page 1 of an active aggregate scope after deleting a feed', async () => {
    const feedA = makeFeed({ id: uuid(1005) });
    const feedB = makeFeed({ id: uuid(1006) });
    await queueLoadedLibrary({
      scope: { kind: 'all' },
      items: [
        makeItem({ id: uuid(1011), feedId: uuid(1005) }),
        makeItem({ id: uuid(1013), feedId: uuid(1006) }),
      ],
      feeds: [feedA, feedB],
    });

    vi.mocked(context.api.feedsApi.remove).mockResolvedValueOnce(undefined);
    queueItems([
      makeItem({ id: uuid(1013), feedId: uuid(1006) }),
      makeItem({ id: uuid(1014), feedId: uuid(1006) }),
    ]);

    await expect(state.unsubscribeFeed(feedA)).resolves.toBe(true);
    solid.flush();

    const { feedsApi, feedItemsApi } = context.api;
    expect(feedsApi.remove).toHaveBeenCalledExactlyOnceWith(feedA.id);
    expect(feedItemsApi.order).toHaveBeenCalledTimes(2);
    expect(feedItemsApi.order).toHaveBeenNthCalledWith(2, { unread: false });
    expect(vi.mocked(feedsApi.remove).mock.invocationCallOrder[0]).toBeLessThan(
      vi.mocked(feedItemsApi.order).mock.invocationCallOrder[1]
    );
    expect(feedItemsApi.byIds).toHaveBeenCalledTimes(1);
    expect(state.feeds().map((feed) => feed.id)).toEqual([uuid(1006)]);
    expect(state.rowIds()).toEqual([uuid(1013), uuid(1014)]);
    expect(state.listBoundary()).toBe(B);
    expect(ui.currentToast()).toMatchObject({
      message: String(i18n.t('feeds.unsubscribedToast')),
      variant: 'success',
    });
  });
});

describe('unsubscribeFeed unmounted', () => {
  it('skips the page-1 reload when unmounted', async () => {
    const feedA = makeFeed({ id: uuid(1005) });
    const feedB = makeFeed({ id: uuid(1006) });
    await queueLoadedLibrary({
      scope: { kind: 'all' },
      items: [
        makeItem({ id: uuid(1011), feedId: uuid(1005) }),
        makeItem({ id: uuid(1013), feedId: uuid(1006) }),
      ],
      feeds: [feedA, feedB],
    });

    unmountLibrary();
    const batchesBefore = vi.mocked(context.api.feedItemsApi.byIds).mock.calls
      .length;
    vi.mocked(context.api.feedsApi.remove).mockResolvedValueOnce(undefined);
    queueItems([makeItem({ id: uuid(1013), feedId: uuid(1006) })]);

    await expect(state.unsubscribeFeed(feedA)).resolves.toBe(true);
    solid.flush();

    expect(context.api.feedsApi.remove).toHaveBeenCalledExactlyOnceWith(
      feedA.id
    );
    expect(context.api.feedItemsApi.order).toHaveBeenCalledTimes(1);
    expect(context.api.feedItemsApi.byIds).toHaveBeenCalledTimes(batchesBefore);
    expect(state.feeds().map((feed) => feed.id)).toEqual([uuid(1006)]);
    expect(state.rowIds()).toEqual([uuid(1011), uuid(1013)]);
    expect(ui.currentToast()).toMatchObject({
      message: String(i18n.t('feeds.unsubscribedToast')),
      variant: 'success',
    });
  });
});

it('discards in-flight content requested before the feed was deleted', async () => {
  const feedA = makeFeed({ id: uuid(1005) });
  const stale = makeItem({ id: uuid(1012), feedId: feedA.id });
  const kept = makeItem({ id: uuid(1013), feedId: uuid(1006) });
  queueItems([stale, kept]);
  await state.loadScopeFirstPage({ kind: 'all' }, false);
  const { byIds } = context.api.feedItemsApi;
  const lateBatch = deferResult(byIds);
  state.requestWindow({ start: 0, end: 0 });
  const signal = vi.mocked(byIds).mock.lastCall?.[1]?.signal;

  vi.mocked(context.api.feedsApi.remove).mockResolvedValueOnce(undefined);
  queueItems([kept]);
  await expect(state.unsubscribeFeed(feedA)).resolves.toBe(true);
  lateBatch.resolve({ items: [stale] });
  await lateBatch.promise;

  expect(signal?.aborted).toBe(true);
  expect(state.rowIds()).toEqual([kept.id]);
  expect(state.articleById(stale.id)).toBeNull();
  expect(state.listBoundary()).toBe(B);
  expect(state.windowError()).toBeNull();
});

describe('unsubscribeFeed failure', () => {
  it('returns false, shows an error toast, and keeps the feed on failure', async () => {
    const feedA = makeFeed({ id: uuid(1005) });
    await queueLoadedLibrary({
      scope: { kind: 'all' },
      items: [makeItem({ id: uuid(1011), feedId: uuid(1005) })],
      feeds: [feedA],
    });

    const batchesBefore = vi.mocked(context.api.feedItemsApi.byIds).mock.calls
      .length;
    vi.mocked(context.api.feedsApi.remove).mockRejectedValueOnce(
      new context.api.ApiError('FeedRepositoryError', 500)
    );

    await expect(state.unsubscribeFeed(feedA)).resolves.toBe(false);
    solid.flush();

    expect(context.api.feedsApi.remove).toHaveBeenCalledExactlyOnceWith(
      feedA.id
    );
    expect(context.api.feedItemsApi.order).toHaveBeenCalledTimes(1);
    expect(context.api.feedItemsApi.byIds).toHaveBeenCalledTimes(batchesBefore);
    expect(state.feeds().map((feed) => feed.id)).toEqual([uuid(1005)]);
    expect(state.rowIds()).toEqual([uuid(1011)]);
    expect(ui.currentToast()).toMatchObject({
      message: i18n.translateErrorCode('FeedRepositoryError'),
      variant: 'error',
    });
  });
});
