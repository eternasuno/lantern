import { beforeEach, expect, it, vi } from 'vitest';
import { deferApiCall } from './support/mark-all-mocks';
import {
  createStateTestContext,
  makeFeed,
  makeFolder,
  makeItem,
  uuid,
} from './support/state-fixture';

const B1 = '019363b8-0000-7000-8000-000000000001';
const B2 = '019363b8-0000-7000-8000-000000000002';

const ctx = createStateTestContext();

beforeEach(async () => {
  await ctx.reset();
});

it('refreshes the open article of a feed moved out of the folder after mark-all was sent', async () => {
  const { api, state, solid } = ctx;
  const { feedItemsApi, feedsApi, foldersApi } = api;
  const release = state.trackLibraryMount();
  ctx.queueSidebar({
    feeds: [makeFeed({ id: uuid(1001), folderId: 'A' })],
    folders: [makeFolder('A')],
  });
  await state.refreshSidebar();
  vi.mocked(foldersApi.itemsOrder).mockResolvedValue({
    groups: [],
    boundary: B2,
  });
  await state.loadScopeFirstPage({ kind: 'folder', folderId: 'A' }, false);
  solid.flush();
  const markAll = deferApiCall(foldersApi.markAllRead);
  const item = makeItem({ id: B1, feedId: uuid(1001) });
  vi.mocked(feedItemsApi.getById)
    .mockResolvedValueOnce(item)
    .mockResolvedValueOnce({ ...item, read: true });

  await state.openArticleByRoute({ kind: 'folder', folderId: 'A' }, B1);
  const marking = state.markScopeAllRead({ kind: 'folder', folderId: 'A' });
  await vi.waitFor(() =>
    expect(foldersApi.markAllRead).toHaveBeenCalledExactlyOnceWith('A', B2)
  );
  await expect(
    state.moveFeedToFolder(makeFeed({ id: uuid(1001), folderId: 'A' }), null)
  ).resolves.toBe(true);
  expect(feedsApi.moveToFolder).toHaveBeenCalledExactlyOnceWith(
    uuid(1001),
    null
  );
  markAll.resolve();
  await marking;
  solid.flush();

  expect(feedItemsApi.getById).toHaveBeenNthCalledWith(2, B1);
  expect(
    vi.mocked(feedItemsApi.getById).mock.invocationCallOrder[1]
  ).toBeGreaterThan(
    vi.mocked(foldersApi.markAllRead).mock.invocationCallOrder[0]
  );
  expect(state.openArticle()?.read).toBe(true);
  release();
});
