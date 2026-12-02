package worker

import (
	"github.com/eternasuno/lantern/internal/domain"
	"time"
)

func scheduledClaim() domain.ClaimedKindleSend {
	return domain.ClaimedKindleSend{
		Claimed:          true,
		Delivery:         deliverySnapshot(configuredDeliverySettings()),
		ScheduleLocation: time.FixedZone("Asia/Shanghai", 8*60*60),
		ScheduledFor:     time.Date(2026, 3, 13, 17, 0, 0, 0, time.UTC),
	}
}
