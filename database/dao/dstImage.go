package dao

import (
	"strings"

	"dst-management-platform-api/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type DstImageDAO struct {
	BaseDAO[models.DstImage]
}

func NewDstImageDAO(db *gorm.DB) *DstImageDAO {
	return &DstImageDAO{
		BaseDAO: *NewBaseDAO[models.DstImage](db),
	}
}

func (d *DstImageDAO) Categories() ([]string, error) {
	var categories []string
	err := d.db.Model(&models.DstImage{}).Distinct("category").Pluck("category", &categories).Error

	return categories, err
}

func (d *DstImageDAO) List(category string, page, pageSize int) (*PaginatedResult[models.DstImage], error) {
	images, err := d.Query(page, pageSize, "category = ?", category)

	return images, err
}

// escapeLikeKeyword 转义 LIKE 通配符，避免用户输入的 %、_ 被当成通配符
func escapeLikeKeyword(keyword string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

	return replacer.Replace(keyword)
}

// Search 按 prefab / 中文名 / 英文名搜索物品与实体，多个关键词需同时命中
func (d *DstImageDAO) Search(keyword string, page, pageSize int) (*PaginatedResult[models.DstImage], error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 10
	}
	if pageSize > 200 {
		pageSize = 200
	}

	result := &PaginatedResult[models.DstImage]{
		Data:     []models.DstImage{},
		Page:     page,
		PageSize: pageSize,
	}

	tokens := strings.Fields(strings.ToLower(strings.TrimSpace(keyword)))
	if len(tokens) == 0 {
		return result, nil
	}

	conditions := make([]string, 0, len(tokens))
	args := make([]any, 0, len(tokens)*3)
	for _, token := range tokens {
		pattern := "%" + escapeLikeKeyword(token) + "%"
		conditions = append(conditions, "(LOWER(prefab) LIKE ? ESCAPE '\\' OR LOWER(name_zh) LIKE ? ESCAPE '\\' OR LOWER(name_en) LIKE ? ESCAPE '\\')")
		args = append(args, pattern, pattern, pattern)
	}
	where := strings.Join(conditions, " AND ")

	// 同一个 prefab 可能出现在多个分类的物品清单里，搜索时只保留 id 最小的一条
	dedup := d.db.Model(&models.DstImage{}).
		Select("MIN(id)").
		Where(where, args...).
		Group("prefab")
	base := d.db.Model(&models.DstImage{}).Where("id IN (?)", dedup)

	if err := base.Count(&result.TotalCount).Error; err != nil {
		return nil, err
	}

	// 完全匹配 > prefab 前缀 > 名称前缀 > prefab 包含；同级别短 prefab 优先
	first := tokens[0]
	prefix := escapeLikeKeyword(first) + "%"
	contains := "%" + escapeLikeKeyword(first) + "%"
	orderSQL := "CASE " +
		"WHEN LOWER(prefab) = ? OR LOWER(name_zh) = ? OR LOWER(name_en) = ? THEN 0 " +
		"WHEN LOWER(prefab) LIKE ? ESCAPE '\\' THEN 1 " +
		"WHEN LOWER(name_zh) LIKE ? ESCAPE '\\' OR LOWER(name_en) LIKE ? ESCAPE '\\' THEN 2 " +
		"WHEN LOWER(prefab) LIKE ? ESCAPE '\\' THEN 3 ELSE 4 END, LENGTH(prefab), id"
	err := d.db.Model(&models.DstImage{}).
		Where("id IN (?)", dedup).
		Order(clause.OrderBy{Expression: clause.Expr{
			SQL:                orderSQL,
			Vars:               []any{first, first, first, prefix, prefix, prefix, contains},
			WithoutParentheses: true,
		}}).
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&result.Data).Error
	if err != nil {
		return nil, err
	}

	return result, nil
}

func (d *DstImageDAO) UpdateImage(img *models.DstImage) error {
	err := d.db.Save(img).Error

	return err
}

func (d *DstImageDAO) DeleteNoName() error {
	return d.db.Where("name_zh = ''").Delete(&models.DstImage{}).Error
}

func (d *DstImageDAO) DeleteAll() error {
	return d.db.Where("1 = 1").Delete(&models.DstImage{}).Error
}

func (d *DstImageDAO) InitImages(images []models.DstImage) error {
	if err := d.DeleteAll(); err != nil {
		return err
	}
	if len(images) == 0 {
		return nil
	}
	return d.db.Create(&images).Error
}
