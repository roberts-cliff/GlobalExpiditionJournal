package api

import (
	"net/http"

	"globe-expedition-journal/internal/middleware"
	"globe-expedition-journal/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// AwardsHandler handles awards-related API endpoints
type AwardsHandler struct {
	db *gorm.DB
}

// NewAwardsHandler creates a new awards handler
func NewAwardsHandler(db *gorm.DB) *AwardsHandler {
	return &AwardsHandler{db: db}
}

// AwardStatusResponse is an award annotated with earned status and progress
type AwardStatusResponse struct {
	models.Award
	Earned        bool   `json:"earned"`
	ProgressCount int64  `json:"progress_count"`
	EarnedAt      string `json:"earned_at,omitempty"`
}

// ListAwards returns all award definitions
// GET /api/v1/awards
func (h *AwardsHandler) ListAwards(c *gin.Context) {
	var awards []models.Award
	if err := h.db.Preload("Category").Find(&awards).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch awards"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"awards": awards, "total": len(awards)})
}

// ListEarnedAwards returns awards earned by the authenticated user
// GET /api/v1/awards/earned
func (h *AwardsHandler) ListEarnedAwards(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "not authenticated"})
		return
	}

	var earned []models.EarnedAward
	if err := h.db.Where("user_id = ?", userID).
		Preload("Award").Preload("Award.Category").
		Order("earned_at DESC").
		Find(&earned).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch earned awards"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"earned_awards": earned, "total": len(earned)})
}

// GetAwardStatus returns all awards with earned flag and progress count for the user
// GET /api/v1/awards/status
func (h *AwardsHandler) GetAwardStatus(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "not authenticated"})
		return
	}

	var awards []models.Award
	if err := h.db.Preload("Category").Find(&awards).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch awards"})
		return
	}

	// Index earned awards by award ID
	var earnedRecords []models.EarnedAward
	h.db.Where("user_id = ?", userID).Find(&earnedRecords)
	earnedMap := map[uint]models.EarnedAward{}
	for _, e := range earnedRecords {
		earnedMap[e.AwardID] = e
	}

	statuses := make([]AwardStatusResponse, 0, len(awards))
	for _, award := range awards {
		// Count completions for this category by the user
		var count int64
		h.db.Model(&models.ChecklistCompletion{}).
			Joins("JOIN checklist_items ON checklist_items.id = checklist_completions.item_id").
			Where("checklist_completions.user_id = ? AND checklist_items.category_id = ?", userID, award.CategoryID).
			Count(&count)

		status := AwardStatusResponse{
			Award:         award,
			Earned:        false,
			ProgressCount: count,
		}
		if ea, found := earnedMap[award.ID]; found {
			status.Earned = true
			status.EarnedAt = ea.EarnedAt.Format("2006-01-02T15:04:05Z07:00")
		}
		statuses = append(statuses, status)
	}

	c.JSON(http.StatusOK, gin.H{"award_status": statuses, "total": len(statuses)})
}

// unlockAwards checks if completing an item in categoryID unlocks any awards for userID.
// Called from checklist_handler.go after a completion is saved.
func unlockAwards(db *gorm.DB, userID uint, categoryID uint) {
	// Count how many unique items the user has completed in this category
	var completedCount int64
	db.Model(&models.ChecklistCompletion{}).
		Joins("JOIN checklist_items ON checklist_items.id = checklist_completions.item_id").
		Where("checklist_completions.user_id = ? AND checklist_items.category_id = ?", userID, categoryID).
		Count(&completedCount)

	// Find awards in this category whose threshold is now met
	var awards []models.Award
	db.Where("category_id = ? AND required_count <= ?", categoryID, completedCount).Find(&awards)

	for _, award := range awards {
		// Skip if already earned
		var existing models.EarnedAward
		err := db.Where("user_id = ? AND award_id = ?", userID, award.ID).First(&existing).Error
		if err == nil {
			continue // already earned
		}
		// Insert earned award
		db.Create(&models.EarnedAward{
			UserID:  userID,
			AwardID: award.ID,
		})
	}
}
