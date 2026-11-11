package tray

import (
	"hash/fnv"
	"image"
	"strconv"
	"strings"

	"github.com/godbus/dbus/v5"
)

const (
	watcherName      = "org.kde.StatusNotifierWatcher"
	watcherInterface = "org.kde.StatusNotifierWatcher"
	itemInterface    = "org.kde.StatusNotifierItem"
	itemFallback     = "org.freedesktop.StatusNotifierItem"
	propertiesIface  = "org.freedesktop.DBus.Properties"
	defaultItemPath  = dbus.ObjectPath("/StatusNotifierItem")
)

// Pixmap is one ARGB32 image an item sends inline. Data is A, R, G, B per
// pixel, straight alpha, as the StatusNotifierItem spec requires.
type Pixmap struct {
	Width  int32
	Height int32
	Data   []byte
}

// item is one registered StatusNotifierItem plus the properties the bar draws
// or forwards. Fields are replaced, never mutated, so a snapshot may share the
// slices with the live item.
type item struct {
	key      string
	service  string
	path     dbus.ObjectPath
	owner    string
	id       string
	title    string
	status   string
	menuPath dbus.ObjectPath

	iconName      string
	iconThemePath string
	iconPixmap    []Pixmap

	attentionIconName   string
	attentionIconPixmap []Pixmap

	itemIsMenu bool
	iconKey    string
}

// Target identifies one icon for a click. The bar keeps a copy per drawn icon,
// so a click still reaches the item that was under the pointer even if the
// registry changed between draw and press.
type Target struct {
	Service    string
	Path       dbus.ObjectPath
	Owner      string
	ItemIsMenu bool
	Menu       dbus.ObjectPath
}

// Hit is one drawn icon's physical pixel box and click target.
type Hit struct {
	Left, Right int32
	Target      Target
}

// Entry is one icon ready to draw. Icon is nil when the item has no usable
// image and the bar should draw the placeholder.
type Entry struct {
	ID          string
	Title       string
	Status      string
	Icon        *image.NRGBA
	Placeholder bool
	Target      Target
}

// splitRegistration turns a watcher registration string into the service and
// object path. sender is only needed for the "/object/path" form, which can
// only come from our own watcher's RegisterStatusNotifierItem call.
func splitRegistration(registration, sender string) (service string, path dbus.ObjectPath, ok bool) {
	registration = strings.TrimSpace(registration)
	if registration == "" {
		return "", "", false
	}
	if strings.HasPrefix(registration, "/") {
		if sender == "" {
			return "", "", false
		}
		return sender, dbus.ObjectPath(registration), true
	}
	if slash := strings.IndexByte(registration, '/'); slash >= 0 {
		service = registration[:slash]
		path = dbus.ObjectPath(registration[slash:])
	} else {
		service = registration
		path = defaultItemPath
	}
	if service == "" || !path.IsValid() {
		return "", "", false
	}
	return service, path, true
}

// normalizeRegistration matches the watcher's list form: service followed by
// the object path.
func normalizeRegistration(registration, sender string) string {
	service, path, ok := splitRegistration(registration, sender)
	if !ok {
		return ""
	}
	return service + string(path)
}

func itemFromProperties(key, service, owner string, path dbus.ObjectPath, properties map[string]dbus.Variant) *item {
	it := &item{
		key:                 key,
		service:             service,
		path:                path,
		owner:               owner,
		id:                  stringProperty(properties, "Id"),
		title:               stringProperty(properties, "Title"),
		status:              stringProperty(properties, "Status"),
		menuPath:            objectPathProperty(properties, "Menu"),
		iconName:            stringProperty(properties, "IconName"),
		iconThemePath:       stringProperty(properties, "IconThemePath"),
		iconPixmap:          pixmapsProperty(properties, "IconPixmap"),
		attentionIconName:   stringProperty(properties, "AttentionIconName"),
		attentionIconPixmap: pixmapsProperty(properties, "AttentionIconPixmap"),
		itemIsMenu:          boolProperty(properties, "ItemIsMenu"),
	}
	it.iconKey = it.computeIconKey()
	return it
}

// chosenIcon applies the attention icon only while the item asks for attention;
// otherwise the normal icon fields are used.
func (it *item) chosenIcon() ([]Pixmap, string, string) {
	if it.status == "NeedsAttention" {
		if len(it.attentionIconPixmap) > 0 || it.attentionIconName != "" {
			return it.attentionIconPixmap, it.attentionIconName, it.iconThemePath
		}
	}
	return it.iconPixmap, it.iconName, it.iconThemePath
}

func (it *item) computeIconKey() string {
	pixmaps, name, themePath := it.chosenIcon()
	hash := fnv.New64a()
	hash.Write([]byte(name))
	hash.Write([]byte{0})
	hash.Write([]byte(themePath))
	for _, pixmap := range pixmaps {
		hash.Write([]byte{0})
		hash.Write([]byte(strconv.Itoa(int(pixmap.Width))))
		hash.Write([]byte{'x'})
		hash.Write([]byte(strconv.Itoa(int(pixmap.Height))))
		hash.Write([]byte{':'})
		hash.Write(pixmap.Data)
	}
	return strconv.FormatUint(hash.Sum64(), 16)
}

func stringProperty(properties map[string]dbus.Variant, key string) string {
	value, ok := properties[key]
	if !ok {
		return ""
	}
	text, _ := value.Value().(string)
	return text
}

func boolProperty(properties map[string]dbus.Variant, key string) bool {
	value, ok := properties[key]
	if !ok {
		return false
	}
	flag, _ := value.Value().(bool)
	return flag
}

func objectPathProperty(properties map[string]dbus.Variant, key string) dbus.ObjectPath {
	value, ok := properties[key]
	if !ok {
		return ""
	}
	switch object := value.Value().(type) {
	case dbus.ObjectPath:
		return object
	case string:
		return dbus.ObjectPath(object)
	default:
		return ""
	}
}

// pixmapsProperty decodes a(iiay) whether godbus hands it back as a decoded
// struct slice or as the generic []interface{} form.
func pixmapsProperty(properties map[string]dbus.Variant, key string) []Pixmap {
	value, ok := properties[key]
	if !ok {
		return nil
	}
	var pixmaps []Pixmap
	if err := dbus.Store([]any{value.Value()}, &pixmaps); err == nil {
		return pixmaps
	}
	rows, ok := value.Value().([][]any)
	if !ok {
		return nil
	}
	for _, row := range rows {
		if len(row) != 3 {
			continue
		}
		width, _ := row[0].(int32)
		height, _ := row[1].(int32)
		data, _ := row[2].([]byte)
		pixmaps = append(pixmaps, Pixmap{Width: width, Height: height, Data: data})
	}
	return pixmaps
}

func (it *item) target() Target {
	return Target{
		Service:    it.service,
		Path:       it.path,
		Owner:      it.owner,
		ItemIsMenu: it.itemIsMenu,
		Menu:       it.menuPath,
	}
}
