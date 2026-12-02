package worker

import (
	"context"
	"github.com/eternasuno/lantern/internal/domain"
	"testing"
	"time"
)

// The daily 09:00 Asia/Shanghai occurrence on 2026-03-14 is at 01:00 UTC. A
// stored next send time at that occurrence is due for every test clock after
// it; one at the following occurrence is not.
func dueShanghaiOccurrence() time.Time {
	return time.Date(2026, 3, 14, 1, 0, 0, 0, time.UTC)
}

func nextShanghaiOccurrence() time.Time {
	return time.Date(2026, 3, 15, 1, 0, 0, 0, time.UTC)
}

func scheduledDeliverySettings(nextSendAt time.Time) domain.Settings {
	settings := configuredDeliverySettings()
	settings.Kindle.Schedule = &domain.KindleSchedule{Hour: 9, Timezone: "Asia/Shanghai"}
	settings.Kindle.NextSendAt = &nextSendAt

	return settings
}

func storedNextSendAt(t *testing.T, settings *fakeSettingRepository) time.Time {
	t.Helper()

	stored, err := settings.Get(context.Background())
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}

	if stored.Kindle == nil || stored.Kindle.NextSendAt == nil {
		t.Fatalf("stored kindle settings = %+v, want a next send time", stored.Kindle)
	}

	return *stored.Kindle.NextSendAt
}
