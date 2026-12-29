package config

import (
	"testing"
	"time"
)

func TestLocationFallbackNeverDressesAnotherZoneInTheMinskOffset(t *testing.T) {
	cfg := &Config{Timezone: "Mars/Olympus"}
	loc := cfg.Location()
	if loc.String() != DefaultTimezone {
		t.Fatalf("an unloadable zone must fall back to %q by name, got %q", DefaultTimezone, loc.String())
	}
	if _, offset := time.Date(2026, 9, 7, 12, 0, 0, 0, loc).Zone(); offset != 3*60*60 {
		t.Fatalf("fallback offset = %d, want the Minsk three hours", offset)
	}
}

func TestLocationLoadsAConfiguredZoneWithItsOwnOffset(t *testing.T) {
	cfg := &Config{Timezone: "America/Chicago"}
	loc := cfg.Location()
	if loc.String() != "America/Chicago" {
		t.Fatalf("Location = %q, want America/Chicago", loc.String())
	}
	if _, offset := time.Date(2026, 9, 7, 12, 0, 0, 0, loc).Zone(); offset >= 0 {
		t.Fatalf("Chicago offset = %d, want a negative offset, not the Minsk fallback", offset)
	}
}
