package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"globe-expedition-journal/internal/lti"
	"globe-expedition-journal/internal/middleware"
	"globe-expedition-journal/internal/models"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// --- test setup helpers ---

func setupChecklistHandlerDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open test db: %v", err)
	}
	if err := db.AutoMigrate(
		&models.User{},
		&models.Country{},
		&models.ChecklistCategory{},
		&models.ChecklistItem{},
		&models.ChecklistCompletion{},
		&models.Award{},
		&models.EarnedAward{},
	); err != nil {
		t.Fatalf("failed to migrate: %v", err)
	}
	return db
}

func seedChecklistHandlerData(t *testing.T, db *gorm.DB) (*models.User, *models.Country, *models.ChecklistCategory, *models.ChecklistItem) {
	t.Helper()
	user := &models.User{CanvasUserID: "u1", CanvasInstanceURL: "https://canvas.example.com"}
	db.Create(user)
	country := &models.Country{Name: "France", ISOCode: "FR", Region: "Europe"}
	db.Create(country)
	cat := &models.ChecklistCategory{Name: "Cultural", Description: "Culture activities", Icon: "star"}
	db.Create(cat)
	item := &models.ChecklistItem{CategoryID: cat.ID, Title: "Visit a market", IsCustom: false}
	db.Create(item)
	return user, country, cat, item
}

func createChecklistTestRouter(db *gorm.DB, sm *lti.SessionManager) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	ch := NewChecklistHandler(db)
	ah := NewAwardsHandler(db)

	auth := router.Group("/api/v1")
	auth.Use(middleware.AuthMiddleware(sm))
	{
		auth.GET("/checklist/categories", ch.ListCategories)
		auth.GET("/checklist/items", ch.ListItems)
		auth.GET("/checklist/items/:id", ch.GetItem)
		auth.POST("/checklist/items", ch.CreateItem)
		auth.GET("/checklist/completions", ch.ListCompletions)
		auth.POST("/checklist/completions", ch.CreateCompletion)
		auth.DELETE("/checklist/completions/:id", ch.DeleteCompletion)
		auth.GET("/checklist/progress", ch.GetProgress)
		auth.GET("/awards", ah.ListAwards)
		auth.GET("/awards/earned", ah.ListEarnedAwards)
		auth.GET("/awards/status", ah.GetAwardStatus)
	}
	return router
}

func authHeader(sm *lti.SessionManager, userID uint) string {
	tok, _ := sm.CreateToken(userID, "canvas-u1", "course-1", "learner")
	return "Bearer " + tok
}

// --- Categories ---

func TestChecklistHandler_ListCategories(t *testing.T) {
	db := setupChecklistHandlerDB(t)
	_, _, _, _ = seedChecklistHandlerData(t, db)
	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	user := &models.User{}
	db.First(user)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/checklist/categories", nil)
	req.Header.Set("Authorization", authHeader(sm, user.ID))
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	total := resp["total"].(float64)
	if total < 1 {
		t.Errorf("expected at least 1 category, got %v", total)
	}
}

// --- Items ---

func TestChecklistHandler_ListItems(t *testing.T) {
	db := setupChecklistHandlerDB(t)
	user, _, _, _ := seedChecklistHandlerData(t, db)
	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/checklist/items", nil)
	req.Header.Set("Authorization", authHeader(sm, user.ID))
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["total"].(float64) < 1 {
		t.Error("expected at least 1 item")
	}
}

func TestChecklistHandler_ListItems_FilterByCategory(t *testing.T) {
	db := setupChecklistHandlerDB(t)
	user, _, cat, _ := seedChecklistHandlerData(t, db)
	// Add item in another category
	cat2 := &models.ChecklistCategory{Name: "Nature"}
	db.Create(cat2)
	db.Create(&models.ChecklistItem{CategoryID: cat2.ID, Title: "Hike"})

	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", fmt.Sprintf("/api/v1/checklist/items?category_id=%d", cat.ID), nil)
	req.Header.Set("Authorization", authHeader(sm, user.ID))
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	items := resp["items"].([]interface{})
	for _, raw := range items {
		item := raw.(map[string]interface{})
		if item["category_id"].(float64) != float64(cat.ID) {
			t.Errorf("expected category_id=%d, got %v", cat.ID, item["category_id"])
		}
	}
}

func TestChecklistHandler_ListItems_InvalidCategory(t *testing.T) {
	db := setupChecklistHandlerDB(t)
	user, _, _, _ := seedChecklistHandlerData(t, db)
	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/checklist/items?category_id=abc", nil)
	req.Header.Set("Authorization", authHeader(sm, user.ID))
	router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestChecklistHandler_GetItem(t *testing.T) {
	db := setupChecklistHandlerDB(t)
	user, _, _, item := seedChecklistHandlerData(t, db)
	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", fmt.Sprintf("/api/v1/checklist/items/%d", item.ID), nil)
	req.Header.Set("Authorization", authHeader(sm, user.ID))
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
}

func TestChecklistHandler_GetItem_NotFound(t *testing.T) {
	db := setupChecklistHandlerDB(t)
	user, _, _, _ := seedChecklistHandlerData(t, db)
	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/checklist/items/9999", nil)
	req.Header.Set("Authorization", authHeader(sm, user.ID))
	router.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

func TestChecklistHandler_GetItem_InvalidID(t *testing.T) {
	db := setupChecklistHandlerDB(t)
	user, _, _, _ := seedChecklistHandlerData(t, db)
	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/checklist/items/abc", nil)
	req.Header.Set("Authorization", authHeader(sm, user.ID))
	router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestChecklistHandler_CreateItem(t *testing.T) {
	db := setupChecklistHandlerDB(t)
	user, _, cat, _ := seedChecklistHandlerData(t, db)
	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	body, _ := json.Marshal(map[string]interface{}{
		"category_id": cat.ID,
		"title":       "My custom activity",
		"description": "Something unique",
	})
	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/api/v1/checklist/items", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", authHeader(sm, user.ID))
	router.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["is_custom"] != true {
		t.Errorf("expected is_custom=true, got %v", resp["is_custom"])
	}
}

func TestChecklistHandler_CreateItem_MissingTitle(t *testing.T) {
	db := setupChecklistHandlerDB(t)
	user, _, cat, _ := seedChecklistHandlerData(t, db)
	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	body, _ := json.Marshal(map[string]interface{}{"category_id": cat.ID})
	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/api/v1/checklist/items", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", authHeader(sm, user.ID))
	router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestChecklistHandler_CreateItem_BadCategoryID(t *testing.T) {
	db := setupChecklistHandlerDB(t)
	user, _, _, _ := seedChecklistHandlerData(t, db)
	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	body, _ := json.Marshal(map[string]interface{}{"category_id": 9999, "title": "X"})
	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/api/v1/checklist/items", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", authHeader(sm, user.ID))
	router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

// --- Completions ---

func TestChecklistHandler_CreateCompletion(t *testing.T) {
	db := setupChecklistHandlerDB(t)
	user, country, _, item := seedChecklistHandlerData(t, db)
	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	body, _ := json.Marshal(map[string]interface{}{
		"item_id":    item.ID,
		"country_id": country.ID,
	})
	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/api/v1/checklist/completions", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", authHeader(sm, user.ID))
	router.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
}

func TestChecklistHandler_CreateCompletion_Duplicate(t *testing.T) {
	db := setupChecklistHandlerDB(t)
	user, country, _, item := seedChecklistHandlerData(t, db)
	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	body, _ := json.Marshal(map[string]interface{}{"item_id": item.ID, "country_id": country.ID})

	// First creation
	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/api/v1/checklist/completions", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", authHeader(sm, user.ID))
	router.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("first creation failed: %d", w.Code)
	}

	// Duplicate
	w2 := httptest.NewRecorder()
	req2, _ := http.NewRequest("POST", "/api/v1/checklist/completions", bytes.NewBuffer(body))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("Authorization", authHeader(sm, user.ID))
	router.ServeHTTP(w2, req2)
	if w2.Code != http.StatusConflict {
		t.Errorf("expected 409, got %d", w2.Code)
	}
}

func TestChecklistHandler_CreateCompletion_MissingFields(t *testing.T) {
	db := setupChecklistHandlerDB(t)
	user, _, _, _ := seedChecklistHandlerData(t, db)
	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	body, _ := json.Marshal(map[string]interface{}{"item_id": 1})
	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/api/v1/checklist/completions", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", authHeader(sm, user.ID))
	router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestChecklistHandler_CreateCompletion_BadItem(t *testing.T) {
	db := setupChecklistHandlerDB(t)
	user, country, _, _ := seedChecklistHandlerData(t, db)
	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	body, _ := json.Marshal(map[string]interface{}{"item_id": 9999, "country_id": country.ID})
	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/api/v1/checklist/completions", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", authHeader(sm, user.ID))
	router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestChecklistHandler_ListCompletions(t *testing.T) {
	db := setupChecklistHandlerDB(t)
	user, country, _, item := seedChecklistHandlerData(t, db)
	db.Create(&models.ChecklistCompletion{UserID: user.ID, ItemID: item.ID, CountryID: country.ID})
	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/checklist/completions", nil)
	req.Header.Set("Authorization", authHeader(sm, user.ID))
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["total"].(float64) != 1 {
		t.Errorf("expected 1 completion, got %v", resp["total"])
	}
}

func TestChecklistHandler_ListCompletions_FilterByCountry(t *testing.T) {
	db := setupChecklistHandlerDB(t)
	user, country, cat, item := seedChecklistHandlerData(t, db)

	country2 := &models.Country{Name: "Germany", ISOCode: "DE", Region: "Europe"}
	db.Create(country2)
	item2 := &models.ChecklistItem{CategoryID: cat.ID, Title: "Eat schnitzel"}
	db.Create(item2)

	db.Create(&models.ChecklistCompletion{UserID: user.ID, ItemID: item.ID, CountryID: country.ID})
	db.Create(&models.ChecklistCompletion{UserID: user.ID, ItemID: item2.ID, CountryID: country2.ID})

	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", fmt.Sprintf("/api/v1/checklist/completions?country_id=%d", country.ID), nil)
	req.Header.Set("Authorization", authHeader(sm, user.ID))
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["total"].(float64) != 1 {
		t.Errorf("expected 1 completion for country, got %v", resp["total"])
	}
}

func TestChecklistHandler_ListCompletions_UserScoped(t *testing.T) {
	db := setupChecklistHandlerDB(t)
	user, country, _, item := seedChecklistHandlerData(t, db)

	user2 := &models.User{CanvasUserID: "u2", CanvasInstanceURL: "https://canvas.example.com"}
	db.Create(user2)
	db.Create(&models.ChecklistCompletion{UserID: user.ID, ItemID: item.ID, CountryID: country.ID})
	db.Create(&models.ChecklistCompletion{UserID: user2.ID, ItemID: item.ID, CountryID: country.ID})

	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	// user1 sees only their completions
	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/checklist/completions", nil)
	req.Header.Set("Authorization", authHeader(sm, user.ID))
	router.ServeHTTP(w, req)

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["total"].(float64) != 1 {
		t.Errorf("expected 1 completion for user1, got %v", resp["total"])
	}
}

func TestChecklistHandler_DeleteCompletion(t *testing.T) {
	db := setupChecklistHandlerDB(t)
	user, country, _, item := seedChecklistHandlerData(t, db)
	comp := &models.ChecklistCompletion{UserID: user.ID, ItemID: item.ID, CountryID: country.ID}
	db.Create(comp)

	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("DELETE", fmt.Sprintf("/api/v1/checklist/completions/%d", comp.ID), nil)
	req.Header.Set("Authorization", authHeader(sm, user.ID))
	router.ServeHTTP(w, req)

	if w.Code != http.StatusNoContent {
		t.Errorf("expected 204, got %d: %s", w.Code, w.Body.String())
	}

	// Verify deleted
	var count int64
	db.Model(&models.ChecklistCompletion{}).Where("id = ?", comp.ID).Count(&count)
	if count != 0 {
		t.Error("expected completion to be deleted")
	}
}

func TestChecklistHandler_DeleteCompletion_NotOwner(t *testing.T) {
	db := setupChecklistHandlerDB(t)
	user, country, _, item := seedChecklistHandlerData(t, db)
	user2 := &models.User{CanvasUserID: "u2", CanvasInstanceURL: "https://canvas.example.com"}
	db.Create(user2)
	comp := &models.ChecklistCompletion{UserID: user2.ID, ItemID: item.ID, CountryID: country.ID}
	db.Create(comp)

	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	// user1 tries to delete user2's completion
	w := httptest.NewRecorder()
	req, _ := http.NewRequest("DELETE", fmt.Sprintf("/api/v1/checklist/completions/%d", comp.ID), nil)
	req.Header.Set("Authorization", authHeader(sm, user.ID))
	router.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("expected 403, got %d", w.Code)
	}
}

func TestChecklistHandler_DeleteCompletion_NotFound(t *testing.T) {
	db := setupChecklistHandlerDB(t)
	user, _, _, _ := seedChecklistHandlerData(t, db)
	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("DELETE", "/api/v1/checklist/completions/9999", nil)
	req.Header.Set("Authorization", authHeader(sm, user.ID))
	router.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

// --- Progress ---

func TestChecklistHandler_GetProgress(t *testing.T) {
	db := setupChecklistHandlerDB(t)
	user, country, _, item := seedChecklistHandlerData(t, db)
	db.Create(&models.ChecklistCompletion{UserID: user.ID, ItemID: item.ID, CountryID: country.ID})

	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/checklist/progress", nil)
	req.Header.Set("Authorization", authHeader(sm, user.ID))
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var resp ProgressResponse
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp.TotalItems < 1 {
		t.Error("expected total_items >= 1")
	}
	if resp.CompletedItems != 1 {
		t.Errorf("expected completed_items=1, got %d", resp.CompletedItems)
	}
}

func TestChecklistHandler_GetProgress_FilterByCountry(t *testing.T) {
	db := setupChecklistHandlerDB(t)
	user, country, cat, item := seedChecklistHandlerData(t, db)

	country2 := &models.Country{Name: "Germany", ISOCode: "DE", Region: "Europe"}
	db.Create(country2)
	item2 := &models.ChecklistItem{CategoryID: cat.ID, Title: "Another"}
	db.Create(item2)

	db.Create(&models.ChecklistCompletion{UserID: user.ID, ItemID: item.ID, CountryID: country.ID})
	db.Create(&models.ChecklistCompletion{UserID: user.ID, ItemID: item2.ID, CountryID: country2.ID})

	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", fmt.Sprintf("/api/v1/checklist/progress?country_id=%d", country.ID), nil)
	req.Header.Set("Authorization", authHeader(sm, user.ID))
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var resp ProgressResponse
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp.CompletedItems != 1 {
		t.Errorf("expected 1 completed for country, got %d", resp.CompletedItems)
	}
}

func TestChecklistHandler_GetProgress_InvalidCountry(t *testing.T) {
	db := setupChecklistHandlerDB(t)
	user, _, _, _ := seedChecklistHandlerData(t, db)
	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/checklist/progress?country_id=abc", nil)
	req.Header.Set("Authorization", authHeader(sm, user.ID))
	router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}
