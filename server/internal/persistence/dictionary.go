package persistence

type DictType struct {
	SoftAuditBase
	Code   string `json:"code"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

func (DictType) TableName() string { return "sys_dict_types" }

type DictItem struct {
	SoftAuditBase
	DictTypeID int64  `json:"dict_type_id"`
	Label      string `json:"label"`
	Value      string `json:"value"`
	Color      string `json:"color"`
	Sort       int    `json:"sort"`
	Status     string `json:"status"`
}

func (DictItem) TableName() string { return "sys_dict_items" }
