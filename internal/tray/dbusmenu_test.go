package tray

import (
	"fmt"
	"testing"

	"github.com/godbus/dbus/v5"
)

func layoutNode(id int32, properties map[string]dbus.Variant, children ...dbus.Variant) []any {
	if properties == nil {
		properties = map[string]dbus.Variant{}
	}
	return []any{id, properties, children}
}

func layoutChild(id int32, properties map[string]dbus.Variant, children ...dbus.Variant) dbus.Variant {
	return dbus.MakeVariant(layoutNode(id, properties, children...))
}

func labelProperty(label string) map[string]dbus.Variant {
	return map[string]dbus.Variant{"label": dbus.MakeVariant(label)}
}

func TestDecodeMenuLayoutFiltersAndDefaults(t *testing.T) {
	hiddenChild := layoutChild(40, map[string]dbus.Variant{
		"label":   dbus.MakeVariant("ghost"),
		"visible": dbus.MakeVariant(false),
	}, layoutChild(41, labelProperty("inner ghost")))
	check := layoutChild(17, map[string]dbus.Variant{
		"label":        dbus.MakeVariant("_Battery"),
		"toggle-type":  dbus.MakeVariant("checkmark"),
		"toggle-state": dbus.MakeVariant(int32(1)),
	})
	separator := layoutChild(18, map[string]dbus.Variant{"type": dbus.MakeVariant("separator")})
	radio := layoutChild(19, map[string]dbus.Variant{
		"label":        dbus.MakeVariant("LTE"),
		"toggle-type":  dbus.MakeVariant("radio"),
		"toggle-state": dbus.MakeVariant(int32(0)),
		"enabled":      dbus.MakeVariant(false),
	})
	submenu := layoutChild(16, map[string]dbus.Variant{
		"label":            dbus.MakeVariant("CMF_"),
		"children-display": dbus.MakeVariant("submenu"),
	}, check, separator, radio, hiddenChild)
	open := layoutChild(15, labelProperty("_Open app"))
	value := layoutNode(0, nil, open, submenu)

	tree, err := decodeMenuLayout(value)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	session := &MenuSession{tree: tree}

	items := session.Items(tree.root)
	if len(items) != 2 {
		t.Fatalf("root items = %+v", items)
	}
	if items[0].Label != "Open app" || items[0].ID != 15 {
		t.Fatalf("open row = %+v", items[0])
	}
	if items[1].Label != "CMF" || !items[1].Submenu || !items[1].Enabled {
		t.Fatalf("submenu row = %+v", items[1])
	}

	children := session.Items(16)
	if len(children) != 3 {
		t.Fatalf("submenu items = %+v (hidden subtree must be omitted)", children)
	}
	if children[0].ToggleType != "checkmark" || children[0].ToggleState != 1 || children[0].Label != "Battery" {
		t.Fatalf("check row = %+v", children[0])
	}
	if !children[1].Separator {
		t.Fatalf("separator row = %+v", children[1])
	}
	if children[2].ToggleType != "radio" || children[2].ToggleState != 0 || children[2].Enabled {
		t.Fatalf("radio row = %+v", children[2])
	}

	// Properties the provider never sent keep their native defaults.
	if !children[2].Visible {
		t.Fatalf("missing visible must default to true: %+v", children[2])
	}
}

func TestStripMnemonic(t *testing.T) {
	cases := map[string]string{
		"_Open app": "Open app",
		"CMF_":      "CMF",
		"a__b":      "a_b",
		"__":        "_",
		"plain":     "plain",
		"":          "",
		"_":         "",
	}
	for input, want := range cases {
		if got := stripMnemonic(input); got != want {
			t.Errorf("stripMnemonic(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestDecodeMenuLayoutCapsRowsAndDepth(t *testing.T) {
	wide := make([]dbus.Variant, 0, dbusMenuMaxRows+50)
	for index := int32(1); index <= dbusMenuMaxRows+50; index++ {
		wide = append(wide, layoutChild(index, labelProperty(fmt.Sprintf("row %d", index))))
	}
	tree, err := decodeMenuLayout(layoutNode(0, nil, wide...))
	if err != nil {
		t.Fatalf("decode wide: %v", err)
	}
	if len(tree.nodes) > dbusMenuMaxRows {
		t.Fatalf("decoded %d nodes, cap is %d", len(tree.nodes), dbusMenuMaxRows)
	}
	if got := len(tree.nodes[0].children); got > dbusMenuMaxRows {
		t.Fatalf("root kept %d children, cap is %d", got, dbusMenuMaxRows)
	}

	child := layoutChild(1000, labelProperty("deep"))
	for index := 0; index < dbusMenuMaxDepth+4; index++ {
		child = layoutChild(int32(1000+index), labelProperty("deep"), child)
	}
	tree, err = decodeMenuLayout(layoutNode(0, nil, child))
	if err != nil {
		t.Fatalf("decode deep: %v", err)
	}
	if depth := menuTreeDepth(tree, tree.root); depth > dbusMenuMaxDepth+1 {
		t.Fatalf("tree depth %d exceeds cap %d", depth, dbusMenuMaxDepth)
	}
}

func menuTreeDepth(tree *menuTree, id int32) int {
	node := tree.nodes[id]
	if node == nil || len(node.children) == 0 {
		return 1
	}
	deepest := 0
	for _, child := range node.children {
		if depth := menuTreeDepth(tree, child); depth > deepest {
			deepest = depth
		}
	}
	return deepest + 1
}

func TestReplaceChildrenDropsOldDescendants(t *testing.T) {
	oldChild := layoutChild(20, labelProperty("old"), layoutChild(21, labelProperty("old grandchild")))
	tree, err := decodeMenuLayout(layoutNode(0, nil, layoutChild(10, labelProperty("parent"), oldChild)))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	subtree, err := decodeMenuLayout(layoutNode(10, labelProperty("parent"), layoutChild(30, labelProperty("new"))))
	if err != nil {
		t.Fatalf("decode subtree: %v", err)
	}
	if !tree.replaceChildren(10, subtree) {
		t.Fatal("replaceChildren refused a known parent")
	}
	if _, ok := tree.nodes[20]; ok {
		t.Fatal("old child survived the replacement")
	}
	if _, ok := tree.nodes[21]; ok {
		t.Fatal("old grandchild survived the replacement")
	}
	session := &MenuSession{tree: tree}
	items := session.Items(10)
	if len(items) != 1 || items[0].Label != "new" {
		t.Fatalf("children after replacement = %+v", items)
	}
}
