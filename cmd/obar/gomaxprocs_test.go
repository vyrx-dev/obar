package main

import "testing"

func TestApplyDefaultGOMAXPROCS(t *testing.T) {
	tests := []struct {
		name      string
		env       string
		current   int
		wantSet   bool
		wantValue int
	}{
		{name: "empty caps above two", env: "", current: 8, wantSet: true, wantValue: 2},
		{name: "empty leaves two", env: "", current: 2},
		{name: "empty leaves one", env: "", current: 1},
		{name: "explicit env is preserved", env: "4", current: 8},
		{name: "explicit env at one is preserved", env: "1", current: 8},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var setCount, setValue int
			applyDefaultGOMAXPROCS(tt.env, tt.current, func(value int) int {
				setCount++
				setValue = value
				return tt.current
			})
			if tt.wantSet {
				if setCount != 1 || setValue != tt.wantValue {
					t.Fatalf("set called %d times with %d, want once with %d", setCount, setValue, tt.wantValue)
				}
			} else if setCount != 0 {
				t.Fatalf("set called %d times with %d, want no call", setCount, setValue)
			}
		})
	}
}
