package model

import (
	"strconv"
	"strings"
)

// RouteTokenScope is a non-sensitive API key projection used by the routing
// admin UI. The key value is intentionally never selected or returned.
type RouteTokenScope struct {
	Id       int    `json:"id"`
	UserId   int    `json:"user_id"`
	Name     string `json:"name"`
	Group    string `json:"group" gorm:"column:group"`
	Username string `json:"username"`
}

func SearchRouteTokenScopes(keyword string, limit int) ([]RouteTokenScope, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	query := DB.Table("tokens").
		Select("tokens.*, COALESCE(users.username, '') AS username").
		Joins("LEFT JOIN users ON users.id = tokens.user_id").
		Where("tokens.deleted_at IS NULL")

	keyword = strings.TrimSpace(keyword)
	if keyword != "" {
		like := "%" + keyword + "%"
		if id, err := strconv.Atoi(keyword); err == nil {
			query = query.Where("tokens.id = ? OR tokens.name LIKE ? OR users.username LIKE ?", id, like, like)
		} else {
			query = query.Where("tokens.name LIKE ? OR users.username LIKE ?", like, like)
		}
	}

	rows := make([]RouteTokenScope, 0, limit)
	if err := query.Order("tokens.id DESC").Limit(limit).Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}
