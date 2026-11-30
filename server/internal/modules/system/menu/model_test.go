package menu

import "testing"

func TestBuildTreePreservesOrderAndSkipsCycles(t *testing.T) {
	root, orphan, cycleA, cycleB, branch := int64(1), int64(9), int64(10), int64(11), int64(3)
	menus := []Menu{
		{ID: 2, ParentID: &root}, {ID: root}, {ID: branch, ParentID: &root},
		{ID: 4, ParentID: &orphan}, {ID: 5, ParentID: &branch},
		{ID: cycleA, ParentID: &cycleB}, {ID: cycleB, ParentID: &cycleA}, {ID: 6},
	}
	tree := BuildTree(menus, nil)
	if len(tree) != 2 || tree[0].ID != 1 || tree[1].ID != 6 {
		t.Fatalf("unexpected roots: %+v", tree)
	}
	children := tree[0].Children
	if len(children) != 2 || children[0].ID != 2 || children[1].ID != 3 ||
		children[0].Children == nil || len(children[1].Children) != 1 || children[1].Children[0].ID != 5 {
		t.Fatalf("unexpected children: %+v", children)
	}
	subtree := BuildTree(menus, &cycleA)
	if len(subtree) != 1 || subtree[0].ID != cycleB || len(subtree[0].Children) != 0 {
		t.Fatalf("unexpected cyclic subtree: %+v", subtree)
	}
	if menus[1].Children != nil {
		t.Fatal("input node mutated")
	}
}

func BenchmarkBuildMenuTree(b *testing.B) {
	const size = 10_000
	menus := make([]Menu, size)
	for i := range menus {
		menus[i].ID = int64(i + 1)
		if i > 0 {
			menus[i].ParentID = &menus[(i-1)/4].ID
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		_ = BuildTree(menus, nil)
	}
}
