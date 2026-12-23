package menu

import (
	"context"
	"errors"
	"testing"
)

type fakeRepo struct {
	Repository
	nodes    map[int64]Menu
	children map[int64][]string
}

func (r fakeRepo) Find(_ context.Context, id int64) (Menu, error) {
	node, ok := r.nodes[id]
	if !ok {
		return Menu{}, errors.New("menu not found")
	}
	return node, nil
}

func (r fakeRepo) ChildTypes(_ context.Context, id int64) ([]string, error) {
	return r.children[id], nil
}

func TestCheckParentAllowsNestedDirectories(t *testing.T) {
	ctx := context.Background()
	root, level2, level3, menu := int64(1), int64(2), int64(3), int64(4)
	repo := fakeRepo{nodes: map[int64]Menu{
		root:   {ID: root, Type: TypeDirectory},
		level2: {ID: level2, ParentID: &root, Type: TypeDirectory},
		level3: {ID: level3, ParentID: &level2, Type: TypeDirectory},
		menu:   {ID: menu, ParentID: &level3, Type: TypeMenu},
	}}
	cases := []struct {
		name   string
		parent int64
		child  string
	}{
		{"directory under root directory", root, TypeDirectory},
		{"directory under second-level directory", level2, TypeDirectory},
		{"directory under third-level directory", level3, TypeDirectory},
		{"menu under third-level directory", level3, TypeMenu},
		{"button under menu", menu, TypeButton},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := checkParent(ctx, repo, 0, &tc.parent, tc.child); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestCheckParentRejectsInvalidNesting(t *testing.T) {
	ctx := context.Background()
	root, menu, button, missing := int64(1), int64(2), int64(3), int64(9)
	repo := fakeRepo{nodes: map[int64]Menu{
		root:   {ID: root, Type: TypeDirectory},
		menu:   {ID: menu, ParentID: &root, Type: TypeMenu},
		button: {ID: button, ParentID: &menu, Type: TypeButton},
	}}
	cases := []struct {
		name   string
		self   int64
		parent int64
		child  string
	}{
		{"menu under menu", 0, menu, TypeMenu},
		{"button under button", 0, button, TypeButton},
		{"menu under button", 0, button, TypeMenu},
		{"self as parent", root, root, TypeDirectory},
		{"missing parent", 0, missing, TypeDirectory},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := checkParent(ctx, repo, tc.self, &tc.parent, tc.child); err == nil {
				t.Fatal("expected rejection")
			}
		})
	}
}

func TestCheckParentRejectsNonDirectoryAncestors(t *testing.T) {
	ctx := context.Background()
	root, menu, misplaced := int64(1), int64(2), int64(3)
	repo := fakeRepo{nodes: map[int64]Menu{
		root:      {ID: root, Type: TypeDirectory},
		menu:      {ID: menu, ParentID: &root, Type: TypeMenu},
		misplaced: {ID: misplaced, ParentID: &menu, Type: TypeDirectory},
	}}
	if err := checkParent(ctx, repo, 0, &misplaced, TypeMenu); err == nil {
		t.Fatal("a directory nested under a menu must not accept children")
	}
}

func TestCheckParentRejectsCycles(t *testing.T) {
	ctx := context.Background()
	a, b := int64(2), int64(3)
	repo := fakeRepo{nodes: map[int64]Menu{
		a: {ID: a, ParentID: &b, Type: TypeDirectory},
		b: {ID: b, ParentID: &a, Type: TypeDirectory},
	}}
	if err := checkParent(ctx, repo, a, &b, TypeDirectory); err == nil {
		t.Fatal("cycle must be rejected")
	}
}

func TestCheckChildrenGuardsTypeChanges(t *testing.T) {
	ctx := context.Background()
	repo := fakeRepo{children: map[int64][]string{
		1: {TypeMenu},
		2: {TypeButton},
	}}
	if err := checkChildren(ctx, repo, 1, TypeDirectory); err != nil {
		t.Fatalf("directory may contain a menu: %v", err)
	}
	if err := checkChildren(ctx, repo, 1, TypeMenu); err == nil {
		t.Fatal("menu must not contain a menu")
	}
	if err := checkChildren(ctx, repo, 2, TypeMenu); err != nil {
		t.Fatalf("menu may contain a button: %v", err)
	}
	if err := checkChildren(ctx, repo, 2, TypeButton); err == nil {
		t.Fatal("button must not contain children")
	}
	if err := checkChildren(ctx, repo, 3, TypeButton); err != nil {
		t.Fatalf("leaf type changes must be allowed: %v", err)
	}
}
