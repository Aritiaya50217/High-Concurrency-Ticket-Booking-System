package model

type EventModel struct {
	ID          uint `gorm:"primaryKey;autoIncrement"`
	Name        string
	IsCancelled bool
	Seats       []SeatModel `gorm:"foreignKey:EventID"`
}

func (EventModel) TableName() string {
	return "events"
}
