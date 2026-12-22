package usecase_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/application/usecase"
	"github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/domain/aggregate"
	"github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/domain/entity"
	"github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/domain/valueobject"
	"github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/test/mocks"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestCreateEventSuccess(t *testing.T) {
	repo := new(mocks.MockEventRepository)
	producer := new(mocks.MockEventProducer)

	name := "Concert"

	repo.On("Create", mock.Anything, mock.AnythingOfType("*aggregate.Event")).Return(nil)

	u := usecase.NewEventUsecase(repo, nil, producer)

	event, err := u.Create(context.Background(), name)

	require.NoError(t, err)
	require.NotNil(t, event)
	require.Equal(t, name, event.Name)

	repo.AssertExpectations(t)
}

func TestCreateEventRepositoryError(t *testing.T) {
	repo := new(mocks.MockEventRepository)
	producer := new(mocks.MockEventProducer)

	expectedErr := errors.New("database error")
	name := "Concert"

	repo.On("Create", mock.Anything, mock.AnythingOfType("*aggregate.Event")).Return(expectedErr)

	u := usecase.NewEventUsecase(repo, nil, producer)

	event, err := u.Create(context.Background(), name)

	require.ErrorIs(t, err, expectedErr)
	require.Nil(t, event)

	repo.AssertExpectations(t)
}

func TestReserveSeatSuccess(t *testing.T) {
	repo := new(mocks.MockEventRepository)
	producer := new(mocks.MockEventProducer)

	eventID := uint(1)
	seatID := uint(10)
	userID := uint(100)

	seat := &entity.Seat{
		ID:         seatID,
		EventID:    eventID,
		SeatNumber: "A1",
		Status:     valueobject.SeatAvailable,
		Version:    0,
	}

	repo.On("FindSeatByIDForUpdate", mock.Anything, eventID, seatID).Return(seat, nil)

	event := &aggregate.Event{
		ID:          eventID,
		Name:        "Concert",
		IsCancelled: false,
	}

	repo.On("FindEventByID", mock.Anything, eventID).Return(event, nil)

	repo.On("UpdateSeat", mock.Anything, seat).Return(nil)

	producer.On("Publish", mock.Anything, "seat.reserved", mock.Anything).Return(nil)

	repo.On("Transaction", mock.Anything, mock.Anything).Return(nil)

	u := usecase.NewEventUsecase(repo, nil, producer)

	err := u.ReserveSeat(context.Background(), eventID, seatID, userID)

	require.NoError(t, err)

	require.Equal(t, valueobject.SeatReserved, seat.Status)

	repo.AssertExpectations(t)
	producer.AssertExpectations(t)
}

func TestReserveSeatSeatRepositoryError(t *testing.T) {
	repo := new(mocks.MockEventRepository)
	producer := new(mocks.MockEventProducer)

	eventID := uint(1)
	seatID := uint(10)
	userID := uint(100)

	expectedErr := errors.New("seat not found")

	repo.On("FindSeatByIDForUpdate", mock.Anything, eventID, seatID).Return(nil, expectedErr)

	repo.On("Transaction", mock.Anything, mock.Anything).Return(nil)

	u := usecase.NewEventUsecase(repo, nil, producer)

	err := u.ReserveSeat(context.Background(), eventID, seatID, userID)

	require.ErrorIs(t, err, expectedErr)

	repo.AssertExpectations(t)

	producer.AssertNotCalled(t, "Publish", mock.Anything, mock.Anything, mock.Anything)
}

func TestReserveSeatSeatNotFound(t *testing.T) {
	repo := new(mocks.MockEventRepository)
	producer := new(mocks.MockEventProducer)

	eventID := uint(1)
	seatID := uint(999)
	userID := uint(100)

	repo.On("FindSeatByIDForUpdate", mock.Anything, eventID, seatID).Return(nil, aggregate.ErrSeatNotFound)

	repo.On("Transaction", mock.Anything, mock.Anything).Return(nil)

	u := usecase.NewEventUsecase(repo, nil, producer)

	err := u.ReserveSeat(context.Background(), eventID, seatID, userID)

	require.ErrorIs(t, err, aggregate.ErrSeatNotFound)

	repo.AssertExpectations(t)

	repo.AssertNotCalled(t, "UpdateSeat", mock.Anything, mock.Anything)
	producer.AssertNotCalled(t, "Publish", mock.Anything, mock.Anything, mock.Anything)
}

func TestReserveSeatAlreadyReserved(t *testing.T) {
	repo := new(mocks.MockEventRepository)
	producer := new(mocks.MockEventProducer)

	eventID := uint(1)
	seatID := uint(10)
	userID := uint(100)

	seat := &entity.Seat{
		ID:         seatID,
		EventID:    eventID,
		SeatNumber: "A1",
		Status:     valueobject.SeatReserved,
		Version:    0,
	}

	repo.On("FindSeatByIDForUpdate", mock.Anything, eventID, seatID).Return(seat, nil)

	event := &aggregate.Event{
		ID:          eventID,
		Name:        "Concert",
		IsCancelled: false,
	}

	repo.On("FindEventByID", mock.Anything, eventID).Return(event, nil)

	repo.On("Transaction", mock.Anything, mock.Anything).Return(nil)

	u := usecase.NewEventUsecase(repo, nil, producer)

	err := u.ReserveSeat(context.Background(), eventID, seatID, userID)

	require.ErrorIs(t, err, entity.ErrSeatNotAvailable)

	repo.AssertExpectations(t)
	repo.AssertNotCalled(t, "UpdateSeat", mock.Anything, mock.Anything)
	producer.AssertNotCalled(t, "Publish", mock.Anything, mock.Anything, mock.Anything)
}

func TestReserveSeatUpdateError(t *testing.T) {
	repo := new(mocks.MockEventRepository)
	producer := new(mocks.MockEventProducer)

	eventID := uint(1)
	seatID := uint(10)
	userID := uint(100)

	expectedErr := errors.New("update failed")

	seat := &entity.Seat{
		ID:         seatID,
		EventID:    eventID,
		SeatNumber: "A1",
		Status:     valueobject.SeatAvailable,
		Version:    0,
	}

	t.Logf("seat pointer=%p status=%q", seat, seat.Status)

	repo.On("FindSeatByIDForUpdate", mock.Anything, eventID, seatID).Return(seat, nil)

	event := &aggregate.Event{
		ID:          eventID,
		Name:        "Concert",
		IsCancelled: false,
	}

	repo.On("FindEventByID", mock.Anything, eventID).Return(event, nil)

	repo.On("UpdateSeat", mock.Anything, seat).Return(expectedErr)

	repo.On("Transaction", mock.Anything, mock.Anything).Return(nil)

	u := usecase.NewEventUsecase(repo, nil, producer)

	err := u.ReserveSeat(context.Background(), eventID, seatID, userID)

	t.Logf("after ReserveSeat: status=%q err=%v", seat.Status, err)

	require.ErrorIs(t, err, expectedErr)

	repo.AssertExpectations(t)

	producer.AssertNotCalled(t, "Publish", mock.Anything, mock.Anything, mock.Anything)
}

func TestReserveSeatPublishError(t *testing.T) {
	repo := new(mocks.MockEventRepository)
	producer := new(mocks.MockEventProducer)

	eventID := uint(1)
	seatID := uint(10)
	userID := uint(100)

	expectedErr := errors.New("publish failed")

	seat := &entity.Seat{
		ID:         seatID,
		EventID:    eventID,
		SeatNumber: "A1",
		Status:     valueobject.SeatAvailable,
		Version:    0,
	}

	repo.On("FindSeatByIDForUpdate", mock.Anything, eventID, seatID).Return(seat, nil)

	event := &aggregate.Event{
		ID:          eventID,
		Name:        "Concert",
		IsCancelled: false,
	}

	repo.On("FindEventByID", mock.Anything, eventID).Return(event, nil)

	repo.On("UpdateSeat", mock.Anything, seat).Return(nil)

	producer.On("Publish", mock.Anything, "seat.reserved", mock.Anything).Return(expectedErr)

	repo.On("Transaction", mock.Anything, mock.Anything).Return(nil)

	u := usecase.NewEventUsecase(repo, nil, producer)

	err := u.ReserveSeat(context.Background(), eventID, seatID, userID)

	require.ErrorIs(t, err, expectedErr)

	require.Equal(t, valueobject.SeatReserved, seat.Status)

	repo.AssertExpectations(t)

	producer.AssertExpectations(t)
}

func TestReserveSeatEventCancelled(t *testing.T) {
	repo := new(mocks.MockEventRepository)
	producer := new(mocks.MockEventProducer)

	eventID := uint(1)
	seatID := uint(10)
	userID := uint(100)

	seat := &entity.Seat{
		ID:         seatID,
		EventID:    eventID,
		SeatNumber: "A1",
		Status:     valueobject.SeatAvailable,
		Version:    0,
	}

	event := &aggregate.Event{
		ID:          eventID,
		Name:        "Concert",
		IsCancelled: true,
	}

	repo.On(
		"FindSeatByIDForUpdate",
		mock.Anything,
		eventID,
		seatID,
	).Return(seat, nil)

	repo.On(
		"FindEventByID",
		mock.Anything,
		eventID,
	).Return(event, nil)

	repo.On("Transaction", mock.Anything, mock.Anything).Return(nil)

	u := usecase.NewEventUsecase(repo, nil, producer)

	err := u.ReserveSeat(
		context.Background(),
		eventID,
		seatID,
		userID,
	)

	require.ErrorIs(t, err, aggregate.ErrEventCancelled)

	require.Equal(
		t,
		valueobject.SeatAvailable,
		seat.Status,
	)

	repo.AssertNotCalled(
		t,
		"UpdateSeat",
		mock.Anything,
		mock.Anything,
	)

	producer.AssertNotCalled(
		t,
		"Publish",
		mock.Anything,
		mock.Anything,
		mock.Anything,
	)

	repo.AssertExpectations(t)
}
