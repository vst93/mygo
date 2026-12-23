package ui

import (
	"reflect"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// TestSameAccessNodeFields: a node differing from another in any one
// field is not the same: a field added to AccessNode must be compared, or
// a change of only it would never reach assistive technology.
func TestSameAccessNodeFields(t *testing.T) {
	typ := reflect.TypeFor[platform.AccessNode]()
	for i := range typ.NumField() {
		f := typ.Field(i)
		var a, b platform.AccessNode
		v := reflect.ValueOf(&b).Elem().Field(i)
		switch v.Kind() {
		case reflect.Slice:
			v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		case reflect.Interface:
			v.Set(reflect.ValueOf(&someWebView{}))
		case reflect.Struct:
			v.Field(0).Set(reflect.ValueOf(1.0).Convert(v.Field(0).Type()))
		case reflect.String:
			v.SetString("x")
		case reflect.Float32, reflect.Float64:
			v.SetFloat(1)
		case reflect.Bool:
			v.SetBool(true)
		default:
			v.Set(reflect.ValueOf(1).Convert(v.Type()))
		}
		if sameAccessNode(&a, &b) {
			t.Errorf("nodes differing in %s are the same", f.Name)
		}
	}
}

// TestAccessTreeRetained: frames that change nothing assistive technology
// reads, as a caret blinking or typing into a field none of whose own
// nodes changed, tell the platform no tree and make none in new memory,
// and a change tells the tree with it.
func TestAccessTreeRetained(t *testing.T) {
	query := NewSignal("")
	color := NewSignal(style.RGB(0, 0, 0))
	tt := NewTester(func() {
		Column().Children(func() {
			TextInput(query).Placeholder("Search")
			Text("Hello").Style(style.TextColor(func() style.Color { return color.Get() }))
			for range 50 {
				Button("Go")
			}
		})
	}, 400, 2000)
	tt.UseScreenReader()
	tt.Frame()
	told := tt.h.access
	if told == nil || len(told.Nodes) < 50 {
		t.Fatalf("told %v", told)
	}
	// A color changing paints, and tells nothing.
	color.Set(style.RGB(255, 0, 0))
	tt.Frame()
	if tt.h.access != told {
		t.Error("a color changing told the tree")
	}
	// Typing changes the field's value: told, in the memory of a tree
	// told before the last.
	tt.Focus("Search")
	trees := map[*platform.AccessTree]bool{told: true}
	for _, want := range []string{"a", "ab", "abc"} {
		tt.Type(want[len(want)-1:])
		trees[tt.h.access] = true
		if v := field(tt.h.access, "Search"); v != want {
			t.Errorf("the field's value told is %q, want %q", v, want)
		}
	}
	if len(trees) > 2 {
		t.Errorf("trees were made in %d memories, want 2", len(trees))
	}
	allocs := testing.AllocsPerRun(20, func() {
		tt.Type("c")
		tt.Key(0, KeyBackspace)
	})
	if allocs > 60 {
		t.Errorf("typing with a screen reader allocates %v times a key pair", allocs)
	}
}

// someWebView is a web view to tell apart from none.
type someWebView struct{ platform.WebView }

func field(t *platform.AccessTree, placeholder string) string {
	for _, n := range t.Nodes {
		if n.Role == platform.RoleTextField && n.Placeholder == placeholder {
			return n.Value
		}
	}
	return "<none>"
}

// TestAccessMatchStableAcrossRebuilds: a view rebuilt every frame makes new
// nodes, whose IDs change; the Match of each element stays the same, so the
// platform reuses its accessible objects (a tab list is not realized anew
// every frame, as GTK logs criticals for each one).
func TestAccessMatchStableAcrossRebuilds(t *testing.T) {
	EnableRebuildCompat()
	defer func() { rebuildCompat = false }()
	tick := NewSignal(0)
	tt := NewTester(func() {
		Dynamic(func() {
			tick.Get()
			Column().Children(func() {
				Row().Role(RoleTabList).Label("Tabs").Children(func() {
					Button("A").Key("a")
					Button("B").Key("b")
				})
				Button("Go").Key("go")
			})
		})
	}, 300, 200)
	tt.UseScreenReader()
	tt.Frame()
	find := func(tree *platform.AccessTree, role platform.AccessRole, label string) platform.AccessNode {
		t.Helper()
		for _, n := range tree.Nodes {
			if n.Role == role && n.Label == label {
				return n
			}
		}
		t.Fatalf("no node %v %q", role, label)
		return platform.AccessNode{}
	}
	a := tt.accessTree()
	tabs1 := find(a, RoleTabList, "Tabs")
	go1 := find(a, RoleButton, "Go")
	tick.Update(func(v int) int { return v + 1 })
	tt.Frame()
	b := tt.accessTree()
	tabs2 := find(b, RoleTabList, "Tabs")
	go2 := find(b, RoleButton, "Go")
	if tabs1.ID == tabs2.ID {
		t.Fatal("the rebuilt view reused node IDs: test premise does not hold")
	}
	if tabs1.Match == 0 || tabs1.Match != tabs2.Match {
		t.Errorf("tab list Match changed across rebuilds: %d -> %d", tabs1.Match, tabs2.Match)
	}
	if go1.Match == 0 || go1.Match != go2.Match {
		t.Errorf("button Match changed across rebuilds: %d -> %d", go1.Match, go2.Match)
	}
}
