package options

import (
	"strconv"
	"strings"

	"github.com/lib/pq"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"keel/server/internal/shared/apperror"
	"keel/server/internal/shared/validate"
)

const Limit = 50

type Query struct {
	Keyword string
	CSV     string
	ids     []int64
}

func (q *Query) Validate() error {
	q.Keyword = strings.TrimSpace(q.Keyword)
	q.ids = nil
	if strings.IndexByte(q.Keyword, 0) >= 0 {
		return apperror.Invalid("invalid keyword")
	}
	if strings.TrimSpace(q.CSV) == "" {
		return nil
	}
	seen := make(map[int64]struct{})
	for part := range strings.SplitSeq(q.CSV, ",") {
		id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64)
		if err != nil || id < 1 {
			return apperror.Invalid("ids must be comma-separated positive integers")
		}
		if _, ok := seen[id]; !ok {
			q.ids = append(q.ids, id)
			seen[id] = struct{}{}
		}
	}
	return nil
}

type View struct {
	ID     int64  `json:"id"`
	Label  string `json:"label"`
	Status string `json:"status"`
}

var escapeLike = strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`)

const selectedID = "id = ANY(?::bigint[])"

// List takes a GORM model query and fixed search and sort columns from the caller.
func List(db *gorm.DB, tenantID int64, q Query, searchColumns []string, order string) ([]View, error) {
	db = db.Select("id, name AS label, status").Where("tenant_id = ?", tenantID)
	ids := pq.Int64Array(q.ids)
	if q.Keyword == "" && len(q.ids) > 0 {
		db = db.Where(selectedID, ids)
	} else {
		filter := "status = ?"
		args := []any{validate.StatusEnabled}
		if q.Keyword != "" {
			pattern := "%" + escapeLike.Replace(q.Keyword) + "%"
			matches := make([]string, 0, len(searchColumns))
			for _, column := range searchColumns {
				matches = append(matches, column+" ILIKE ?")
				args = append(args, pattern)
			}
			filter += " AND (" + strings.Join(matches, " OR ") + ")"
		}
		if len(q.ids) > 0 {
			filter = selectedID + " OR (" + filter + ")"
			args = append([]any{ids}, args...)
			db = db.Order(clause.OrderBy{Expression: clause.Expr{
				SQL: "CASE WHEN " + selectedID + " THEN 0 ELSE 1 END, " + order, Vars: []any{ids},
			}})
		}
		db = db.Where(filter, args...)
	}
	if len(q.ids) == 0 || q.Keyword == "" {
		db = db.Order(order)
	}
	items := make([]View, 0, Limit)
	err := db.Limit(Limit).Find(&items).Error
	return items, err
}
