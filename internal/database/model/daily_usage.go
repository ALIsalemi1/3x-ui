package model

// DailyUsage follows the traffic row, not a reusable email or an inbound.
type DailyUsage struct {
	TrafficID int    `gorm:"primaryKey;autoIncrement:false" json:"-"`
	Day       string `gorm:"primaryKey;size:10;index" json:"day"`
	Up        int64  `json:"up"`
	Down      int64  `json:"down"`
}
