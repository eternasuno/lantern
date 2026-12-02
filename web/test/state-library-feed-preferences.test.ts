import { beforeEach, describe, expect, it, vi } from 'vitest';
import { deferResult } from './support/d-state-mocks';
import {
  createStateTestContext,
  makeFeed,
  uuid,
} from './support/state-fixture';

const B = uuid(1);
const ctx = createStateTestContext();

beforeEach(async () => {
  await ctx.reset();
});

describe('feed order reload', () => {
  it('reloads the active feed list when its order changes', async () => {
    const { state, solid } = ctx;
    const target = makeFeed({ id: uuid(1001) });
    vi.mocked(ctx.api.feedsApi.itemsOrder).mockResolvedValueOnce({
      groups: [],
      boundary: B,
    });
    await state.loadScopeFirstPage({ kind: 'feed', feedId: uuid(1001) }, false);
    ctx.queueSidebar({ feeds: [target] });
    await state.refreshSidebar();
    solid.flush();

    vi.mocked(ctx.api.feedsApi.setOrder).mockResolvedValueOnce(undefined);
    vi.mocked(ctx.api.feedsApi.itemsOrder).mockResolvedValueOnce({
      groups: [],
      boundary: B,
    });
    await state.changeFeedOrder(target, 'oldest');
    solid.flush();

    expect(ctx.api.feedsApi.setOrder).toHaveBeenCalledExactlyOnceWith(
      target.id,
      'oldest'
    );
    expect(state.feeds()[0].order).toBe('oldest');
    expect(state.listBoundary()).toBe(B);
    expect(ctx.api.feedsApi.itemsOrder).toHaveBeenNthCalledWith(2, target.id, {
      unread: false,
    });
    expect(
      vi.mocked(ctx.api.feedsApi.setOrder).mock.invocationCallOrder[0]
    ).toBeLessThan(
      vi.mocked(ctx.api.feedsApi.itemsOrder).mock.invocationCallOrder[1]
    );
  });
});

describe('feed reader mode', () => {
  it('updates the feed reader mode, reports failures, and discards stale responses', async () => {
    const { state, solid, ui } = ctx;
    const target = makeFeed({ id: uuid(1001) });
    ctx.queueSidebar({ feeds: [target] });
    await state.refreshSidebar();
    solid.flush();

    vi.mocked(ctx.api.feedsApi.setReaderMode).mockResolvedValueOnce(undefined);
    await state.changeFeedReaderMode(target, 'extracted');
    solid.flush();
    expect(ctx.api.feedsApi.setReaderMode).toHaveBeenCalledExactlyOnceWith(
      target.id,
      'extracted'
    );
    expect(state.feeds()[0].readerMode).toBe('extracted');

    vi.mocked(ctx.api.feedsApi.setReaderMode).mockRejectedValueOnce(
      new ctx.api.ApiError('FeedRepositoryError', 500)
    );
    await state.changeFeedReaderMode(target, 'default');
    solid.flush();
    expect(state.feeds()[0].readerMode).toBe('extracted');
    expect(ui.currentToast()?.variant).toBe('error');

    const slow = deferResult(ctx.api.feedsApi.setReaderMode);
    const fast = deferResult(ctx.api.feedsApi.setReaderMode);
    const first = state.changeFeedReaderMode(target, 'extracted');
    const second = state.changeFeedReaderMode(target, 'default');
    fast.resolve();
    await second;
    slow.resolve();
    await first;
    solid.flush();
    expect(state.feeds()[0].readerMode).toBe('default');
  });
});
