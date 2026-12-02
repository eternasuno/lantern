package domain

import "time"

// Clock returns the current time. The program injects the system clock; tests inject fixed or stepping clocks.
type Clock func() time.Time
