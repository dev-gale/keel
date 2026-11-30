package persistence

type Menu struct {
	SoftAuditBase
	ParentID  *int64  `json:"parent_id"`
	Type      string  `json:"type"`
	Code      string  `json:"code"`
	Name      string  `json:"name"`
	Path      string  `json:"path"`
	Component string  `json:"component"`
	PermCode  string  `json:"perm_code"`
	Icon      string  `json:"icon"`
	Sort      int     `json:"sort"`
	Visible   bool    `json:"visible"`
	Status    string  `json:"status"`
	APIIDs    []int64 `gorm:"-" json:"api_ids"`
	Children  []Menu  `gorm:"-" json:"children,omitempty"`
}

func (Menu) TableName() string { return "sys_menus" }
