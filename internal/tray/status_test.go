package tray

import (
	"testing"
	"time"
)

// cachedCount is how many items the registry tracks, including hidden passive
// ones.
func cachedCount(client *Client) int {
	client.mu.Lock()
	defer client.mu.Unlock()
	return len(client.items)
}

func drainUpdates(client *Client) {
	for {
		select {
		case <-client.Updates():
		default:
			return
		}
	}
}

func TestPassiveItemsAreHiddenByDefault(t *testing.T) {
	startPrivateSessionBus(t)
	client := New(false)
	t.Cleanup(client.Close)
	waitFor(t, "watcher role", func() bool { return client.currentRole() == roleWatcher })

	item := startFakeItem(t, "org.kde.StatusNotifierItem-passive", testItemPath)
	item.setStatusSilently("Passive")
	item.register(t)

	waitFor(t, "passive item tracked", func() bool { return cachedCount(client) == 1 })
	if entries := client.Entries(1); len(entries) != 0 {
		t.Fatalf("passive item was drawn: %+v", entries)
	}
	if count := client.VisibleCount(); count != 0 {
		t.Fatalf("VisibleCount = %d, want 0 for a hidden passive item", count)
	}

	// A NewStatus transition to Active must add the icon and repaint.
	item.setStatus("Active")
	waitFor(t, "active item shown", func() bool { return len(client.Entries(1)) == 1 })
	if count := client.VisibleCount(); count != 1 {
		t.Fatalf("VisibleCount = %d, want 1 for the active item", count)
	}
	if service := client.Entries(1)[0].Target.Service; service != "org.kde.StatusNotifierItem-passive" {
		t.Fatalf("shown item = %q", service)
	}

	// A PropertiesChanged Status transition back to Passive must remove the
	// icon, leaving no entry (and therefore no hit box) behind.
	item.setStatusProperty("Passive")
	waitFor(t, "passive item hidden", func() bool { return len(client.Entries(1)) == 0 })
	if entries := client.Entries(1); len(entries) != 0 {
		t.Fatalf("stale entry after hiding: %+v", entries)
	}
	if cachedCount(client) != 1 {
		t.Fatal("hidden passive item was dropped from the registry")
	}

	// NeedsAttention stays visible.
	item.setStatusProperty("NeedsAttention")
	waitFor(t, "attention item shown", func() bool { return len(client.Entries(1)) == 1 })
}

func TestNewStatusRemovesAndRestoresTheIcon(t *testing.T) {
	startPrivateSessionBus(t)
	client := New(false)
	t.Cleanup(client.Close)
	waitFor(t, "watcher role", func() bool { return client.currentRole() == roleWatcher })

	item := startFakeItem(t, "org.kde.StatusNotifierItem-newstatus", testItemPath)
	item.register(t)
	waitFor(t, "item shown", func() bool { return len(client.Entries(1)) == 1 })
	drainUpdates(client)

	item.setStatus("Passive")
	waitFor(t, "NewStatus hides item", func() bool { return len(client.Entries(1)) == 0 })
	select {
	case <-client.Updates():
	case <-time.After(2 * time.Second):
		t.Fatal("NewStatus to Passive did not repaint")
	}

	// A hidden item's unrelated property change must not repaint the bar.
	item.setTitle("renamed while hidden")
	time.Sleep(200 * time.Millisecond)
	select {
	case <-client.Updates():
		t.Fatal("hidden passive item repainted on a title change")
	default:
	}

	item.setStatus("Active")
	waitFor(t, "NewStatus restores item", func() bool { return len(client.Entries(1)) == 1 })
}

func TestTrayShowPassiveFlagShowsPassiveItems(t *testing.T) {
	startPrivateSessionBus(t)
	client := New(true)
	t.Cleanup(client.Close)
	waitFor(t, "watcher role", func() bool { return client.currentRole() == roleWatcher })

	item := startFakeItem(t, "org.kde.StatusNotifierItem-passive-flag", testItemPath)
	item.setStatusSilently("Passive")
	item.register(t)
	waitFor(t, "passive item tracked", func() bool { return cachedCount(client) == 1 })
	waitFor(t, "passive item shown by flag", func() bool { return len(client.Entries(1)) == 1 })
	if count := client.VisibleCount(); count != 1 {
		t.Fatalf("VisibleCount = %d, want 1 with -tray-show-passive", count)
	}
}
