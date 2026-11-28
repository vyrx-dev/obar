package modules

import "testing"

func TestWorkspaceCellAt(t *testing.T) {
	tests := []struct {
		name    string
		rowLeft int32
		count   int
		x       int32
		scale   int32
		want    int
	}{
		{"before the row", 100, 3, 99, 1, -1},
		{"the one-pixel lead", 100, 3, 100, 1, -1},
		{"first cell", 100, 3, 101, 1, 0},
		{"first cell last pixel", 100, 3, 116, 1, 0},
		{"second cell", 100, 3, 117, 1, 1},
		{"last cell", 100, 3, 148, 1, 2},
		{"right edge", 100, 3, 149, 1, -1},
		{"empty row", 100, 0, 101, 1, -1},
		{"zero scale", 100, 3, 101, 0, -1},
		{"scaled lead", 100, 2, 101, 2, -1},
		{"scaled first cell", 100, 2, 102, 2, 0},
		{"scaled first cell last pixel", 100, 2, 133, 2, 0},
		{"scaled second cell", 100, 2, 134, 2, 1},
		{"scaled right edge", 100, 2, 166, 2, -1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := WorkspaceCellAt(test.rowLeft, test.count, test.x, test.scale); got != test.want {
				t.Fatalf("WorkspaceCellAt(%d, %d, %d, %d) = %d, want %d",
					test.rowLeft, test.count, test.x, test.scale, got, test.want)
			}
		})
	}
}
