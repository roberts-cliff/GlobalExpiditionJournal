package seed

import (
	"testing"

	"globe-expedition-journal/internal/models"

	"gorm.io/gorm"
)

func setupChecklistDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := setupTestDB(t)
	err := db.AutoMigrate(
		&models.ChecklistCategory{},
		&models.ChecklistItem{},
		&models.Award{},
	)
	if err != nil {
		t.Fatalf("failed to migrate checklist models: %v", err)
	}
	return db
}

func TestChecklist_Seeds(t *testing.T) {
	db := setupChecklistDB(t)

	if err := Checklist(db); err != nil {
		t.Fatalf("Checklist() error = %v", err)
	}

	var catCount int64
	db.Model(&models.ChecklistCategory{}).Count(&catCount)
	if catCount < 5 {
		t.Errorf("expected at least 5 categories, got %d", catCount)
	}

	var itemCount int64
	db.Model(&models.ChecklistItem{}).Count(&itemCount)
	if itemCount < 20 {
		t.Errorf("expected at least 20 checklist items, got %d", itemCount)
	}

	var awardCount int64
	db.Model(&models.Award{}).Count(&awardCount)
	if awardCount < 5 {
		t.Errorf("expected at least 5 awards, got %d", awardCount)
	}
}

func TestChecklist_Idempotent(t *testing.T) {
	db := setupChecklistDB(t)

	if err := Checklist(db); err != nil {
		t.Fatalf("first Checklist() error = %v", err)
	}

	var beforeItems int64
	db.Model(&models.ChecklistItem{}).Count(&beforeItems)

	if err := Checklist(db); err != nil {
		t.Fatalf("second Checklist() error = %v", err)
	}

	var afterItems int64
	db.Model(&models.ChecklistItem{}).Count(&afterItems)

	if beforeItems != afterItems {
		t.Errorf("idempotency failed: before=%d, after=%d", beforeItems, afterItems)
	}
}

func TestChecklist_AllCategories(t *testing.T) {
	db := setupChecklistDB(t)

	if err := Checklist(db); err != nil {
		t.Fatalf("Checklist() error = %v", err)
	}

	expected := []string{"Cultural", "Nature", "Food", "Adventure", "History"}
	for _, name := range expected {
		var cat models.ChecklistCategory
		if err := db.Where("name = ?", name).First(&cat).Error; err != nil {
			t.Errorf("expected category %q to exist, got error: %v", name, err)
		}
	}
}

func TestChecklist_ItemsHaveCategories(t *testing.T) {
	db := setupChecklistDB(t)

	if err := Checklist(db); err != nil {
		t.Fatalf("Checklist() error = %v", err)
	}

	var itemsWithoutCategory int64
	db.Model(&models.ChecklistItem{}).Where("category_id = 0").Count(&itemsWithoutCategory)
	if itemsWithoutCategory > 0 {
		t.Errorf("found %d checklist items with no category", itemsWithoutCategory)
	}
}

func TestChecklist_AwardsHaveRequiredCount(t *testing.T) {
	db := setupChecklistDB(t)

	if err := Checklist(db); err != nil {
		t.Fatalf("Checklist() error = %v", err)
	}

	var badAwards int64
	db.Model(&models.Award{}).Where("required_count <= 0").Count(&badAwards)
	if badAwards > 0 {
		t.Errorf("found %d awards with required_count <= 0", badAwards)
	}
}
