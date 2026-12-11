package db

import (
	"gorm.io/gorm"

	"github.com/Craun718/yudao4go/contract"
)

// Paginate 执行分页查询并返回 contract.PageResult[T]。
// 当 PageParam.PageSize == contract.PageSizeNone (-1) 时不分页，查询所有记录。
func Paginate[T any](tx *gorm.DB, p contract.PageParam) (contract.PageResult[T], error) {
	p = p.WithDefaults()

	var total int64
	if err := tx.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return contract.EmptyPage[T](), err
	}
	if total == 0 {
		return contract.EmptyPage[T](), nil
	}

	q := tx.Session(&gorm.Session{})
	if p.PageSize != contract.PageSizeNone {
		q = q.Offset(p.Offset()).Limit(p.Limit())
	}

	var list []T
	if err := q.Find(&list).Error; err != nil {
		return contract.EmptyPage[T](), err
	}
	return contract.NewPageResult(list, total), nil
}
