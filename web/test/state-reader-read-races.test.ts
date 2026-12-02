import { beforeEach, describe, expect, it, vi } from 'vitest';
import { deferResult } from './support/d-state-mocks';
import {
  createStateTestContext,
  makePage,
  savedOrder,
  uuid,
} from './support/state-fixture';

const BOUNDARY = uuid(0);
const ctx = createStateTestContext();

beforeEach(async () => {
  await ctx.reset();
});

describe('read on open before slow list snapshot', () => {
  it('keeps read-on-open when detail resolves and PATCHes before slow page 1 returns', async () => {
    const { state, solid } = ctx;
    const items = [makePage({ id: uuid(1018) }), makePage({ id: uuid(1019) })];
    vi.mocked(ctx.api.savedPagesApi.order).mockResolvedValueOnce(
      savedOrder(items, BOUNDARY)
    );
    const page1 = deferResult(ctx.api.savedPagesApi.byIds);
    const detail = deferResult(ctx.api.savedPagesApi.getById);

    await state.loadScopeFirstPage({ kind: 'later' }, false);
    state.requestWindow({ start: 0, end: 0 });
    expect(ctx.api.savedPagesApi.order).toHaveBeenCalledTimes(1);
    expect(ctx.api.savedPagesApi.byIds).toHaveBeenCalledTimes(1);
    const opening = state.openArticleByRoute({ kind: 'later' }, uuid(1018));
    solid.flush();

    vi.mocked(ctx.api.savedPagesApi.setRead).mockResolvedValueOnce(undefined);
    detail.resolve(makePage({ id: uuid(1018), read: false }));
    await opening;
    solid.flush();

    expect(state.openArticle()?.read).toBe(true);

    page1.resolve({ items });
    await vi.waitFor(() =>
      expect(state.articleById(uuid(1019))).not.toBeNull()
    );
    solid.flush();

    expect(state.articleById(uuid(1018))?.read).toBe(true);
    expect(state.openArticle()?.read).toBe(true);
  });
});

describe('slow list snapshot before read on open', () => {
  it('marks read-on-open when page 1 returns before detail', async () => {
    const { state, solid } = ctx;
    const items = [makePage({ id: uuid(1018) }), makePage({ id: uuid(1019) })];
    vi.mocked(ctx.api.savedPagesApi.order).mockResolvedValueOnce(
      savedOrder(items, BOUNDARY)
    );
    const page1 = deferResult(ctx.api.savedPagesApi.byIds);
    const detail = deferResult(ctx.api.savedPagesApi.getById);

    await state.loadScopeFirstPage({ kind: 'later' }, false);
    state.requestWindow({ start: 0, end: 0 });
    expect(ctx.api.savedPagesApi.order).toHaveBeenCalledTimes(1);
    expect(ctx.api.savedPagesApi.byIds).toHaveBeenCalledTimes(1);
    const opening = state.openArticleByRoute({ kind: 'later' }, uuid(1018));
    solid.flush();

    page1.resolve({ items });
    await vi.waitFor(() =>
      expect(state.articleById(uuid(1018))).not.toBeNull()
    );
    solid.flush();

    expect(state.articleById(uuid(1018))?.read).toBe(false);

    vi.mocked(ctx.api.savedPagesApi.setRead).mockResolvedValueOnce(undefined);
    detail.resolve(makePage({ id: uuid(1018), read: false }));
    await opening;
    solid.flush();

    expect(state.articleById(uuid(1018))?.read).toBe(true);
    expect(state.openArticle()?.read).toBe(true);
  });
});

describe('local toggle during detail load', () => {
  it('preserves a local read toggle made while detail fetch is still in flight', async () => {
    const { state, solid } = ctx;
    const items = [makePage({ id: uuid(1018) })];
    vi.mocked(ctx.api.savedPagesApi.order).mockResolvedValueOnce(
      savedOrder(items, BOUNDARY)
    );
    const page1 = deferResult(ctx.api.savedPagesApi.byIds);
    const detail = deferResult(ctx.api.savedPagesApi.getById);

    await state.loadScopeFirstPage({ kind: 'later' }, false);
    state.requestWindow({ start: 0, end: 0 });
    expect(ctx.api.savedPagesApi.order).toHaveBeenCalledTimes(1);
    expect(ctx.api.savedPagesApi.byIds).toHaveBeenCalledTimes(1);
    const opening = state.openArticleByRoute({ kind: 'later' }, uuid(1018));
    solid.flush();

    page1.resolve({ items });
    await vi.waitFor(() =>
      expect(state.articleById(uuid(1018))).not.toBeNull()
    );

    const patch = deferResult(ctx.api.savedPagesApi.setRead);
    const toggling = state.toggleArticleRead(uuid(1018), true);
    patch.resolve();
    await toggling;
    solid.flush();

    detail.resolve(makePage({ id: uuid(1018), read: false }));
    await opening;
    solid.flush();

    expect(ctx.api.savedPagesApi.setRead).toHaveBeenCalledExactlyOnceWith(
      uuid(1018),
      true
    );
    expect(state.articleById(state.rowIds()[0])?.read).toBe(true);
    expect(state.openArticle()?.read).toBe(true);
  });
});
