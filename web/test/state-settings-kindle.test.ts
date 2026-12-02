import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Settings } from '../src/api';
import type { SettingsDrafts } from '../src/state';
import {
  createStateTestContext,
  makeKindleSettings as makeSettings,
} from './support/state-fixture';

vi.mock('../src/state/browserTimezone', () => ({
  browserTimezone: () => 'Asia/Shanghai',
}));

type StoreSetter = import('solid-js').StoreSetter<SettingsDrafts>;

const ctx = createStateTestContext();
let drafts: SettingsDrafts;
let setDrafts: StoreSetter;
let disposeRoot: (() => void) | undefined;

beforeEach(async () => {
  await ctx.reset();
  disposeRoot = ctx.solid.createRoot((dispose) => {
    const [store, setStore] = ctx.solid.createStore<SettingsDrafts>(
      ctx.state.draftsFromSettings(null)
    );
    drafts = store;
    setDrafts = setStore;
    return dispose;
  });
});

afterEach(() => {
  disposeRoot?.();
  disposeRoot = undefined;
});

const load = async (loaded: Settings = makeSettings()): Promise<void> => {
  vi.mocked(ctx.api.settingsApi.get).mockResolvedValueOnce(loaded);
  vi.mocked(ctx.api.kindleApi.listSends).mockResolvedValueOnce({
    running: false,
    items: [],
  });
  await ctx.state.loadSettings((next) => {
    setDrafts(() => ctx.state.draftsFromSettings(next));
  });
  ctx.solid.flush();
};

const SAVED_KINDLE = {
  kindleEmail: 'kindle@example.com',
  language: 'zh',
  schedule: { hour: 8, minute: 0, timezone: 'Asia/Shanghai' },
  nextSendAt: '2026-11-20T00:00:00Z',
};

const edit = (patch: Partial<SettingsDrafts>): void => {
  setDrafts((d) => ({ ...d, ...patch }));
  ctx.solid.flush();
};

const loadWithoutSchedule = (): Promise<void> =>
  load(
    makeSettings({
      kindle: { kindleEmail: 'kindle@example.com', language: 'zh' },
    })
  );

/** Saves successfully and answers the follow-up settings request with `reread`. */
const saveRereading = async (reread: Settings): Promise<void> => {
  vi.mocked(ctx.api.settingsApi.updateKindle).mockResolvedValueOnce(undefined);
  vi.mocked(ctx.api.settingsApi.get).mockResolvedValueOnce(reread);
  await expect(ctx.state.saveKindle(drafts, setDrafts)).resolves.toBe(true);
  ctx.solid.flush();
};

const saveWithoutReread = async (): Promise<void> => {
  vi.mocked(ctx.api.settingsApi.updateKindle).mockResolvedValueOnce(undefined);
  vi.mocked(ctx.api.settingsApi.get).mockRejectedValueOnce(
    new ctx.api.ApiError('SettingRepositoryError', 500)
  );
  await expect(ctx.state.saveKindle(drafts, setDrafts)).resolves.toBe(true);
  ctx.solid.flush();
};

describe('kindle save', () => {
  it('sends the timezone inside the schedule and clears dirty state', async () => {
    await load();
    edit({
      kindleEmail: ' new@kindle.com ',
      timezone: 'Europe/Paris',
      scheduleHour: 7,
      scheduleMinute: 30,
    });
    expect(ctx.state.isSectionDirty('kindle', drafts)).toBe(true);
    const savedKindle = {
      kindleEmail: 'new@kindle.com',
      language: 'zh' as const,
      schedule: { hour: 7, minute: 30, timezone: 'Europe/Paris' },
      nextSendAt: '2026-11-21T05:30:00Z',
    };

    await saveRereading(makeSettings({ retention: 999, kindle: savedKindle }));

    const body = vi.mocked(ctx.api.settingsApi.updateKindle).mock.calls[0]?.[0];
    expect(body).toEqual({
      kindleEmail: 'new@kindle.com',
      language: 'zh',
      schedule: { hour: 7, minute: 30, timezone: 'Europe/Paris' },
    });
    expect('timezone' in (body ?? {})).toBe(false);
    expect(ctx.api.settingsApi.get).toHaveBeenCalledTimes(2);
    expect(
      vi.mocked(ctx.api.settingsApi.get).mock.invocationCallOrder[1]
    ).toBeGreaterThan(
      vi.mocked(ctx.api.settingsApi.updateKindle).mock.invocationCallOrder[0]
    );
    expect(ctx.state.settings()?.retention).toBe(100);
    expect(ctx.state.settings()?.kindle).toEqual(savedKindle);
    expect(drafts.kindleEmail).toBe('new@kindle.com');
    expect(ctx.state.isSectionDirty('kindle', drafts)).toBe(false);
    expect(ctx.ui.currentToast()?.message).toBe(
      String(ctx.i18n.t('settings.kindleSavedToast'))
    );
  });
});

describe('kindle schedule enable', () => {
  it('enables scheduled sending at the default 08:00 in the device time zone', async () => {
    await loadWithoutSchedule();
    edit({ scheduleEnabled: true });

    await saveRereading(
      makeSettings({
        kindle: {
          kindleEmail: 'kindle@example.com',
          language: 'zh',
          schedule: { hour: 8, minute: 0, timezone: 'Asia/Shanghai' },
          nextSendAt: '2026-11-21T08:00:00Z',
        },
      })
    );

    expect(ctx.api.settingsApi.updateKindle).toHaveBeenCalledWith({
      kindleEmail: 'kindle@example.com',
      language: 'zh',
      schedule: { hour: 8, minute: 0, timezone: 'Asia/Shanghai' },
    });
    expect(ctx.state.isSectionDirty('kindle', drafts)).toBe(false);
  });
});

describe('kindle schedule disable', () => {
  it('omits the schedule and the timezone when scheduled sending is off', async () => {
    await load();
    edit({ scheduleEnabled: false, scheduleHour: 21, scheduleMinute: 45 });
    const disabledKindle = {
      kindleEmail: 'kindle@example.com',
      language: 'zh' as const,
    };

    await saveRereading(makeSettings({ kindle: disabledKindle }));

    const body = vi.mocked(ctx.api.settingsApi.updateKindle).mock.calls[0]?.[0];
    expect(body).toEqual(disabledKindle);
    expect('schedule' in (body ?? {})).toBe(false);
    expect('timezone' in (body ?? {})).toBe(false);
    expect(ctx.state.settings()?.kindle).toEqual(disabledKindle);
    expect(ctx.state.settings()?.kindle?.nextSendAt).toBeUndefined();
    expect(ctx.state.isSectionDirty('kindle', drafts)).toBe(false);
  });

  it('does not send an edited timezone while scheduled sending stays off', async () => {
    await loadWithoutSchedule();
    edit({ kindleEmail: 'other@kindle.com', timezone: 'Asia/Tokyo' });

    await saveRereading(
      makeSettings({
        kindle: { kindleEmail: 'other@kindle.com', language: 'zh' },
      })
    );

    const body = vi.mocked(ctx.api.settingsApi.updateKindle).mock.calls[0]?.[0];
    expect(body).toEqual({ kindleEmail: 'other@kindle.com', language: 'zh' });
    expect('timezone' in (body ?? {})).toBe(false);
    expect(ctx.state.isSectionDirty('kindle', drafts)).toBe(false);
  });
});

describe('kindle save fallback', () => {
  it('falls back to the submitted values and clears nextSendAt when the schedule changed and the re-read fails', async () => {
    await load();
    edit({ kindleEmail: 'fallback@kindle.com', scheduleHour: 9 });

    await saveWithoutReread();

    expect(ctx.state.settings()?.kindle).toEqual({
      kindleEmail: 'fallback@kindle.com',
      language: 'zh',
      schedule: { hour: 9, minute: 0, timezone: 'Asia/Shanghai' },
    });
    expect(ctx.state.settings()?.kindle?.nextSendAt).toBeUndefined();
    expect(ctx.state.isSectionDirty('kindle', drafts)).toBe(false);
    expect(ctx.ui.currentToast()?.message).toBe(
      String(ctx.i18n.t('settings.kindleSavedToast'))
    );
  });

  it.each([
    ['hour', { scheduleHour: 9 }],
    ['minute', { scheduleMinute: 30 }],
    ['timezone', { timezone: 'UTC' }],
    ['schedule toggle', { scheduleEnabled: false }],
  ])(
    'clears nextSendAt when the %s changed and the re-read fails',
    async (_, patch) => {
      await load();
      edit(patch);

      await saveWithoutReread();

      expect(ctx.state.settings()?.kindle?.nextSendAt).toBeUndefined();
    }
  );

  it('keeps nextSendAt when only the address changed and the re-read fails', async () => {
    await load();
    edit({ kindleEmail: 'fallback@kindle.com' });

    await saveWithoutReread();

    expect(ctx.state.settings()?.kindle).toEqual({
      ...SAVED_KINDLE,
      kindleEmail: 'fallback@kindle.com',
      language: 'zh',
    });
  });
});

describe('kindle save failure', () => {
  it.each([
    {
      error: 'InvalidKindleSetting',
      status: 400,
      email: 'bad-email',
      initial: makeSettings(),
    },
    {
      error: 'SMTPNotConfigured',
      status: 422,
      email: 'a@kindle.com',
      initial: makeSettings({ smtp: undefined, kindle: undefined }),
    },
  ])(
    'reports $error and preserves saved settings',
    async ({ error, status, email, initial }) => {
      await load(initial);
      setDrafts((d) => ({ ...d, kindleEmail: email }));
      ctx.solid.flush();
      vi.mocked(ctx.api.settingsApi.updateKindle).mockRejectedValueOnce(
        new ctx.api.ApiError(error, status)
      );

      await expect(ctx.state.saveKindle(drafts, setDrafts)).resolves.toBe(
        false
      );
      ctx.solid.flush();
      expect(ctx.state.settings()?.kindle).toEqual(initial.kindle);
      expect(ctx.ui.currentToast()?.message).toBe(
        ctx.i18n.translateErrorCode(error)
      );
      expect(ctx.state.isSaving()).toBe(false);
    }
  );
});
