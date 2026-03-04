package models

import (
	"testing"
	"time"

	"globe-expedition-journal/internal/database"
)

// --- TableName tests ---

func TestChecklistCategoryTableName(t *testing.T) {
	c := ChecklistCategory{}
	if c.TableName() != "checklist_categories" {
		t.Errorf("expected 'checklist_categories', got '%s'", c.TableName())
	}
}

func TestChecklistItemTableName(t *testing.T) {
	c := ChecklistItem{}
	if c.TableName() != "checklist_items" {
		t.Errorf("expected 'checklist_items', got '%s'", c.TableName())
	}
}

func TestChecklistCompletionTableName(t *testing.T) {
	c := ChecklistCompletion{}
	if c.TableName() != "checklist_completions" {
		t.Errorf("expected 'checklist_completions', got '%s'", c.TableName())
	}
}

func TestAwardTableName(t *testing.T) {
	a := Award{}
	if a.TableName() != "awards" {
		t.Errorf("expected 'awards', got '%s'", a.TableName())
	}
}

func TestEarnedAwardTableName(t *testing.T) {
	e := EarnedAward{}
	if e.TableName() != "earned_awards" {
		t.Errorf("expected 'earned_awards', got '%s'", e.TableName())
	}
}

// --- Creation tests ---

func TestChecklistCategoryCreate(t *testing.T) {
	cleanup := setupTestDB(t)
	defer cleanup()

	cat := ChecklistCategory{
		Name:        "Cultural",
		Description: "Engage with local culture",
		Icon:        "theater-masks",
	}
	if err := database.GetDB().Create(&cat).Error; err != nil {
		t.Fatalf("failed to create category: %v", err)
	}
	if cat.ID == 0 {
		t.Error("expected category ID to be set")
	}
	if cat.CreatedAt.IsZero() {
		t.Error("expected CreatedAt to be set")
	}
}

func TestChecklistCategoryNameUnique(t *testing.T) {
	cleanup := setupTestDB(t)
	defer cleanup()

	database.GetDB().Create(&ChecklistCategory{Name: "Cultural"})
	result := database.GetDB().Create(&ChecklistCategory{Name: "Cultural"})
	if result.Error == nil {
		t.Error("expected error for duplicate category name")
	}
}

func TestChecklistItemCreate_Predefined(t *testing.T) {
	cleanup := setupTestDB(t)
	defer cleanup()

	cat := ChecklistCategory{Name: "Food"}
	database.GetDB().Create(&cat)

	item := ChecklistItem{
		CategoryID:  cat.ID,
		Title:       "Try local cuisine",
		Description: "Sample traditional dishes",
		IsCustom:    false,
	}
	if err := database.GetDB().Create(&item).Error; err != nil {
		t.Fatalf("failed to create item: %v", err)
	}
	if item.ID == 0 {
		t.Error("expected item ID to be set")
	}
	if item.UserID != nil {
		t.Error("expected UserID to be nil for predefined item")
	}
	if item.IsCustom {
		t.Error("expected IsCustom to be false")
	}
	if item.CreatedAt.IsZero() {
		t.Error("expected CreatedAt to be set")
	}
}

func TestChecklistItemCreate_Custom(t *testing.T) {
	cleanup := setupTestDB(t)
	defer cleanup()

	user := User{CanvasUserID: "u1", CanvasInstanceURL: "https://canvas.example.com"}
	database.GetDB().Create(&user)
	cat := ChecklistCategory{Name: "Adventure"}
	database.GetDB().Create(&cat)

	item := ChecklistItem{
		CategoryID: cat.ID,
		UserID:     &user.ID,
		Title:      "Ride a camel",
		IsCustom:   true,
	}
	if err := database.GetDB().Create(&item).Error; err != nil {
		t.Fatalf("failed to create custom item: %v", err)
	}
	if item.UserID == nil || *item.UserID != user.ID {
		t.Errorf("expected UserID=%d, got %v", user.ID, item.UserID)
	}
	if !item.IsCustom {
		t.Error("expected IsCustom to be true")
	}
}

func TestChecklistItemSoftDelete(t *testing.T) {
	cleanup := setupTestDB(t)
	defer cleanup()

	cat := ChecklistCategory{Name: "History"}
	database.GetDB().Create(&cat)
	item := ChecklistItem{CategoryID: cat.ID, Title: "Visit a ruin"}
	database.GetDB().Create(&item)

	database.GetDB().Delete(&item)

	var notFound ChecklistItem
	result := database.GetDB().First(&notFound, item.ID)
	if result.Error == nil {
		t.Error("expected item to be soft deleted")
	}

	var found ChecklistItem
	database.GetDB().Unscoped().First(&found, item.ID)
	if found.ID == 0 {
		t.Error("expected to find soft-deleted item with Unscoped")
	}
}

func TestChecklistCompletionCreate(t *testing.T) {
	cleanup := setupTestDB(t)
	defer cleanup()

	user := User{CanvasUserID: "u1", CanvasInstanceURL: "https://canvas.example.com"}
	database.GetDB().Create(&user)
	cat := ChecklistCategory{Name: "Cultural"}
	database.GetDB().Create(&cat)
	item := ChecklistItem{CategoryID: cat.ID, Title: "Attend a festival"}
	database.GetDB().Create(&item)
	country := Country{Name: "France", ISOCode: "FR", Region: "Europe"}
	database.GetDB().Create(&country)

	comp := ChecklistCompletion{
		UserID:    user.ID,
		ItemID:    item.ID,
		CountryID: country.ID,
	}
	if err := database.GetDB().Create(&comp).Error; err != nil {
		t.Fatalf("failed to create completion: %v", err)
	}
	if comp.ID == 0 {
		t.Error("expected completion ID to be set")
	}
	if comp.CompletedAt.IsZero() {
		t.Error("expected CompletedAt to be set by BeforeCreate")
	}
	if comp.CreatedAt.IsZero() {
		t.Error("expected CreatedAt to be set")
	}
}

func TestChecklistCompletionWithRelationships(t *testing.T) {
	cleanup := setupTestDB(t)
	defer cleanup()

	user := User{CanvasUserID: "u1", CanvasInstanceURL: "https://canvas.example.com", DisplayName: "Alice"}
	database.GetDB().Create(&user)
	cat := ChecklistCategory{Name: "Nature"}
	database.GetDB().Create(&cat)
	item := ChecklistItem{CategoryID: cat.ID, Title: "Hike a trail"}
	database.GetDB().Create(&item)
	country := Country{Name: "Germany", ISOCode: "DE", Region: "Europe"}
	database.GetDB().Create(&country)

	comp := ChecklistCompletion{UserID: user.ID, ItemID: item.ID, CountryID: country.ID}
	database.GetDB().Create(&comp)

	var loaded ChecklistCompletion
	database.GetDB().Preload("User").Preload("Item").Preload("Country").First(&loaded, comp.ID)

	if loaded.User.DisplayName != "Alice" {
		t.Errorf("expected user 'Alice', got '%s'", loaded.User.DisplayName)
	}
	if loaded.Item.Title != "Hike a trail" {
		t.Errorf("expected item 'Hike a trail', got '%s'", loaded.Item.Title)
	}
	if loaded.Country.Name != "Germany" {
		t.Errorf("expected country 'Germany', got '%s'", loaded.Country.Name)
	}
}

func TestChecklistCompletionUserScoping(t *testing.T) {
	cleanup := setupTestDB(t)
	defer cleanup()

	user1 := User{CanvasUserID: "u1", CanvasInstanceURL: "https://canvas.example.com"}
	user2 := User{CanvasUserID: "u2", CanvasInstanceURL: "https://canvas.example.com"}
	database.GetDB().Create(&user1)
	database.GetDB().Create(&user2)
	cat := ChecklistCategory{Name: "Food"}
	database.GetDB().Create(&cat)
	item := ChecklistItem{CategoryID: cat.ID, Title: "Try street food"}
	database.GetDB().Create(&item)
	country := Country{Name: "Japan", ISOCode: "JP", Region: "Asia"}
	database.GetDB().Create(&country)

	database.GetDB().Create(&ChecklistCompletion{UserID: user1.ID, ItemID: item.ID, CountryID: country.ID})
	database.GetDB().Create(&ChecklistCompletion{UserID: user2.ID, ItemID: item.ID, CountryID: country.ID})

	var user1Completions []ChecklistCompletion
	database.GetDB().Where("user_id = ?", user1.ID).Find(&user1Completions)
	if len(user1Completions) != 1 {
		t.Errorf("expected 1 completion for user1, got %d", len(user1Completions))
	}
}

func TestChecklistCompletionExplicitTimestamp(t *testing.T) {
	cleanup := setupTestDB(t)
	defer cleanup()

	user := User{CanvasUserID: "u1", CanvasInstanceURL: "https://canvas.example.com"}
	database.GetDB().Create(&user)
	cat := ChecklistCategory{Name: "Adventure"}
	database.GetDB().Create(&cat)
	item := ChecklistItem{CategoryID: cat.ID, Title: "Climb a peak"}
	database.GetDB().Create(&item)
	country := Country{Name: "Switzerland", ISOCode: "CH", Region: "Europe"}
	database.GetDB().Create(&country)

	explicit := time.Date(2025, 6, 15, 12, 0, 0, 0, time.UTC)
	comp := ChecklistCompletion{
		UserID:      user.ID,
		ItemID:      item.ID,
		CountryID:   country.ID,
		CompletedAt: explicit,
	}
	database.GetDB().Create(&comp)

	var loaded ChecklistCompletion
	database.GetDB().First(&loaded, comp.ID)
	if !loaded.CompletedAt.Equal(explicit) {
		t.Errorf("expected CompletedAt=%v, got %v", explicit, loaded.CompletedAt)
	}
}

func TestAwardCreate(t *testing.T) {
	cleanup := setupTestDB(t)
	defer cleanup()

	cat := ChecklistCategory{Name: "Food"}
	database.GetDB().Create(&cat)

	award := Award{
		CategoryID:    cat.ID,
		Name:          "Food Explorer",
		Description:   "Complete 3 food activities",
		Icon:          "utensils",
		RequiredCount: 3,
	}
	if err := database.GetDB().Create(&award).Error; err != nil {
		t.Fatalf("failed to create award: %v", err)
	}
	if award.ID == 0 {
		t.Error("expected award ID to be set")
	}
}

func TestAwardNameUnique(t *testing.T) {
	cleanup := setupTestDB(t)
	defer cleanup()

	cat := ChecklistCategory{Name: "History"}
	database.GetDB().Create(&cat)

	database.GetDB().Create(&Award{CategoryID: cat.ID, Name: "History Hunter", RequiredCount: 3})
	result := database.GetDB().Create(&Award{CategoryID: cat.ID, Name: "History Hunter", RequiredCount: 5})
	if result.Error == nil {
		t.Error("expected error for duplicate award name")
	}
}

func TestEarnedAwardCreate(t *testing.T) {
	cleanup := setupTestDB(t)
	defer cleanup()

	user := User{CanvasUserID: "u1", CanvasInstanceURL: "https://canvas.example.com"}
	database.GetDB().Create(&user)
	cat := ChecklistCategory{Name: "Cultural"}
	database.GetDB().Create(&cat)
	award := Award{CategoryID: cat.ID, Name: "Culture Seeker", RequiredCount: 3}
	database.GetDB().Create(&award)

	earned := EarnedAward{UserID: user.ID, AwardID: award.ID}
	if err := database.GetDB().Create(&earned).Error; err != nil {
		t.Fatalf("failed to create earned award: %v", err)
	}
	if earned.ID == 0 {
		t.Error("expected earned award ID to be set")
	}
	if earned.EarnedAt.IsZero() {
		t.Error("expected EarnedAt to be set by BeforeCreate")
	}
}

func TestEarnedAwardWithRelationships(t *testing.T) {
	cleanup := setupTestDB(t)
	defer cleanup()

	user := User{CanvasUserID: "u1", CanvasInstanceURL: "https://canvas.example.com", DisplayName: "Bob"}
	database.GetDB().Create(&user)
	cat := ChecklistCategory{Name: "Nature"}
	database.GetDB().Create(&cat)
	award := Award{CategoryID: cat.ID, Name: "Nature Explorer", RequiredCount: 3}
	database.GetDB().Create(&award)

	earned := EarnedAward{UserID: user.ID, AwardID: award.ID}
	database.GetDB().Create(&earned)

	var loaded EarnedAward
	database.GetDB().Preload("User").Preload("Award").First(&loaded, earned.ID)

	if loaded.User.DisplayName != "Bob" {
		t.Errorf("expected user 'Bob', got '%s'", loaded.User.DisplayName)
	}
	if loaded.Award.Name != "Nature Explorer" {
		t.Errorf("expected award 'Nature Explorer', got '%s'", loaded.Award.Name)
	}
}
