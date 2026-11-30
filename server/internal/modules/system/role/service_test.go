package role

import (
	"context"
	"slices"
	"testing"
)

type menuParentsRepo struct {
	Repository
	parents map[int64]*int64
}

func (r menuParentsRepo) MenuParents(context.Context, int64) (map[int64]*int64, error) {
	return r.parents, nil
}

func TestCompleteMenuIDs(t *testing.T) {
	directory, menu, cycle := int64(1), int64(2), int64(9)
	svc := Service{repo: menuParentsRepo{parents: map[int64]*int64{
		1: nil,
		2: &directory,
		3: &menu,
		4: &directory,
		9: &cycle,
	}}}
	for _, tc := range []struct {
		name string
		ids  []int64
		want []int64
	}{
		{name: "empty"},
		{name: "parent only", ids: []int64{1}, want: []int64{1}},
		{name: "ancestor chain and duplicates", ids: []int64{3, 1, 3}, want: []int64{3, 2, 1}},
		{name: "shared ancestor", ids: []int64{3, 4}, want: []int64{3, 2, 1, 4}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := svc.completeMenuIDs(t.Context(), 1, tc.ids)
			if err != nil || !slices.Equal(got, tc.want) {
				t.Fatalf("completeMenuIDs(%v) = %v, %v, want %v", tc.ids, got, err, tc.want)
			}
		})
	}
	for _, id := range []int64{0, 9, 100} {
		if _, err := svc.completeMenuIDs(t.Context(), 1, []int64{id}); err == nil {
			t.Errorf("completeMenuIDs accepted invalid menu %d", id)
		}
	}
}
