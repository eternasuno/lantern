import { beforeEach, describe, expect, it, vi } from 'vitest';
import { LatestTokenMap } from '../src/state/library-mutations';
import { deferResult } from './support/d-state-mocks';
import {
  createStateTestContext,
  makeFeed,
  makeItem,
  uuid,
} from './support/state-fixture';

const ctx = createStateTestContext();

beforeEach(async () => {
  await ctx.reset();
});

describe('feed move', () => {
  it('moves a feed out of the open folder scope without reloading the list', async () => {
    const { state, solid, ui, i18n } = ctx;
    const target = makeFeed({ id: uuid(1001), folderId: 'd1' });
    await ctx.queueLoadedLibrary({
      scope: { kind: 'folder', folderId: 'd1' },
      items: [
        makeItem({ id: uuid(1007), feedId: uuid(1001) }),
        makeItem({ id: uuid(1008), feedId: uuid(1002) }),
      ],
      feeds: [target, makeFeed({ id: uuid(1002), folderId: 'd1' })],
    });
    expect(state.rowIds()).toHaveLength(2);

    vi.mocked(ctx.api.feedsApi.moveToFolder).mockResolvedValueOnce(undefined);
    await expect(state.moveFeedToFolder(target, null)).resolves.toBe(true);
    solid.flush();

    expect(ctx.api.feedsApi.moveToFolder).toHaveBeenCalledExactlyOnceWith(
      target.id,
      null
    );
    expect(
      state.feeds().find((feed) => feed.id === uuid(1001))?.folderId
    ).toBeNull();
    expect(state.rowIds()).toEqual([uuid(1008)]);
    expect(ctx.api.foldersApi.itemsOrder).toHaveBeenCalledTimes(1);
    expect(ctx.api.feedItemsApi.byIds).toHaveBeenCalledTimes(1);
    expect(ui.currentToast()?.message).toBe(
      String(i18n.t('folders.movedToast'))
    );
  });
});

describe('feed move rollback', () => {
  it('rolls back a failed feed move and restores removed rows', async () => {
    const { state, solid, ui } = ctx;
    const target = makeFeed({ id: uuid(1001), folderId: 'd1' });
    await ctx.queueLoadedLibrary({
      scope: { kind: 'folder', folderId: 'd1' },
      items: [makeItem({ id: uuid(1007), feedId: uuid(1001) })],
      feeds: [target],
    });

    vi.mocked(ctx.api.feedsApi.moveToFolder).mockRejectedValueOnce(
      new ctx.api.ApiError('FolderNotFound', 404)
    );
    await expect(state.moveFeedToFolder(target, null)).resolves.toBe(false);
    solid.flush();

    expect(state.feeds().find((feed) => feed.id === uuid(1001))?.folderId).toBe(
      'd1'
    );
    expect(state.rowIds()).toHaveLength(1);
    expect(ui.currentToast()?.variant).toBe('error');
  });
});

describe('feed move race: late failure', () => {
  it('does not let a late failed move overwrite a newer feed move', async () => {
    const { state, solid } = ctx;
    const target = makeFeed({ id: uuid(1001), folderId: 'd1' });
    await ctx.queueLoadedLibrary({
      scope: { kind: 'folder', folderId: 'd1' },
      items: [
        makeItem({ id: uuid(1007), feedId: uuid(1001) }),
        makeItem({ id: uuid(1008), feedId: uuid(1002) }),
      ],
      feeds: [target, makeFeed({ id: uuid(1002), folderId: 'd1' })],
    });

    const firstMove = deferResult(ctx.api.feedsApi.moveToFolder);
    const secondMove = deferResult(ctx.api.feedsApi.moveToFolder);

    const p1 = state.moveFeedToFolder(target, 'd2');
    const p2 = state.moveFeedToFolder(target, 'd3');
    solid.flush();

    expect(state.feeds().find((feed) => feed.id === uuid(1001))?.folderId).toBe(
      'd3'
    );
    expect(state.rowIds()).toEqual([uuid(1008)]);

    firstMove.reject(new ctx.api.ApiError('FolderNotFound', 404));
    await expect(p1).resolves.toBe(false);
    solid.flush();

    expect(state.feeds().find((feed) => feed.id === uuid(1001))?.folderId).toBe(
      'd3'
    );
    expect(state.rowIds()).toEqual([uuid(1008)]);

    secondMove.resolve();
    await expect(p2).resolves.toBe(true);
    solid.flush();

    expect(state.feeds().find((feed) => feed.id === uuid(1001))?.folderId).toBe(
      'd3'
    );
  });
});

describe('feed move race: confirmed rollback', () => {
  it('rolls back to the confirmed folder when move 1 succeeds and move 2 fails', async () => {
    const { state, solid } = ctx;
    const target = makeFeed({ id: uuid(1001), folderId: 'd1' });
    await ctx.queueLoadedLibrary({
      scope: { kind: 'folder', folderId: 'd1' },
      items: [makeItem({ id: uuid(1007), feedId: uuid(1001) })],
      feeds: [target],
    });

    const firstMove = deferResult(ctx.api.feedsApi.moveToFolder);
    const secondMove = deferResult(ctx.api.feedsApi.moveToFolder);

    const p1 = state.moveFeedToFolder(target, 'd2');
    const p2 = state.moveFeedToFolder(target, 'd3');
    solid.flush();

    firstMove.resolve();
    await expect(p1).resolves.toBe(true);

    secondMove.reject(new ctx.api.ApiError('FolderNotFound', 404));
    await expect(p2).resolves.toBe(false);
    solid.flush();

    expect(state.feeds().find((feed) => feed.id === uuid(1001))?.folderId).toBe(
      'd2'
    );
    expect(state.rowIds()).toHaveLength(0);
  });
});

describe('feed move race: double failure', () => {
  it('restores dropped rows when both overlapping moves fail', async () => {
    const { state, solid } = ctx;
    const target = makeFeed({ id: uuid(1001), folderId: 'd1' });
    await ctx.queueLoadedLibrary({
      scope: { kind: 'folder', folderId: 'd1' },
      items: [makeItem({ id: uuid(1007), feedId: uuid(1001) })],
      feeds: [target],
    });

    const firstMove = deferResult(ctx.api.feedsApi.moveToFolder);
    const secondMove = deferResult(ctx.api.feedsApi.moveToFolder);

    const p1 = state.moveFeedToFolder(target, 'd2');
    const p2 = state.moveFeedToFolder(target, 'd3');
    solid.flush();

    firstMove.reject(new ctx.api.ApiError('FolderNotFound', 404));
    await expect(p1).resolves.toBe(false);

    secondMove.reject(new ctx.api.ApiError('FolderNotFound', 404));
    await expect(p2).resolves.toBe(false);
    solid.flush();

    expect(state.feeds().find((feed) => feed.id === uuid(1001))?.folderId).toBe(
      'd1'
    );
    expect(state.rowIds()).toEqual([uuid(1007)]);
  });
});

describe('feed move race: newer failure settles first', () => {
  it('reconciles to the still-in-flight earlier move when the newer move fails first', async () => {
    const { state, solid, ui, i18n } = ctx;
    const target = makeFeed({ id: uuid(1001), folderId: 'd1' });
    await ctx.queueLoadedLibrary({
      scope: { kind: 'folder', folderId: 'd1' },
      items: [makeItem({ id: uuid(1007), feedId: uuid(1001) })],
      feeds: [target],
    });

    const firstMove = deferResult(ctx.api.feedsApi.moveToFolder);
    const secondMove = deferResult(ctx.api.feedsApi.moveToFolder);

    const p1 = state.moveFeedToFolder(target, 'd2');
    const p2 = state.moveFeedToFolder(target, 'd3');
    solid.flush();

    secondMove.reject(new ctx.api.ApiError('FolderNotFound', 404));
    await expect(p2).resolves.toBe(false);
    solid.flush();

    expect(state.feeds().find((feed) => feed.id === uuid(1001))?.folderId).toBe(
      'd2'
    );
    expect(state.rowIds()).toHaveLength(0);
    expect(ui.currentToast()?.variant).toBe('error');

    firstMove.resolve();
    await expect(p1).resolves.toBe(true);
    solid.flush();

    expect(state.feeds().find((feed) => feed.id === uuid(1001))?.folderId).toBe(
      'd2'
    );
    expect(state.rowIds()).toHaveLength(0);
    expect(ui.currentToast()?.message).toBe(
      String(i18n.t('folders.movedToast'))
    );
  });
});

describe('feed move race: newer success settles first', () => {
  it('keeps the newer move when it succeeds first and the older move settles later', async () => {
    const { state, solid } = ctx;
    const target = makeFeed({ id: uuid(1001), folderId: 'd1' });
    await ctx.queueLoadedLibrary({
      scope: { kind: 'folder', folderId: 'd1' },
      items: [makeItem({ id: uuid(1007), feedId: uuid(1001) })],
      feeds: [target],
    });

    const firstMove = deferResult(ctx.api.feedsApi.moveToFolder);
    const secondMove = deferResult(ctx.api.feedsApi.moveToFolder);

    const p1 = state.moveFeedToFolder(target, 'd2');
    const p2 = state.moveFeedToFolder(target, 'd3');
    solid.flush();

    secondMove.resolve();
    await expect(p2).resolves.toBe(true);
    solid.flush();
    expect(state.feeds().find((feed) => feed.id === uuid(1001))?.folderId).toBe(
      'd3'
    );

    firstMove.reject(new ctx.api.ApiError('FolderNotFound', 404));
    await expect(p1).resolves.toBe(false);
    solid.flush();

    expect(state.feeds().find((feed) => feed.id === uuid(1001))?.folderId).toBe(
      'd3'
    );
    expect(state.rowIds()).toHaveLength(0);
  });
});

describe('LatestTokenMap release', () => {
  it('releases settled keys conditionally without deleting newer claims', () => {
    const map = new LatestTokenMap();
    const t1 = map.claim(uuid(1001));
    const t2 = map.claim(uuid(1001));

    map.release(uuid(1001), t1);
    expect(map.isCurrent(uuid(1001), t2)).toBe(true);

    map.release(uuid(1001), t2);
    expect(map.isCurrent(uuid(1001), t2)).toBe(false);
  });
});
