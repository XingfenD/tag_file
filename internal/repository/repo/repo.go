// Package repo hosts the paged-read, update and LIKE-escape helpers the
// per-domain repository packages share.
package repo

import (
	"strings"

	"gorm.io/gorm"
)

// Page counts rows on countQ, then fetches one ordered page from findQ.
// limit <= 0 means unlimited: every row is read anyway, so len(rows) is the
// total and the COUNT query would be pure waste. Both queries must already
// carry the filters.
func Page[T any](countQ, findQ *gorm.DB, order string, offset, limit int) ([]T, int64, error) {
	var total int64
	findQ = findQ.Order(order)
	if limit > 0 {
		if err := countQ.Count(&total).Error; err != nil {
			return nil, 0, err
		}
		findQ = findQ.Offset(offset).Limit(limit)
	}
	var rows []T
	err := findQ.Find(&rows).Error
	if limit <= 0 {
		total = int64(len(rows))
	}
	return rows, total, err
}

// Update writes obj back: the full row when cols is empty, otherwise only the
// named columns.
func Update[T any](db *gorm.DB, obj *T, cols []string) error {
	if len(cols) == 0 {
		return db.Save(obj).Error
	}
	return db.Model(obj).Select(cols).Updates(*obj).Error
}

// EscapeLike neutralises the LIKE metacharacters in a literal string.
func EscapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
