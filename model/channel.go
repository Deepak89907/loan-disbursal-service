package model

type Channel struct {
	ID          uint    `json:"id" gorm:"primaryKey;autoIncrement"`
	Name        string  `json:"name" gorm:"uniqueIndex;type:varchar(20);not null"`
	MaxLimit    float64 `json:"max_limit" gorm:"not null"`
	SuccessRate float64 `json:"success_rate" gorm:"not null"`
	Cost        float64 `json:"cost" gorm:"not null"`
	IsActive    bool    `json:"is_active" gorm:"default:true"`
}

func (Channel) TableName() string {
	return "channels"
}
