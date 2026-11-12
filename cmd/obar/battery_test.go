package main

import "testing"

// TestBatteryCurrentProfileUsesTheSharedCheck: with the persistent band gone,
// the current profile is marked by the same inline check as the Wi-Fi current
// row, not by a special block.
func TestBatteryCurrentProfileUsesTheSharedCheck(t *testing.T) {
	rows := batteryProfileRows([]string{"performance", "balanced", "power-saver"}, "balanced")
	if len(rows) != 3 {
		t.Fatalf("rows = %d", len(rows))
	}
	for index, row := range rows {
		if index == 1 {
			if !row.Current || row.Suffix != "\uf00c" {
				t.Fatalf("current profile = %+v, want Current and the shared check", row)
			}
			continue
		}
		if row.Current || row.Suffix != "" {
			t.Fatalf("non-current profile %q = %+v, want no check", row.ID, row)
		}
	}
}
