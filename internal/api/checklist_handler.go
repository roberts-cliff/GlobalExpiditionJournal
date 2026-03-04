package api

import (
	"net/http"
	"strconv"

	"globe-expedition-journal/internal/middleware"
	"globe-expedition-journal/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ChecklistHandler handles checklist-related API endpoints
type ChecklistHandler struct {
	db *gorm.DB
}

// NewChecklistHandler creates a new checklist handler
func NewChecklistHandler(db *gorm.DB) *ChecklistHandler {
	return &ChecklistHandler{db: db}
}

// --- Request/Response types ---

// CreateItemRequest is the request body for creating a custom checklist item
type CreateItemRequest struct {
	CategoryID  uint   `json:"category_id" binding:"required"`
	Title       string `json:"title" binding:"required"`
	Description string `json:"description"`
}

// CreateCompletionRequest is the request body for marking an item complete
type CreateCompletionRequest struct {
	ItemID    uint `json:"item_id" binding:"required"`
	CountryID uint `json:"country_id" binding:"required"`
}

// CategoryProgressResponse holds progress info for a single category
type CategoryProgressResponse struct {
	CategoryID   uint    `json:"category_id"`
	CategoryName string  `json:"category_name"`
	Total        int64   `json:"total"`
	Completed    int64   `json:"completed"`
	Percentage   float64 `json:"percentage"`
}

// ProgressResponse is the overall progress response
type ProgressResponse struct {
	TotalItems     int64                      `json:"total_items"`
	CompletedItems int64                      `json:"completed_items"`
	Percentage     float64                    `json:"percentage"`
	ByCategory     []CategoryProgressResponse `json:"by_category"`
}

// --- Categories ---

// ListCategories returns all checklist categories
// GET /api/v1/checklist/categories
func (h *ChecklistHandler) ListCategories(c *gin.Context) {
	var categories []models.ChecklistCategory
	if err := h.db.Find(&categories).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch categories"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"categories": categories, "total": len(categories)})
}

// --- Items ---

// ListItems returns checklist items, optionally filtered by category
// GET /api/v1/checklist/items
func (h *ChecklistHandler) ListItems(c *gin.Context) {
	query := h.db.Model(&models.ChecklistItem{})

	if catStr := c.Query("category_id"); catStr != "" {
		catID, err := strconv.ParseUint(catStr, 10, 32)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid category_id"})
			return
		}
		query = query.Where("category_id = ?", catID)
	}

	var items []models.ChecklistItem
	if err := query.Preload("Category").Find(&items).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch items"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": len(items)})
}

// GetItem returns a single checklist item
// GET /api/v1/checklist/items/:id
func (h *ChecklistHandler) GetItem(c *gin.Context) {
	id, err := parseID(c, "id")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid item ID"})
		return
	}

	var item models.ChecklistItem
	if err := h.db.Preload("Category").First(&item, id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "item not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch item"})
		return
	}
	c.JSON(http.StatusOK, item)
}

// CreateItem creates a custom checklist item for the authenticated user
// POST /api/v1/checklist/items
func (h *ChecklistHandler) CreateItem(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "not authenticated"})
		return
	}

	var req CreateItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	// Verify category exists
	var cat models.ChecklistCategory
	if err := h.db.First(&cat, req.CategoryID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusBadRequest, gin.H{"error": "category not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify category"})
		return
	}

	item := models.ChecklistItem{
		CategoryID:  req.CategoryID,
		UserID:      &userID,
		Title:       req.Title,
		Description: req.Description,
		IsCustom:    true,
	}

	if err := h.db.Create(&item).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create item"})
		return
	}

	item.Category = cat
	c.JSON(http.StatusCreated, item)
}

// --- Completions ---

// ListCompletions returns all completions for the authenticated user
// GET /api/v1/checklist/completions
func (h *ChecklistHandler) ListCompletions(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "not authenticated"})
		return
	}

	query := h.db.Where("user_id = ?", userID).Preload("Item").Preload("Country")

	if countryStr := c.Query("country_id"); countryStr != "" {
		cid, err := strconv.ParseUint(countryStr, 10, 32)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid country_id"})
			return
		}
		query = query.Where("country_id = ?", cid)
	}

	var completions []models.ChecklistCompletion
	if err := query.Order("completed_at DESC").Find(&completions).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch completions"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"completions": completions, "total": len(completions)})
}

// CreateCompletion marks a checklist item as complete for a country
// POST /api/v1/checklist/completions
func (h *ChecklistHandler) CreateCompletion(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "not authenticated"})
		return
	}

	var req CreateCompletionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	// Check for duplicate
	var existing models.ChecklistCompletion
	err := h.db.Where("user_id = ? AND item_id = ? AND country_id = ?", userID, req.ItemID, req.CountryID).
		First(&existing).Error
	if err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "item already completed for this country"})
		return
	}
	if err != gorm.ErrRecordNotFound {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to check for existing completion"})
		return
	}

	// Verify item exists
	var item models.ChecklistItem
	if err := h.db.First(&item, req.ItemID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusBadRequest, gin.H{"error": "checklist item not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify item"})
		return
	}

	// Verify country exists
	var country models.Country
	if err := h.db.First(&country, req.CountryID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusBadRequest, gin.H{"error": "country not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify country"})
		return
	}

	completion := models.ChecklistCompletion{
		UserID:    userID,
		ItemID:    req.ItemID,
		CountryID: req.CountryID,
	}

	if err := h.db.Create(&completion).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create completion"})
		return
	}

	completion.Item = item
	completion.Country = country

	// Auto-unlock awards after saving completion
	unlockAwards(h.db, userID, item.CategoryID)

	c.JSON(http.StatusCreated, completion)
}

// DeleteCompletion removes a completion (undo)
// DELETE /api/v1/checklist/completions/:id
func (h *ChecklistHandler) DeleteCompletion(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "not authenticated"})
		return
	}

	id, err := parseID(c, "id")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid completion ID"})
		return
	}

	var completion models.ChecklistCompletion
	if err := h.db.First(&completion, id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "completion not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch completion"})
		return
	}

	if completion.UserID != userID {
		c.JSON(http.StatusForbidden, gin.H{"error": "access denied"})
		return
	}

	if err := h.db.Delete(&completion).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete completion"})
		return
	}

	c.JSON(http.StatusNoContent, nil)
}

// --- Progress ---

// GetProgress returns the user's checklist progress, optionally scoped to a country
// GET /api/v1/checklist/progress
func (h *ChecklistHandler) GetProgress(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "not authenticated"})
		return
	}

	var countryID *uint
	if countryStr := c.Query("country_id"); countryStr != "" {
		cid, err := strconv.ParseUint(countryStr, 10, 32)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid country_id"})
			return
		}
		cidUint := uint(cid)
		countryID = &cidUint
	}

	var categories []models.ChecklistCategory
	if err := h.db.Find(&categories).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch categories"})
		return
	}

	var totalItems int64
	h.db.Model(&models.ChecklistItem{}).Count(&totalItems)

	completionQuery := h.db.Model(&models.ChecklistCompletion{}).Where("user_id = ?", userID)
	if countryID != nil {
		completionQuery = completionQuery.Where("country_id = ?", *countryID)
	}
	var totalCompleted int64
	completionQuery.Count(&totalCompleted)

	byCategory := make([]CategoryProgressResponse, 0, len(categories))
	for _, cat := range categories {
		var catTotal int64
		h.db.Model(&models.ChecklistItem{}).Where("category_id = ?", cat.ID).Count(&catTotal)

		completedQ := h.db.Model(&models.ChecklistCompletion{}).
			Joins("JOIN checklist_items ON checklist_items.id = checklist_completions.item_id").
			Where("checklist_completions.user_id = ? AND checklist_items.category_id = ?", userID, cat.ID)
		if countryID != nil {
			completedQ = completedQ.Where("checklist_completions.country_id = ?", *countryID)
		}
		var catCompleted int64
		completedQ.Count(&catCompleted)

		pct := 0.0
		if catTotal > 0 {
			pct = float64(catCompleted) / float64(catTotal) * 100
		}

		byCategory = append(byCategory, CategoryProgressResponse{
			CategoryID:   cat.ID,
			CategoryName: cat.Name,
			Total:        catTotal,
			Completed:    catCompleted,
			Percentage:   pct,
		})
	}

	overallPct := 0.0
	if totalItems > 0 {
		overallPct = float64(totalCompleted) / float64(totalItems) * 100
	}

	c.JSON(http.StatusOK, ProgressResponse{
		TotalItems:     totalItems,
		CompletedItems: totalCompleted,
		Percentage:     overallPct,
		ByCategory:     byCategory,
	})
}

// --- helpers ---

func parseID(c *gin.Context, param string) (uint, error) {
	idStr := c.Param(param)
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		return 0, err
	}
	return uint(id), nil
}
