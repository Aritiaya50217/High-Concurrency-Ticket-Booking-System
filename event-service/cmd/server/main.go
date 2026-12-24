package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"time"

	"github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/infrastructure/metrics"

	"github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/application/usecase"
	"github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/infrastructure/config"
	"github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/infrastructure/database"
	kafkaInfra "github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/infrastructure/kafka"
	"github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/infrastructure/security"
	"github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/interface/handler"
	"github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/interface/router"
	"github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/worker"
	"github.com/joho/godotenv"

	eventpb "github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/contracts/event/v1"
	eventgrpc "github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/grpc"
	infraRepo "github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/infrastructure/repository"
	grpcserver "google.golang.org/grpc"
)

func main() {

	envPath := os.Getenv("ENV_PATH")
	if envPath == "" {
		envPath = ".env"
	}
	_ = godotenv.Load(envPath)

	// โหลด config
	configPath := os.Getenv("CONFIG_PATH")
	if configPath == "" {
		configPath = "configs/config.yaml"
	}

	cfg, err := config.LoadConfig(configPath)
	if err != nil {
		log.Fatal(err)
	}

	metrics.Register()

	log.Println("App Port:", cfg.App.Port)

	jwtService := security.NewJWTService(cfg.JWT.Secret, cfg.JWTExpireDuration())

	// ----------------------------
	// Database
	// ----------------------------
	db, err := database.NewPostgresDB(cfg)
	if err != nil {
		log.Fatal(err)
	}

	eventRepo := infraRepo.NewEventRepository(db)

	inboxRepo := infraRepo.NewInboxRepository(db)

	outboxRepo := infraRepo.NewOutboxRepository(db)

	seatUsecase := usecase.NewSeatUsecase(eventRepo)

	producer := kafkaInfra.NewProducer(cfg.Kafka.Brokers, "seat-events")

	eventProducerRepo := infraRepo.NewEventProducerRepository(producer)

	outboxWorker := worker.NewOutboxWorker(
		outboxRepo,
		eventProducerRepo,
	)

	go outboxWorker.Run(context.Background(), 1*time.Second)

	log.Println("Outbox worker started")

	eventUsecase := usecase.NewEventUsecase(eventRepo, inboxRepo, eventProducerRepo)

	// gRPC
	eventGRPCServer := eventgrpc.NewEventServer(eventUsecase, cfg.App.Name)

	eventHandler := handler.NewEventHandler(eventUsecase, seatUsecase)

	// ----------------
	// Kafka Consumer
	// ----------------
	consumer := kafkaInfra.NewConsumer(
		cfg.Kafka.Brokers,
		"booking-events",
		"event-service",
	)

	bookingCosumer := worker.NewBookingCreatedConsumer(consumer, eventUsecase, inboxRepo)

	go bookingCosumer.Start()

	log.Println("Kafka consumer started")

	// gRPC listener
	grpcListener, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.GRPC.Port))
	if err != nil {
		log.Fatal(err)
	}
	grpcServer := grpcserver.NewServer()

	eventpb.RegisterEventServiceServer(grpcServer, eventGRPCServer)

	go func() {
		log.Printf("Event gRPC server running on :%d", cfg.GRPC.Port)
		if err := grpcServer.Serve(grpcListener); err != nil {
			log.Fatal(err)
		}
	}()

	r := router.SetRouter(eventHandler, jwtService)

	// ----------------------------
	// Run server
	// ----------------------------
	log.Println("Server running...")
	if err := r.Run(fmt.Sprintf(":%d", cfg.App.Port)); err != nil {
		log.Fatal(err)
	}
}
