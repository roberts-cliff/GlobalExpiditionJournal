package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"globe-expedition-journal/internal/lti"
	"globe-expedition-journal/internal/models"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func setupAwardsHandlerDB(t *testing.T) *gorm.DB {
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

type awardsFixture struct {
	user    *models.User
	cat     *models.ChecklistCategory
	items   []*models.ChecklistItem
	award   *models.Award
	country *models.Country
}

func seedAwardsFixture(t *testing.T, db *gorm.DB) awardsFixture {
	t.Helper()
	user := &models.User{CanvasUserID: "u1", CanvasInstanceURL: "https://canvas.example.com"}
	db.Create(user)
	country := &models.Country{Name: "France", ISOCode: "FR", Region: "Europe"}
	db.Create(country)
	cat := &models.ChecklistCategory{Name: "Food", Icon: "utensils"}
	db.Create(cat)

	items := make([]*models.ChecklistItem, 3)
	for i := range items {
		items[i] = &models.ChecklistItem{CategoryID: cat.ID, Title: "Food activity"}
		db.Create(items[i])
	}

	award := &models.Award{
		CategoryID:    cat.ID,
		Name:          "Food Adventurer",
		Description:   "Complete 3 food activities",
		Icon:          "utensils",
		RequiredCount: 3,
	}
	db.Create(award)

	return awardsFixture{user: user, cat: cat, items: items, award: award, country: country}
}

func newJSONBody(b []byte) *jsonBodyReader {
	return &jsonBodyReader{data: b, pos: 0}
}

type jsonBodyReader struct {
	data []byte
	pos  int
}

func (r *jsonBodyReader) Read(p []byte) (n int, err error) {
	if r.pos >= len(r.data) {
		return 0, nil
	}
	n = copy(p, r.data[r.pos:])
	r.pos += n
	return n, nil
}

// --- ListAwards ---

func TestAwardsHandler_ListAwards(t *testing.T) {
	db := setupAwardsHandlerDB(t)
	fx := seedAwardsFixture(t, db)
	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/awards", nil)
	req.Header.Set("Authorization", authHeader(sm, fx.user.ID))
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["total"].(float64) < 1 {
		t.Errorf("expected at least 1 award, got %v", resp["total"])
	}
}

func TestAwardsHandler_ListAwards_RequiresAuth(t *testing.T) {
	db := setupAwardsHandlerDB(t)
	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/awards", nil)
	// no auth header
	router.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", w.Code)
	}
}

// --- ListEarnedAwards ---

func TestAwardsHandler_ListEarnedAwards_Empty(t *testing.T) {
	db := setupAwardsHandlerDB(t)
	fx := seedAwardsFixture(t, db)
	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/awards/earned", nil)
	req.Header.Set("Authorization", authHeader(sm, fx.user.ID))
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["total"].(float64) != 0 {
		t.Errorf("expected 0 earned awards, got %v", resp["total"])
	}
}

func TestAwardsHandler_ListEarnedAwards_WithAward(t *testing.T) {
	db := setupAwardsHandlerDB(t)
	fx := seedAwardsFixture(t, db)
	db.Create(&models.EarnedAward{UserID: fx.user.ID, AwardID: fx.award.ID})
	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/awards/earned", nil)
	req.Header.Set("Authorization", authHeader(sm, fx.user.ID))
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["total"].(float64) != 1 {
		t.Errorf("expected 1 earned award, got %v", resp["total"])
	}
}

func TestAwardsHandler_ListEarnedAwards_UserScoped(t *testing.T) {
	db := setupAwardsHandlerDB(t)
	fx := seedAwardsFixture(t, db)
	user2 := &models.User{CanvasUserID: "u2", CanvasInstanceURL: "https://canvas.example.com"}
	db.Create(user2)
	db.Create(&models.EarnedAward{UserID: user2.ID, AwardID: fx.award.ID})

	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/awards/earned", nil)
	req.Header.Set("Authorization", authHeader(sm, fx.user.ID))
	router.ServeHTTP(w, req)

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["total"].(float64) != 0 {
		t.Errorf("expected 0 for user1 (award belongs to user2), got %v", resp["total"])
	}
}

// --- GetAwardStatus ---

func TestAwardsHandler_GetAwardStatus_NotEarned(t *testing.T) {
	db := setupAwardsHandlerDB(t)
	fx := seedAwardsFixture(t, db)
	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/awards/status", nil)
	req.Header.Set("Authorization", authHeader(sm, fx.user.ID))
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	statuses := resp["award_status"].([]interface{})
	if len(statuses) == 0 {
		t.Fatal("expected at least 1 award status entry")
	}
	for _, raw := range statuses {
		s := raw.(map[string]interface{})
		if s["earned"].(bool) {
			t.Errorf("expected earned=false, got true for %v", s["name"])
		}
	}
}

func TestAwardsHandler_GetAwardStatus_PartialProgress(t *testing.T) {
	db := setupAwardsHandlerDB(t)
	fx := seedAwardsFixture(t, db)
	// complete 1 of 3 required
	db.Create(&models.ChecklistCompletion{UserID: fx.user.ID, ItemID: fx.items[0].ID, CountryID: fx.country.ID})

	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/awards/status", nil)
	req.Header.Set("Authorization", authHeader(sm, fx.user.ID))
	router.ServeHTTP(w, req)

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	statuses := resp["award_status"].([]interface{})
	found := false
	for _, raw := range statuses {
		s := raw.(map[string]interface{})
		if s["name"].(string) == "Food Adventurer" {
			found = true
			if s["earned"].(bool) {
				t.Error("expected earned=false with only 1/3 done")
			}
			if s["progress_count"].(float64) != 1 {
				t.Errorf("expected progress_count=1, got %v", s["progress_count"])
			}
		}
	}
	if !found {
		t.Error("did not find 'Food Adventurer' in status list")
	}
}

func TestAwardsHandler_GetAwardStatus_Earned(t *testing.T) {
	db := setupAwardsHandlerDB(t)
	fx := seedAwardsFixture(t, db)
	db.Create(&models.EarnedAward{UserID: fx.user.ID, AwardID: fx.award.ID})

	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/awards/status", nil)
	req.Header.Set("Authorization", authHeader(sm, fx.user.ID))
	router.ServeHTTP(w, req)

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	statuses := resp["award_status"].([]interface{})
	found := false
	for _, raw := range statuses {
		s := raw.(map[string]interface{})
		if s["name"].(string) == "Food Adventurer" {
			found = true
			if !s["earned"].(bool) {
				t.Error("expected earned=true")
			}
			earnedAt, _ := s["earned_at"].(string)
			if earnedAt == "" {
				t.Error("expected earned_at to be set")
			}
		}
	}
	if !found {
		t.Error("did not find 'Food Adventurer' in status list")
	}
}

// --- Auto-unlock integration ---

func TestAwardsHandler_AutoUnlock_OnCompletion(t *testing.T) {
	db := setupAwardsHandlerDB(t)
	fx := seedAwardsFixture(t, db)
	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	// complete all 3 items through the API
	for _, item := range fx.items {
		body, _ := json.Marshal(map[string]interface{}{
			"item_id":    item.ID,
			"country_id": fx.country.ID,
		})
		w := httptest.NewRecorder()
		req, _ := http.NewRequest("POST", "/api/v1/checklist/completions", newJSONBody(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", authHeader(sm, fx.user.ID))
		router.ServeHTTP(w, req)
		if w.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
		}
	}

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/awards/earned", nil)
	req.Header.Set("Authorization", authHeader(sm, fx.user.ID))
	router.ServeHTTP(w, req)

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["total"].(float64) != 1 {
		t.Errorf("expected 1 earned award after hitting threshold, got %v", resp["total"])
	}
}

func TestAwardsHandler_AutoUnlock_NoDuplicates(t *testing.T) {
	db := setupAwardsHandlerDB(t)
	fx := seedAwardsFixture(t, db)

	// add a 4th item so we go beyond threshold
	extra := &models.ChecklistItem{CategoryID: fx.cat.ID, Title: "Bonus activity"}
	db.Create(extra)

	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	allItems := append(fx.items, extra)
	for _, item := range allItems {
		body, _ := json.Marshal(map[string]interface{}{
			"item_id":    item.ID,
			"country_id": fx.country.ID,
		})
		w := httptest.NewRecorder()
		req, _ := http.NewRequest("POST", "/api/v1/checklist/completions", newJSONBody(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", authHeader(sm, fx.user.ID))
		router.ServeHTTP(w, req)
	}

	var count int64
	db.Model(&models.EarnedAward{}).Where("user_id = ? AND award_id = ?", fx.user.ID, fx.award.ID).Count(&count)
	if count != 1 {
		t.Errorf("expected award earned exactly once, got %d", count)
	}
}

func TestAwardsHandler_AutoUnlock_BelowThreshold(t *testing.T) {
	db := setupAwardsHandlerDB(t)
	fx := seedAwardsFixture(t, db)
	sm := lti.NewSessionManager("secret", 3600)
	router := createChecklistTestRouter(db, sm)

	// only 2 of 3 required
	for _, item := range fx.items[:2] {
		body, _ := json.Marshal(map[string]interface{}{
			"item_id":    item.ID,
			"country_id": fx.country.ID,
		})
		w := httptest.NewRecorder()
		req, _ := http.NewRequest("POST", "/api/v1/checklist/completions", newJSONBody(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", authHeader(sm, fx.user.ID))
		router.ServeHTTP(w, req)
	}

	var count int64
	db.Model(&models.EarnedAward{}).Where("user_id = ?", fx.user.ID).Count(&count)
	if count != 0 {
		t.Errorf("expected 0 earned awards below threshold, got %d", count)
	}
}
