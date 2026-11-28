package wallpaper

import (
	"errors"
	"fmt"
	"log"
	"os/exec"
	"sync"
	"sync/atomic"
)

// Manager owns the swaybg children obar started. It never touches a swaybg
// process from an earlier run: only the children in its map are killed.
type Manager struct {
	mu       sync.Mutex
	children map[string]*child
	closing  bool
}

type child struct {
	cmd      *exec.Cmd
	done     chan struct{}
	stopping atomic.Bool
}

// NewManager returns a manager with no children.
func NewManager() *Manager {
	return &Manager{children: make(map[string]*child)}
}

// Apply replaces the swaybg child for output with one showing path.
func (m *Manager) Apply(output, path string) error {
	binary, err := exec.LookPath("swaybg")
	if err != nil {
		return fmt.Errorf("wallpaper: swaybg: %w", err)
	}
	m.stop(output)

	cmd := exec.Command(binary, "-o", output, "-i", path, "-m", "fill")
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("wallpaper: start swaybg for %s: %w", output, err)
	}
	current := &child{cmd: cmd, done: make(chan struct{})}

	m.mu.Lock()
	if m.closing {
		m.mu.Unlock()
		current.stopping.Store(true)
		cmd.Process.Kill()
		cmd.Wait()
		return errors.New("wallpaper: manager closed")
	}
	previous := m.children[output]
	m.children[output] = current
	m.mu.Unlock()
	if previous != nil {
		previous.stop()
	}

	go func() {
		err := cmd.Wait()
		close(current.done)
		if err != nil && !current.stopping.Load() {
			log.Printf("wallpaper: swaybg for %s exited: %v", output, err)
		}
	}()
	return nil
}

// Close kills every child obar started.
func (m *Manager) Close() {
	m.mu.Lock()
	m.closing = true
	children := m.children
	m.children = make(map[string]*child)
	m.mu.Unlock()
	for _, current := range children {
		current.stop()
	}
}

func (m *Manager) stop(output string) {
	m.mu.Lock()
	current := m.children[output]
	delete(m.children, output)
	m.mu.Unlock()
	if current != nil {
		current.stop()
	}
}

func (c *child) stop() {
	c.stopping.Store(true)
	if c.cmd.Process != nil {
		c.cmd.Process.Kill()
	}
	<-c.done
}
