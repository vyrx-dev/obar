package tray

import (
	"testing"

	"github.com/godbus/dbus/v5"
)

func TestSplitRegistration(t *testing.T) {
	tests := []struct {
		name         string
		registration string
		sender       string
		service      string
		path         dbus.ObjectPath
		ok           bool
	}{
		{"service only", "org.kde.StatusNotifierItem-1", "", "org.kde.StatusNotifierItem-1", "/StatusNotifierItem", true},
		{"service and path", ":1.35/StatusNotifierItem", "", ":1.35", "/StatusNotifierItem", true},
		{"path uses sender", "/MenuBar", ":1.35", ":1.35", "/MenuBar", true},
		{"path without sender", "/MenuBar", "", "", "", false},
		{"empty", "", "", "", "", false},
		{"empty service", "/", "", "", "", false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service, path, ok := splitRegistration(test.registration, test.sender)
			if service != test.service || path != test.path || ok != test.ok {
				t.Fatalf("splitRegistration(%q, %q) = (%q, %q, %v), want (%q, %q, %v)",
					test.registration, test.sender, service, path, ok, test.service, test.path, test.ok)
			}
		})
	}
}

func TestNormalizeRegistration(t *testing.T) {
	if got := normalizeRegistration(":1.35", ""); got != ":1.35/StatusNotifierItem" {
		t.Fatalf("bare service normalized to %q", got)
	}
	if got := normalizeRegistration("/MenuBar", ":1.35"); got != ":1.35/MenuBar" {
		t.Fatalf("path form normalized to %q", got)
	}
	if got := normalizeRegistration("/MenuBar", ""); got != "" {
		t.Fatalf("path without sender normalized to %q", got)
	}
}

func TestPixmapsProperty(t *testing.T) {
	want := []Pixmap{{Width: 2, Height: 2, Data: []byte{255, 1, 2, 3, 128, 4, 5, 6, 0, 7, 8, 9, 10, 11, 12, 13}}}
	properties := map[string]dbus.Variant{"IconPixmap": dbus.MakeVariant(want)}
	got := pixmapsProperty(properties, "IconPixmap")
	if len(got) != 1 {
		t.Fatalf("got %d pixmaps, want 1", len(got))
	}
	if got[0].Width != 2 || got[0].Height != 2 || len(got[0].Data) != 16 || got[0].Data[0] != 255 {
		t.Fatalf("pixmap round trip = %+v", got[0])
	}
}

func TestItemIconKeyTracksIconFieldsOnly(t *testing.T) {
	base := map[string]dbus.Variant{
		"Id":     dbus.MakeVariant("test"),
		"Title":  dbus.MakeVariant("first"),
		"Status": dbus.MakeVariant("Active"),
	}
	first := itemFromProperties("a/b", "a", "a", "/b", base)

	renamed := map[string]dbus.Variant{
		"Id":     dbus.MakeVariant("test"),
		"Title":  dbus.MakeVariant("second"),
		"Status": dbus.MakeVariant("Active"),
	}
	if other := itemFromProperties("a/b", "a", "a", "/b", renamed); other.iconKey != first.iconKey {
		t.Fatalf("title changed the icon key: %q != %q", other.iconKey, first.iconKey)
	}

	withIcon := map[string]dbus.Variant{
		"Id":       dbus.MakeVariant("test"),
		"Title":    dbus.MakeVariant("first"),
		"IconName": dbus.MakeVariant("some-icon"),
	}
	if other := itemFromProperties("a/b", "a", "a", "/b", withIcon); other.iconKey == first.iconKey {
		t.Fatal("icon name did not change the icon key")
	}
}
