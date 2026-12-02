import type { StoreSetter } from 'solid-js';
import { beforeEach, onTestFinished, vi } from 'vitest';
import type { Settings } from '../../src/api';
import type { SettingsDrafts } from '../../src/state';
import { createStateTestContext } from './state-fixture';

export const createSettingsDraftFixture = (defaults: () => Settings) => {
  const ctx = createStateTestContext();
  let drafts: SettingsDrafts;
  let setDrafts: StoreSetter<SettingsDrafts>;

  beforeEach(async () => {
    await ctx.reset();
    onTestFinished(
      ctx.solid.createRoot((dispose) => {
        [drafts, setDrafts] = ctx.solid.createStore(
          ctx.state.draftsFromSettings(null)
        );

        return dispose;
      })
    );
  });

  const load = async (loaded = defaults()): Promise<void> => {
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

  const edit = (patch: Partial<SettingsDrafts>): void => {
    setDrafts((draft) => ({ ...draft, ...patch }));
    ctx.solid.flush();
  };

  return {
    ctx,
    load,
    edit,
    get drafts() {
      return drafts;
    },
    get setDrafts() {
      return setDrafts;
    },
  };
};
