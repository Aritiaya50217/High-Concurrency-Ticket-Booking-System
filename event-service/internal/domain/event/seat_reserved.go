package event

import (
	"time"

	"github.com/google/uuid"
)

type SeatReserved struct {
	ID         string    `json:"id"`
	EventID    uint      `json:"event_id"`
	SeatID     uint      `json:"seat_id"`
	UserID     uint      `json:"user_id"`
	OccurredAt time.Time `json:"occurred_at"`
}

func NewSeatReserved(eventID, seatID, userID uint) *SeatReserved {
	return &SeatReserved{ID: uuid.NewString(), EventID: eventID, SeatID: seatID, UserID: userID, OccurredAt: time.Now()}
}
