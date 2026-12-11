import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { ApiToken } from '../src/api';
import { createStateTestContext, uuid } from './support/state-fixture';

const ctx = createStateTestContext();
const existing: ApiToken = {
  id: uuid(1),
  name: 'Existing',
  createdAt: '2026-12-10T00:00:00Z',
};
const created = { ...existing, id: uuid(2), name: 'Shortcut' };

beforeEach(async () => {
  await ctx.reset();
  ctx.i18n.setLocale('zh-CN');
});
afterEach(() => ctx.ui.dismissToast());

it('loads token metadata, appends created metadata and revokes by ID', async () => {
  const { api, state, ui } = ctx;
  const token = 'lt_test_secret';
  vi.mocked(api.settingsApi.listTokens).mockResolvedValue([existing]);
  vi.mocked(api.settingsApi.createToken).mockResolvedValue({
    item: created,
    token,
  });
  vi.mocked(api.settingsApi.deleteToken).mockResolvedValue(undefined);

  expect(state.apiTokens()).toBeUndefined();
  await state.loadApiTokens();
  expect(state.apiTokens()).toEqual([existing]);

  await expect(state.createApiToken(' Shortcut ')).resolves.toBe(token);
  expect(api.settingsApi.createToken).toHaveBeenCalledExactlyOnceWith(
    'Shortcut'
  );
  expect(state.apiTokens()).toEqual([existing, created]);

  await state.revokeApiToken(existing.id);
  expect(api.settingsApi.deleteToken).toHaveBeenCalledExactlyOnceWith(
    existing.id
  );
  expect(state.apiTokens()).toEqual([created]);
  expect(ui.currentToast()).toMatchObject({
    message: 'Token 已撤销',
    variant: 'success',
  });
});

it('keeps a mutation when an older list response arrives later', async () => {
  const { api, state } = ctx;
  const refresh = Promise.withResolvers<Array<ApiToken>>();
  vi.mocked(api.settingsApi.listTokens)
    .mockResolvedValueOnce([existing])
    .mockReturnValueOnce(refresh.promise);
  vi.mocked(api.settingsApi.createToken).mockResolvedValue({
    item: created,
    token: 'lt_test_secret',
  });
  await state.loadApiTokens();

  const reloading = state.loadApiTokens();
  await state.createApiToken(created.name);
  refresh.resolve([existing]);
  await reloading;

  expect(state.apiTokens()).toEqual([existing, created]);
});

it.each(['listTokens', 'createToken', 'deleteToken'] as const)(
  '%s reports localized errors',
  async (method) => {
    const { api, state, ui } = ctx;
    const { ApiError } = api;
    vi.mocked(api.settingsApi.listTokens).mockResolvedValue([existing]);
    await state.loadApiTokens();
    vi.mocked(api.settingsApi[method]).mockRejectedValue(
      new ApiError('APITokenRepositoryError', 500)
    );

    const operations = {
      listTokens: state.loadApiTokens,
      createToken: () => state.createApiToken(created.name),
      deleteToken: () => state.revokeApiToken(existing.id),
    };
    await operations[method]();

    expect(state.apiTokens()).toEqual([existing]);
    expect(ui.currentToast()).toMatchObject({
      message: '暂时无法访问 API Token，请稍后重试',
      variant: 'error',
    });
  }
);
