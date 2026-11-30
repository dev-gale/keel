package menu

import "time"

// Menu is one node of the tenant navigation tree.
type Menu struct {
	ID        int64
	TenantID  int64
	ParentID  *int64
	Type      string
	Code      string
	Name      string
	Path      string
	Component string
	PermCode  string
	Icon      string
	Sort      int
	Visible   bool
	Status    string
	APIIDs    []int64
	Children  []Menu
	CreatedBy int64
	UpdatedBy int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

// BuildTree folds a flat, already ordered listing into a forest.
func BuildTree(menus []Menu, parentID *int64) []Menu {
	children := make(map[int64][]int)
	var roots []int
	for i, node := range menus {
		if node.ParentID == nil {
			roots = append(roots, i)
		} else {
			children[*node.ParentID] = append(children[*node.ParentID], i)
		}
	}
	ancestors := make(map[int64]bool)
	var build func([]int) []Menu
	build = func(indices []int) []Menu {
		result := make([]Menu, 0, len(indices))
		for _, i := range indices {
			node := menus[i]
			if ancestors[node.ID] {
				continue
			}
			ancestors[node.ID] = true
			node.Children = build(children[node.ID])
			delete(ancestors, node.ID)
			result = append(result, node)
		}
		return result
	}
	if parentID != nil {
		ancestors[*parentID] = true
		return build(children[*parentID])
	}
	return build(roots)
}
