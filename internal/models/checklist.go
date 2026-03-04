package models

import (
	"time"

	"gorm.io/gorm"
)

// ChecklistCategory represents a category of travel activity checklist items
type ChecklistCategory struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Name        string    `gorm:"size:100;not null;uniqueIndex" json:"name"`
	Description string    `gorm:"type:text" json:"description,omitempty"`
	Icon        string    `gorm:"size:100" json:"icon,omitempty"`
	CreatedAt   time.Time `json:"created_at"`

	// Relationships
	Items  []ChecklistItem `gorm:"foreignKey:CategoryID" json:"items,omitempty"`
	Awards []Award         `gorm:"foreignKey:CategoryID" json:"awards,omitempty"`
}

// TableName specifies the table name for ChecklistCategory
func (ChecklistCategory) TableName() string {
	return "checklist_categories"
}

// ChecklistItem represents a travel activity that can be completed
type ChecklistItem struct {
	ID          uint           `gorm:"primaryKey" json:"id"`
	CategoryID  uint           `gorm:"not null;index" json:"category_id"`
	UserID      *uint          `gorm:"index" json:"user_id,omitempty"` // nil = predefined, set = custom
	Title       string         `gorm:"size:255;not null" json:"title"`
	Description string         `gorm:"type:text" json:"description,omitempty"`
	IsCustom    bool           `gorm:"not null;default:false" json:"is_custom"`
	CreatedAt   time.Time      `json:"created_at"`
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`

	// Relationships
	Category ChecklistCategory `gorm:"foreignKey:CategoryID" json:"category,omitempty"`
	User     *User             `gorm:"foreignKey:UserID" json:"user,omitempty"`
}

// TableName specifies the table name for ChecklistItem
func (ChecklistItem) TableName() string {
	return "checklist_items"
}

// BeforeCreate hook to set timestamps
func (c *ChecklistItem) BeforeCreate(tx *gorm.DB) error {
	if c.CreatedAt.IsZero() {
		c.CreatedAt = time.Now()
	}
	return nil
}

// ChecklistCompletion records that a user completed a checklist item for a country
type ChecklistCompletion struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	UserID      uint      `gorm:"not null;index" json:"user_id"`
	ItemID      uint      `gorm:"not null;index" json:"item_id"`
	CountryID   uint      `gorm:"not null;index" json:"country_id"`
	CompletedAt time.Time `gorm:"not null" json:"completed_at"`
	CreatedAt   time.Time `json:"created_at"`

	// Relationships
	User    User          `gorm:"foreignKey:UserID" json:"user,omitempty"`
	Item    ChecklistItem `gorm:"foreignKey:ItemID" json:"item,omitempty"`
	Country Country       `gorm:"foreignKey:CountryID" json:"country,omitempty"`
}

// TableName specifies the table name for ChecklistCompletion
func (ChecklistCompletion) TableName() string {
	return "checklist_completions"
}

// BeforeCreate hook to set timestamps
func (c *ChecklistCompletion) BeforeCreate(tx *gorm.DB) error {
	now := time.Now()
	if c.CompletedAt.IsZero() {
		c.CompletedAt = now
	}
	if c.CreatedAt.IsZero() {
		c.CreatedAt = now
	}
	return nil
}

// Award represents a badge/achievement that can be earned
type Award struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	CategoryID    uint      `gorm:"not null;index" json:"category_id"`
	Name          string    `gorm:"size:100;not null;uniqueIndex" json:"name"`
	Description   string    `gorm:"type:text" json:"description,omitempty"`
	Icon          string    `gorm:"size:100" json:"icon,omitempty"`
	RequiredCount int       `gorm:"not null;default:1" json:"required_count"`
	CreatedAt     time.Time `json:"created_at"`

	// Relationships
	Category ChecklistCategory `gorm:"foreignKey:CategoryID" json:"category,omitempty"`
}

// TableName specifies the table name for Award
func (Award) TableName() string {
	return "awards"
}

// EarnedAward records when a user has unlocked an award
type EarnedAward struct {
	ID       uint      `gorm:"primaryKey" json:"id"`
	UserID   uint      `gorm:"not null;index" json:"user_id"`
	AwardID  uint      `gorm:"not null;index" json:"award_id"`
	EarnedAt time.Time `gorm:"not null" json:"earned_at"`

	// Relationships
	User  User  `gorm:"foreignKey:UserID" json:"user,omitempty"`
	Award Award `gorm:"foreignKey:AwardID" json:"award,omitempty"`
}

// TableName specifies the table name for EarnedAward
func (EarnedAward) TableName() string {
	return "earned_awards"
}

// BeforeCreate hook to set timestamp
func (e *EarnedAward) BeforeCreate(tx *gorm.DB) error {
	if e.EarnedAt.IsZero() {
		e.EarnedAt = time.Now()
	}
	return nil
}
