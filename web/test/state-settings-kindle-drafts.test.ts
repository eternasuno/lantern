import { describe, expect, it, vi } from 'vitest';
import { createSettingsDraftFixture } from './support/settings-draft-fixture';
import { makeKindleSettings } from './support/state-fixture';

vi.mock('../src/state/browserTimezone', () => ({
  browserTimezone: () => 'Europe/Paris',
}));

const fixture = createSettingsDraftFixture(makeKindleSettings);
const { ctx, load, edit } = fixture;

const loadWithoutSchedule = (): Promise<void> =>
  load(
    makeKindleSettings({
      kindle: { kindleEmail: 'kindle@example.com', language: 'zh' },
    })
  );

const kindleDirty = (): boolean =>
  ctx.state.isSectionDirty('kindle', fixture.drafts);

describe('kindle drafts from settings', () => {
  it('defaults to the device time zone with scheduled sending off at 08:00 when Kindle is not configured', async () => {
    await load(makeKindleSettings({ kindle: undefined }));

    expect(fixture.drafts.kindleEmail).toBe('');
    expect(fixture.drafts.kindleLanguage).toBe('zh');
    expect(fixture.drafts.timezone).toBe('Europe/Paris');
    expect(fixture.drafts.scheduleEnabled).toBe(false);
    expect(fixture.drafts.scheduleHour).toBe(8);
    expect(fixture.drafts.scheduleMinute).toBe(0);
    expect(kindleDirty()).toBe(false);
  });

  it('loads a Kindle address without a schedule as disabled with the default time and device time zone', async () => {
    await loadWithoutSchedule();

    expect(fixture.drafts.timezone).toBe('Europe/Paris');
    expect(fixture.drafts.scheduleEnabled).toBe(false);
    expect(fixture.drafts.scheduleHour).toBe(8);
    expect(fixture.drafts.scheduleMinute).toBe(0);
    expect(kindleDirty()).toBe(false);
  });

  it('loads a saved schedule as enabled with its time and timezone', async () => {
    await load(
      makeKindleSettings({
        kindle: {
          kindleEmail: 'kindle@example.com',
          language: 'zh',
          schedule: { hour: 21, minute: 45, timezone: 'Asia/Tokyo' },
        },
      })
    );

    expect(fixture.drafts.timezone).toBe('Asia/Tokyo');
    expect(fixture.drafts.scheduleEnabled).toBe(true);
    expect(fixture.drafts.scheduleHour).toBe(21);
    expect(fixture.drafts.scheduleMinute).toBe(45);
  });

  it('loads the saved primary language', async () => {
    await load(
      makeKindleSettings({
        kindle: { kindleEmail: 'kindle@example.com', language: 'ja' },
      })
    );

    expect(fixture.drafts.kindleLanguage).toBe('ja');
    expect(kindleDirty()).toBe(false);
  });
});

describe('kindle dirty tracking', () => {
  it.each([
    ['timezone', { timezone: 'UTC' }],
    ['schedule toggle', { scheduleEnabled: false }],
    ['hour', { scheduleHour: 9 }],
    ['minute', { scheduleMinute: 5 }],
  ])('marks the saved schedule dirty when %s changes', async (_, patch) => {
    await load();

    edit(patch);
    expect(kindleDirty()).toBe(true);
    expect(ctx.state.hasAnyUnsavedChanges(fixture.drafts)).toBe(true);
  });

  it('marks Kindle dirty when the primary language changes, with or without a schedule', async () => {
    await loadWithoutSchedule();

    edit({ kindleLanguage: 'en' });
    expect(kindleDirty()).toBe(true);

    edit({ kindleLanguage: 'zh' });
    expect(kindleDirty()).toBe(false);
  });

  it('ignores hour, minute and timezone while scheduled sending is disabled', async () => {
    await loadWithoutSchedule();

    edit({ scheduleHour: 21, scheduleMinute: 45, timezone: 'Asia/Tokyo' });
    expect(kindleDirty()).toBe(false);

    edit({ scheduleEnabled: true });
    expect(kindleDirty()).toBe(true);

    edit({ scheduleHour: 8, scheduleMinute: 0, timezone: 'UTC' });
    expect(kindleDirty()).toBe(true);

    edit({ scheduleEnabled: false });
    expect(kindleDirty()).toBe(false);
  });

  it('ignores a timezone change when the saved schedule is disabled in the draft', async () => {
    await load();

    edit({ scheduleEnabled: false, timezone: 'Asia/Tokyo' });
    expect(kindleDirty()).toBe(true);

    edit({ scheduleEnabled: true });
    expect(kindleDirty()).toBe(true);

    edit({ timezone: 'Asia/Shanghai' });
    expect(kindleDirty()).toBe(false);
  });
});
