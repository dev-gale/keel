package session

import (
	"sort"

	model "keel/server/internal/persistence"
)

// BuildMenuTree assembles the navigable menu tree from flat rows in any order.
// Nodes whose parent is missing from the input are dropped rather than promoted,
// so an unauthorized or hidden ancestor hides its subtree.
func BuildMenuTree(menus []model.Menu) []MenuNode {
	nodes := make(map[int64]*MenuNode, len(menus))
	for _, menu := range menus {
		nodes[menu.ID] = &MenuNode{
			ID: menu.ID, ParentID: menu.ParentID, Type: menu.Type, Code: menu.Code, Name: menu.Name,
			Path: menu.Path, Component: menu.Component, Icon: menu.Icon, Sort: menu.Sort,
		}
	}
	children := make(map[int64][]int64, len(menus))
	roots := make([]int64, 0)
	for _, menu := range menus {
		if menu.ParentID == nil {
			roots = append(roots, menu.ID)
			continue
		}
		if _, ok := nodes[*menu.ParentID]; ok && *menu.ParentID != menu.ID {
			children[*menu.ParentID] = append(children[*menu.ParentID], menu.ID)
		}
	}
	var build func(ids []int64) []MenuNode
	build = func(ids []int64) []MenuNode {
		result := make([]MenuNode, 0, len(ids))
		for _, id := range ids {
			node := nodes[id]
			node.Children = build(children[id])
			result = append(result, *node)
		}
		sort.Slice(result, func(i, j int) bool {
			if result[i].Sort == result[j].Sort {
				return result[i].ID < result[j].ID
			}
			return result[i].Sort < result[j].Sort
		})
		return result
	}
	return build(roots)
}

// ProfileFrom projects a user, its role codes and its granted menus.
func ProfileFrom(user model.User, roles []string, menus []model.Menu) Profile {
	perms := make(map[string]struct{})
	nav := make([]model.Menu, 0, len(menus))
	for _, menu := range menus {
		if menu.PermCode != "" {
			perms[menu.PermCode] = struct{}{}
		}
		if menu.Type != "button" && menu.Visible {
			nav = append(nav, menu)
		}
	}
	permissions := make([]string, 0, len(perms))
	for code := range perms {
		permissions = append(permissions, code)
	}
	sort.Strings(permissions)
	return Profile{
		User: UserView{
			ID: user.ID, Username: user.Username, Nickname: user.Nickname, Email: user.Email,
			Phone: user.Phone, Avatar: user.Avatar, OrgID: user.OrgID, Status: user.Status,
		},
		Roles: roleCodes(roles), Permissions: permissions, Menus: BuildMenuTree(nav),
	}
}
