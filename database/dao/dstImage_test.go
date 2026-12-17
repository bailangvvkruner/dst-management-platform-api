package dao

import (
	"dst-management-platform-api/database/models"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func newTestDstImageDAO(t *testing.T) *DstImageDAO {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&models.DstImage{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	return NewDstImageDAO(db)
}

func dstImagePrefabs(rows []models.DstImage) []string {
	prefabs := make([]string, 0, len(rows))
	for _, row := range rows {
		prefabs = append(prefabs, row.Prefab)
	}

	return prefabs
}

func TestDstImageSearch(t *testing.T) {
	d := newTestDstImageDAO(t)
	err := d.InitImages([]models.DstImage{
		{Prefab: "gold", Category: "material", NameZh: "金子", NameEn: "Gold"},
		{Prefab: "goldnugget", Category: "material", NameZh: "金块", NameEn: "Gold Nugget"},
		{Prefab: "goldnugget", Category: "event", NameZh: "金块", NameEn: "Gold Nugget"},
		{Prefab: "goldenpickaxe", Category: "tool", NameZh: "黄金鹤嘴锄", NameEn: "Golden Pickaxe"},
		{Prefab: "golden_fishingrod", Category: "tool", NameZh: "黄金钓竿", NameEn: "Golden Fishing Rod"},
		{Prefab: "cutstone", Category: "material", NameZh: "石头", NameEn: "Cut Stone"},
		{Prefab: "pct_item", Category: "props", NameZh: "百分比道具", NameEn: "100% Pure"},
	})
	if err != nil {
		t.Fatalf("init images: %v", err)
	}

	tests := []struct {
		name        string
		keyword     string
		page        int
		pageSize    int
		wantTotal   int64
		wantPrefabs []string
	}{
		{
			name:        "english prefix with exact match first and dedup prefab",
			keyword:     "gold",
			page:        1,
			pageSize:    20,
			wantTotal:   4,
			wantPrefabs: []string{"gold", "goldnugget", "goldenpickaxe", "golden_fishingrod"},
		},
		{
			name:        "case insensitive",
			keyword:     "GOLD",
			page:        1,
			pageSize:    20,
			wantTotal:   4,
			wantPrefabs: []string{"gold", "goldnugget", "goldenpickaxe", "golden_fishingrod"},
		},
		{
			name:        "chinese name",
			keyword:     "金块",
			page:        1,
			pageSize:    20,
			wantTotal:   1,
			wantPrefabs: []string{"goldnugget"},
		},
		{
			name:        "chinese substring",
			keyword:     "黄金",
			page:        1,
			pageSize:    20,
			wantTotal:   2,
			wantPrefabs: []string{"goldenpickaxe", "golden_fishingrod"},
		},
		{
			name:        "multiple keywords are ANDed",
			keyword:     "gold pick",
			page:        1,
			pageSize:    20,
			wantTotal:   1,
			wantPrefabs: []string{"goldenpickaxe"},
		},
		{
			name:        "mixed fields with multiple keywords",
			keyword:     "golden 竿",
			page:        1,
			pageSize:    20,
			wantTotal:   1,
			wantPrefabs: []string{"golden_fishingrod"},
		},
		{
			name:        "pagination",
			keyword:     "gold",
			page:        2,
			pageSize:    2,
			wantTotal:   4,
			wantPrefabs: []string{"goldenpickaxe", "golden_fishingrod"},
		},
		{
			name:        "percent is escaped as literal",
			keyword:     "%",
			page:        1,
			pageSize:    20,
			wantTotal:   1,
			wantPrefabs: []string{"pct_item"},
		},
		{
			name:        "empty keyword",
			keyword:     "   ",
			page:        1,
			pageSize:    20,
			wantTotal:   0,
			wantPrefabs: []string{},
		},
		{
			name:        "no match",
			keyword:     "not-exist-prefab",
			page:        1,
			pageSize:    20,
			wantTotal:   0,
			wantPrefabs: []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := d.Search(tt.keyword, tt.page, tt.pageSize)
			if err != nil {
				t.Fatalf("search: %v", err)
			}
			if result.TotalCount != tt.wantTotal {
				t.Fatalf("total = %d, want %d", result.TotalCount, tt.wantTotal)
			}
			got := dstImagePrefabs(result.Data)
			if len(got) != len(tt.wantPrefabs) {
				t.Fatalf("prefabs = %v, want %v", got, tt.wantPrefabs)
			}
			for i := range got {
				if got[i] != tt.wantPrefabs[i] {
					t.Fatalf("prefabs = %v, want %v", got, tt.wantPrefabs)
				}
			}
		})
	}
}

func TestDstImageSearchNormalizesPagination(t *testing.T) {
	d := newTestDstImageDAO(t)
	if err := d.InitImages([]models.DstImage{
		{Prefab: "goldnugget", Category: "material", NameZh: "金块", NameEn: "Gold Nugget"},
	}); err != nil {
		t.Fatalf("init images: %v", err)
	}

	result, err := d.Search("gold", 0, 0)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if result.Page != 1 || result.PageSize != 10 {
		t.Fatalf("page/pageSize = %d/%d, want 1/10", result.Page, result.PageSize)
	}
	if result.TotalCount != 1 || len(result.Data) != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}
}
