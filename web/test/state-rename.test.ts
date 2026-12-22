import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { deferResult } from './support/d-state-mocks';
import {
  createStateTestContext,
  feedOrder,
  makeFeed,
  makeItem,
  makePage,
  uuid,
} from './support/state-fixture';

const context = createStateTestContext();

beforeEach(async () => {
  await context.reset();
  context.mountLibrary();
});

afterEach(context.unmountLibrary);

const feedA = makeFeed({ id: uuid(1), title: 'Alpha' });
const feedB = makeFeed({ id: uuid(2), title: 'Beta' });
const itemA = makeItem({ id: uuid(11), feedId: feedA.id });
const itemB = makeItem({ id: uuid(12), feedId: feedB.id });

const loadAll = () =>
  context.queueLoadedLibrary({
    scope: { kind: 'all' },
    items: [itemA, itemB],
    feeds: [feedA, feedB],
  });

it('renames a feed and reloads the sidebar and grouped list in title order', async () => {
  await loadAll();
  const { state, api, ui } = context;
  const renamed = { ...feedA, title: 'Zulu' };
  vi.mocked(api.feedsApi.setTitle).mockResolvedValueOnce(undefined);
  context.queueSidebar({ feeds: [feedB, renamed] });
  vi.mocked(api.feedItemsApi.order).mockResolvedValueOnce(
    feedOrder([itemB, itemA])
  );
  vi.mocked(api.feedItemsApi.byIds).mockResolvedValue({
    items: [itemA, itemB],
  });

  await state.renameFeed(feedA.id, 'Zulu');
  expect(api.feedsApi.setTitle).toHaveBeenCalledExactlyOnceWith(
    feedA.id,
    'Zulu'
  );
  expect(ui.currentToast()?.message).toBe(
    String(context.i18n.t('rename.savedToast'))
  );
  await vi.waitFor(() => {
    context.solid.flush();
    expect(state.feeds().map((feed) => feed.title)).toEqual(['Beta', 'Zulu']);
    expect(state.rowIds()).toEqual([itemB.id, itemA.id]);
  });
});

it('ignores a rename that settles after the session ends', async () => {
  await loadAll();
  const { state, api, ui } = context;
  const pending = deferResult(api.feedsApi.setTitle);
  const renaming = state.renameFeed(feedA.id, 'Zulu');
  state.markUnauthenticated();
  const orderCalls = vi.mocked(api.feedItemsApi.order).mock.calls.length;
  pending.resolve(undefined);
  await renaming;

  expect(ui.currentToast()).toBeNull();
  expect(api.feedItemsApi.order).toHaveBeenCalledTimes(orderCalls);
});

it('keeps a renamed saved page when an older detail response arrives late', async () => {
  const page = makePage({ id: uuid(21), title: 'Before' });
  await context.queueLoadedLibrary({ scope: { kind: 'later' }, items: [page] });
  const { state, api } = context;
  const detail = deferResult(api.savedPagesApi.getById);
  const opening = state.openArticleByRoute({ kind: 'later' }, page.id);
  vi.mocked(api.savedPagesApi.setTitle).mockResolvedValueOnce(undefined);
  await state.renameSavedPage(page.id, 'After');

  detail.resolve(page);
  await opening;
  context.solid.flush();
  expect(state.articleById(page.id)?.title).toBe('After');
});
