package audio

import "testing"

func TestParseWpctlOutput(t *testing.T) {
	tests := []struct {
		name  string
		out   string
		want  int
		muted bool
		err   bool
	}{
		{"plain", "Volume: 0.85\n", 85, false, false},
		{"muted", "Volume: 0.85 [MUTED]\n", 85, true, false},
		{"full", "Volume: 1.00\n", 100, false, false},
		{"over amplified", "Volume: 1.50\n", 150, false, false},
		{"rounds up", "Volume: 0.856\n", 86, false, false},
		{"rounds down", "Volume: 0.854\n", 85, false, false},
		{"zero", "Volume: 0.00\n", 0, false, false},
		{"garbage", "error: no sink\n", 0, false, true},
		{"missing value", "Volume:\n", 0, false, true},
		{"not a number", "Volume: loud\n", 0, false, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			volume, muted, err := parseWpctlOutput(test.out)
			if test.err {
				if err == nil {
					t.Fatalf("expected an error, got %d/%v", volume, muted)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if volume != test.want || muted != test.muted {
				t.Fatalf("got %d/%v, want %d/%v", volume, muted, test.want, test.muted)
			}
		})
	}
}

func TestIsSinkChange(t *testing.T) {
	tests := []struct {
		line string
		want bool
	}{
		{"Event 'change' on sink #60", true},
		{"Event 'change' on server #4294967295", true},
		{"Event 'change' on sink", true},
		{"Event 'new' on sink #60", false},
		{"Event 'remove' on sink #60", false},
		{"Event 'change' on sink-input #1276", false},
		{"Event 'change' on source #60", false},
		{"Event 'change' on client #1274", false},
		{"Event 'change' on card #52", false},
		{"", false},
		{"some other output", false},
	}
	for _, test := range tests {
		if got := isSinkChange(test.line); got != test.want {
			t.Errorf("isSinkChange(%q) = %v, want %v", test.line, got, test.want)
		}
	}
}
