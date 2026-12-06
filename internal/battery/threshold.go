package battery

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// ErrThresholdUnsupported reports hardware or software that cannot limit the
// charge level. The battery menu hides its control rather than showing a row
// that cannot work.
var ErrThresholdUnsupported = errors.New("battery charge threshold is not supported")

// ErrThresholdRange reports a requested limit outside the safe 20..100 window.
var ErrThresholdRange = errors.New("battery charge threshold must be between 20 and 100")

const (
	thresholdFileName    = "charge_control_end_threshold"
	defaultNativeBattery = "BAT0"
	minChargeThreshold   = 20
	maxChargeThreshold   = 100
)

// powerSupplyRoot is a variable so the pure sysfs helpers can be tested against
// a temporary directory. Production always uses the kernel path.
var powerSupplyRoot = "/sys/class/power_supply"

// ChargeThreshold describes the live charge-limit state. It is built only when
// the user opens or acts in the battery menu, never in a background loop.
type ChargeThreshold struct {
	Supported     bool   // true if UPower ChargeThresholdSupported or sysfs file exists
	Enabled       bool   // true if charge limiting is currently active (UPower ChargeThresholdEnabled or sysfs < 100)
	End           int    // effective end threshold 0..100 (live sysfs value when available, else UPower ChargeEndThreshold)
	UPowerEnd     int    // UPower's configured ChargeEndThreshold (e.g. 80)
	UPowerMethod  bool   // true if UPower exposes ChargeThresholdSupported (can call EnableChargeThreshold(bool))
	WritableSysfs bool   // true if /sys/class/power_supply/<native>/charge_control_end_threshold is writable by current user
	SysfsPath     string // validated /sys/class/power_supply/<native>/charge_control_end_threshold path (empty if absent)
}

// Threshold returns the live charge threshold. It reads the single sysfs integer
// on demand; the caller decides when (the battery menu is open or an action is
// running). A desktop with no battery and no UPower support reports
// Supported: false.
func (c *Client) Threshold() ChargeThreshold {
	c.mu.Lock()
	nativePath := c.nativePath
	supported := c.thresholdSupported
	enabled := c.thresholdEnabled
	end := c.chargeEndThreshold
	c.mu.Unlock()
	return buildChargeThreshold(nativePath, supported, enabled, end)
}

// buildChargeThreshold is the pure precedence rule: a live sysfs value is the
// truth for both Enabled and End; otherwise UPower's cached properties are used.
func buildChargeThreshold(nativePath string, upowerSupported, upowerEnabled bool, upowerEnd int) ChargeThreshold {
	path := thresholdSysfsPath(nativePath)
	present := sysfsFileExists(path)
	writable := sysfsWritable(path)
	live, hasLive := readSysfsThreshold(path)

	supported := upowerSupported || present
	enabled := upowerEnabled
	configuredEnd := upowerEnd
	if configuredEnd < 0 || configuredEnd > maxChargeThreshold {
		configuredEnd = 0
	}
	end := configuredEnd
	if hasLive {
		end = live
		enabled = live < maxChargeThreshold
	}
	return ChargeThreshold{
		Supported:     supported,
		Enabled:       enabled,
		End:           end,
		UPowerEnd:     configuredEnd,
		UPowerMethod:  upowerSupported,
		WritableSysfs: writable,
		SysfsPath:     path,
	}
}

// thresholdSysfsPath validates UPower's NativePath before joining it into a
// sysfs path. An empty path falls back to BAT0; anything containing a separator
// or traversal is rejected instead of being normalised into a different file.
func thresholdSysfsPath(nativePath string) string {
	name := nativePath
	if name == "" {
		name = defaultNativeBattery
	}
	if !validNativeName(name) {
		return ""
	}
	return filepath.Join(powerSupplyRoot, name, thresholdFileName)
}

// validNativeName accepts only a plain power-supply directory name.
func validNativeName(name string) bool {
	if name == "" || name == "." || name == ".." || strings.Contains(name, "..") {
		return false
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9':
		case r == '-', r == '_', r == '.':
		default:
			return false
		}
	}
	return true
}

// readSysfsThreshold reads and validates the single integer a sysfs threshold
// attribute exposes. A missing file, unparseable text or an out-of-range value
// reports false, so a caller never invents a cap.
func readSysfsThreshold(path string) (int, bool) {
	if path == "" {
		return 0, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	value, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || value < 0 || value > maxChargeThreshold {
		return 0, false
	}
	return value, true
}

// writeSysfsThreshold writes one bare integer plus newline, exactly like
// `echo 80 > charge_control_end_threshold`. O_TRUNC mirrors the shell's open
// and keeps a fake regular attribute in tests from retaining a longer previous
// value; a real sysfs attribute ignores the flag.
func writeSysfsThreshold(path string, percent int) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = file.WriteString(strconv.Itoa(percent) + "\n")
	return err
}

// sysfsFileExists reports whether path is a regular attribute file. The stat is
// also what keeps a missing Desktop battery from reporting Supported: true.
func sysfsFileExists(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// sysfsWritable uses access(2), which does not open the sysfs attribute and
// therefore has no side effect at all.
func sysfsWritable(path string) bool {
	if !sysfsFileExists(path) {
		return false
	}
	return unix.Access(path, unix.W_OK) == nil
}

// SetChargeThreshold applies one limit. A writable sysfs attribute is preferred
// because it accepts an arbitrary value; UPower's EnableChargeThreshold is the
// fallback for systems whose only supported control is UPower's on/off switch.
func (c *Client) SetChargeThreshold(percent int) error {
	if percent < minChargeThreshold || percent > maxChargeThreshold {
		return fmt.Errorf("%w: %d", ErrThresholdRange, percent)
	}

	threshold := c.Threshold()
	if threshold.WritableSysfs && threshold.SysfsPath != "" {
		if err := writeSysfsThreshold(threshold.SysfsPath, percent); err != nil {
			return fmt.Errorf("write charge threshold: %w", err)
		}
		// UPower-owned fields stay whatever its last D-Bus read reported. The
		// next Threshold() call reads the effective value straight from sysfs.
		// Keep UPower's on/off state in sync when a full charge is requested and
		// its interface exists; this is best effort.
		if percent >= maxChargeThreshold && threshold.UPowerMethod && threshold.Enabled {
			_ = c.callUPowerChargeThreshold(false)
		}
		c.notifyUpdate()
		return nil
	}

	if threshold.UPowerMethod {
		return c.setUPowerChargeThreshold(percent < maxChargeThreshold)
	}

	return ErrThresholdUnsupported
}

// SetChargeThresholdEnabled toggles UPower's charge limiter without inventing a
// percentage when the configured end threshold is unknown.
func (c *Client) SetChargeThresholdEnabled(enabled bool) error {
	if !c.Threshold().UPowerMethod {
		return ErrThresholdUnsupported
	}
	return c.setUPowerChargeThreshold(enabled)
}

// setUPowerChargeThreshold calls UPower's boolean control, then re-reads the
// properties so only D-Bus updates the cached UPower state.
func (c *Client) setUPowerChargeThreshold(enabled bool) error {
	if err := c.callUPowerChargeThreshold(enabled); err != nil {
		return err
	}
	if err := c.read(); err != nil {
		return fmt.Errorf("refresh charge threshold: %w", err)
	}
	c.notifyUpdate()
	return nil
}

// thresholdCallError labels a D-Bus failure. A polkit or authorization denial
// keeps a distinct prefix so the menu can say the action needs permission
// instead of reporting a generic write failure.
func thresholdCallError(err error) error {
	if err == nil {
		return nil
	}
	text := strings.ToLower(err.Error())
	for _, marker := range []string{"not authorized", "not permitted", "permission", "access denied", "polkit", "authentication"} {
		if strings.Contains(text, marker) {
			return fmt.Errorf("charge threshold permission denied: %w", err)
		}
	}
	return fmt.Errorf("enable charge threshold: %w", err)
}

// callUPowerChargeThreshold performs only the D-Bus toggle. It never mutates
// cached state; the caller re-reads properties when it wants the new value.
func (c *Client) callUPowerChargeThreshold(enabled bool) error {
	c.mu.Lock()
	conn := c.conn
	path := c.path
	c.mu.Unlock()
	if conn == nil || path == "" {
		return ErrThresholdUnsupported
	}
	device := conn.Object("org.freedesktop.UPower", path)
	if err := device.Call("org.freedesktop.UPower.Device.EnableChargeThreshold", 0, enabled).Err; err != nil {
		return thresholdCallError(err)
	}
	return nil
}
