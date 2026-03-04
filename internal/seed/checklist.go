package seed

import (
	"log"

	"globe-expedition-journal/internal/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Checklist seeds categories, predefined items, and award definitions
func Checklist(db *gorm.DB) error {
	if err := seedCategories(db); err != nil {
		return err
	}
	if err := seedChecklistItems(db); err != nil {
		return err
	}
	return seedAwards(db)
}

func seedCategories(db *gorm.DB) error {
	categories := []models.ChecklistCategory{
		{Name: "Cultural", Description: "Engage with local customs, arts, and traditions", Icon: "theater-masks"},
		{Name: "Nature", Description: "Explore natural landscapes, wildlife, and ecosystems", Icon: "leaf"},
		{Name: "Food", Description: "Taste local cuisine and culinary experiences", Icon: "utensils"},
		{Name: "Adventure", Description: "Physical activities and outdoor challenges", Icon: "mountain"},
		{Name: "History", Description: "Discover historical sites, museums, and heritage", Icon: "landmark"},
	}

	result := db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "name"}},
		DoUpdates: clause.AssignmentColumns([]string{"description", "icon"}),
	}).Create(&categories)

	if result.Error != nil {
		return result.Error
	}
	log.Printf("Seeded %d checklist categories", len(categories))
	return nil
}

func seedChecklistItems(db *gorm.DB) error {
	var categories []models.ChecklistCategory
	if err := db.Find(&categories).Error; err != nil {
		return err
	}

	catID := map[string]uint{}
	for _, c := range categories {
		catID[c.Name] = c.ID
	}

	items := []models.ChecklistItem{
		// Cultural (5 items)
		{CategoryID: catID["Cultural"], Title: "Attend a local festival or celebration", IsCustom: false},
		{CategoryID: catID["Cultural"], Title: "Visit a traditional market or bazaar", IsCustom: false},
		{CategoryID: catID["Cultural"], Title: "Watch a traditional dance or music performance", IsCustom: false},
		{CategoryID: catID["Cultural"], Title: "Learn 10 words in the local language", IsCustom: false},
		{CategoryID: catID["Cultural"], Title: "Visit a local place of worship", IsCustom: false},

		// Nature (5 items)
		{CategoryID: catID["Nature"], Title: "Spot a native animal in the wild", IsCustom: false},
		{CategoryID: catID["Nature"], Title: "Visit a national park or nature reserve", IsCustom: false},
		{CategoryID: catID["Nature"], Title: "Hike a local trail", IsCustom: false},
		{CategoryID: catID["Nature"], Title: "Identify three native plants", IsCustom: false},
		{CategoryID: catID["Nature"], Title: "Visit a natural landmark (waterfall, cave, canyon)", IsCustom: false},

		// Food (5 items)
		{CategoryID: catID["Food"], Title: "Try a traditional local dish", IsCustom: false},
		{CategoryID: catID["Food"], Title: "Visit a local street food market", IsCustom: false},
		{CategoryID: catID["Food"], Title: "Cook a recipe using local ingredients", IsCustom: false},
		{CategoryID: catID["Food"], Title: "Try a local sweet or dessert", IsCustom: false},
		{CategoryID: catID["Food"], Title: "Share a meal with a local family or host", IsCustom: false},

		// Adventure (4 items)
		{CategoryID: catID["Adventure"], Title: "Try an outdoor sport unique to the region", IsCustom: false},
		{CategoryID: catID["Adventure"], Title: "Swim in a natural body of water", IsCustom: false},
		{CategoryID: catID["Adventure"], Title: "Cycle or walk through a city", IsCustom: false},
		{CategoryID: catID["Adventure"], Title: "Climb to a high viewpoint", IsCustom: false},

		// History (5 items)
		{CategoryID: catID["History"], Title: "Visit a UNESCO World Heritage Site", IsCustom: false},
		{CategoryID: catID["History"], Title: "Tour a local history museum", IsCustom: false},
		{CategoryID: catID["History"], Title: "Find a monument or statue and learn its story", IsCustom: false},
		{CategoryID: catID["History"], Title: "Visit an ancient ruin or archaeological site", IsCustom: false},
		{CategoryID: catID["History"], Title: "Interview a local elder about their history", IsCustom: false},
	}

	// Upsert by title+category to stay idempotent
	for i := range items {
		var existing models.ChecklistItem
		err := db.Where("title = ? AND category_id = ? AND is_custom = false", items[i].Title, items[i].CategoryID).
			First(&existing).Error
		if err == nil {
			continue // already exists
		}
		if err := db.Create(&items[i]).Error; err != nil {
			return err
		}
	}

	log.Printf("Seeded %d predefined checklist items", len(items))
	return nil
}

func seedAwards(db *gorm.DB) error {
	var categories []models.ChecklistCategory
	if err := db.Find(&categories).Error; err != nil {
		return err
	}

	catID := map[string]uint{}
	for _, c := range categories {
		catID[c.Name] = c.ID
	}

	awards := []models.Award{
		{CategoryID: catID["Cultural"], Name: "Culture Seeker", Description: "Complete 3 Cultural activities", Icon: "star", RequiredCount: 3},
		{CategoryID: catID["Nature"], Name: "Nature Explorer", Description: "Complete 3 Nature activities", Icon: "leaf", RequiredCount: 3},
		{CategoryID: catID["Food"], Name: "Food Adventurer", Description: "Complete 3 Food activities", Icon: "utensils", RequiredCount: 3},
		{CategoryID: catID["Adventure"], Name: "Adventure Seeker", Description: "Complete 3 Adventure activities", Icon: "mountain", RequiredCount: 3},
		{CategoryID: catID["History"], Name: "History Hunter", Description: "Complete 3 History activities", Icon: "landmark", RequiredCount: 3},
	}

	result := db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "name"}},
		DoUpdates: clause.AssignmentColumns([]string{"description", "icon", "required_count"}),
	}).Create(&awards)

	if result.Error != nil {
		return result.Error
	}
	log.Printf("Seeded %d awards", len(awards))
	return nil
}
