package session

import (
	"sort"
	"strings"

	"keel/server/internal/config"
	model "keel/server/internal/persistence"
)

// BuildMenuTree assembles the navigable menu tree from flat rows.
func BuildMenuTree(menus []model.Menu) []MenuNode {
	nodes := make(map[int64]*MenuNode, len(menus))
	for _, menu := range menus {
		nodes[menu.ID] = &MenuNode{
			ID: menu.ID, ParentID: menu.ParentID, Type: menu.Type, Code: menu.Code, Name: menu.Name,
			Path: menu.Path, Component: menu.Component, Icon: menu.Icon, Sort: menu.Sort,
		}
	}
	roots := make([]*MenuNode, 0)
	for _, menu := range menus {
		node := nodes[menu.ID]
		if menu.ParentID == nil {
			roots = append(roots, node)
			continue
		}
		if parent, ok := nodes[*menu.ParentID]; ok {
			parent.Children = append(parent.Children, *node)
		}
	}
	sortNodes(roots)
	result := make([]MenuNode, len(roots))
	for i, node := range roots {
		result[i] = *node
	}
	return result
}

func sortNodes(nodes []*MenuNode) {
	sort.Slice(nodes, func(i, j int) bool {
		if nodes[i].Sort == nodes[j].Sort {
			return nodes[i].ID < nodes[j].ID
		}
		return nodes[i].Sort < nodes[j].Sort
	})
	for _, node := range nodes {
		sort.Slice(node.Children, func(i, j int) bool {
			if node.Children[i].Sort == node.Children[j].Sort {
				return node.Children[i].ID < node.Children[j].ID
			}
			return node.Children[i].Sort < node.Children[j].Sort
		})
		for i := range node.Children {
			sortNodes([]*MenuNode{&node.Children[i]})
		}
	}
}

// ProfileFrom projects a user, its role codes and its granted menus.
func ProfileFrom(user model.User, roles []string, menus []model.Menu, features config.Features) Profile {
	perms := make(map[string]struct{})
	nav := make([]model.Menu, 0, len(menus))
	for _, menu := range menus {
		if !features.TenantEnabled && strings.HasPrefix(menu.Code, "system_tenant") {
			continue
		}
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
		Features: map[string]any{"tenant": features.TenantEnabled},
	}
}
