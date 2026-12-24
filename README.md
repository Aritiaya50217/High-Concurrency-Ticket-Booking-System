# High-Concurrency Ticket Booking System

A backend-focused distributed ticket booking system built with **Go**, designed to demonstrate how to handle **high-concurrency seat reservations**, **distributed service communication**, **event-driven architecture**, and **reliable asynchronous processing**.

The project focuses on backend engineering concepts such as:

- High-concurrency seat reservation
- PostgreSQL row-level locking
- Optimistic locking
- gRPC communication
- Client-side load balancing
- Kafka event-driven architecture
- Transactional Outbox Pattern
- Outbox event claiming with `FOR UPDATE SKIP LOCKED`
- Inbox / idempotent event processing
- Docker Compose multi-instance deployment
- Unit, integration, and concurrency testing

---

## Architecture

```text
                         ┌─────────────────────┐
                         │       Client        │
                         └──────────┬──────────┘
                                    │
                                    │ REST
                                    ▼
                         ┌─────────────────────┐
                         │   Booking Service   │
                         │       :8081         │
                         └───────┬───────┬─────┘
                                 │       │
                       gRPC      │       │ gRPC
                                 │       │
                    ┌────────────┘       └─────────────┐
                    │                                  │
                    ▼                                  ▼
          ┌───────────────────┐              ┌───────────────────┐
          │  Event Service 1  │              │   User Service    │
          │     :50051        │              │      :50051       │
          └─────────┬─────────┘              └───────────────────┘
                    │
          ┌─────────┴─────────┐
          │   Round Robin     │
          │   Load Balancing  │
          └─────────┬─────────┘
                    │
        ┌───────────┼───────────┐
        ▼           ▼           ▼
┌─────────────┐ ┌─────────────┐ ┌─────────────┐
│ Event Svc 1 │ │ Event Svc 2 │ │ Event Svc 3 │
│   Worker    │ │   Worker    │ │   Worker    │
└──────┬──────┘ └──────┬──────┘ └──────┬──────┘
       │               │               │
       └───────────────┼───────────────┘
                       │
                       ▼
                ┌──────────────┐
                │  PostgreSQL  │
                └──────────────┘
                       │
                       │ Outbox
                       ▼
                ┌──────────────┐
                │    Kafka     │
                └──────────────┘
```

---

## Services

### Booking Service

Responsible for:

- Booking API
- Authentication context
- Calling Event Service through gRPC
- Calling User Service through gRPC
- Handling booking workflow

Main endpoint:

```text
POST /api/booking/create
```

---

### Event Service

Responsible for:

- Event management
- Seat reservation
- Concurrency control
- Transaction management
- Creating domain events
- Transactional Outbox
- Publishing events to Kafka
- Consuming events through Kafka

The Event Service is deployed as **3 instances**:

```text
event-service-1
event-service-2
event-service-3
```

Each instance runs its own Outbox Worker.

---

### User Service

Responsible for:

- User-related data
- User lookup through gRPC

---

# Key Backend Concepts

## 1. High-Concurrency Seat Reservation

The system is designed to prevent multiple users from successfully reserving the same seat concurrently.

The reservation flow uses PostgreSQL row-level locking:

```sql
SELECT *
FROM seats
WHERE event_id = ?
  AND id = ?
FOR UPDATE;
```

The database row is locked while the reservation transaction is executing.

Conceptually:

```text
Request A ──────┐
                │
                ▼
          SELECT FOR UPDATE
                │
                ▼
            Lock Seat
                │
                ▼
          Reserve Seat
                │
                ▼
            Commit
                │
                ▼
          Request B gets
          the updated row
```

This prevents two concurrent transactions from modifying the same seat at the same time.

---

## 2. Optimistic Locking

Seat records also contain a version field.

Example:

```text
version = 1
```

After a successful update:

```text
version = 2
```

The version is used to detect conflicting updates.

This provides an additional concurrency protection mechanism together with PostgreSQL row-level locking.

---

## 3. Transactional Outbox Pattern

The system does not publish Kafka events directly inside the business logic after committing the database transaction.

Instead, the business data and outbox event are written in the same database transaction.

```text
BEGIN TRANSACTION

    Update Seat
        │
        ▼
    Create Outbox Event

COMMIT
```

If the transaction fails:

```text
Seat update      → rollback
Outbox event     → rollback
```

If the transaction succeeds:

```text
Seat update      → committed
Outbox event     → committed
```

This prevents the situation where the database operation succeeds but the event is lost before it can be published.

---

# Outbox Processing

The Event Service runs an Outbox Worker periodically.

Multiple Event Service instances can run their own workers concurrently.

To prevent multiple workers from processing the same event, the worker claims rows using PostgreSQL:

```sql
FOR UPDATE SKIP LOCKED
```

The state transition is:

```text
published=false
processing=false
        │
        │ Claim
        ▼
published=false
processing=true
        │
        │ Kafka publish succeeds
        ▼
published=true
processing=false
```

### Claiming Events

The worker selects only events that are not published and not currently being processed:

```sql
WHERE published = false
  AND processing = false
```

Rows are locked using:

```sql
FOR UPDATE SKIP LOCKED
```

The selected rows are then marked:

```text
processing = true
```

inside the same database transaction.

This allows multiple workers to safely process different outbox events concurrently.

Example:

```text
Worker 1 ──────┐
               │
               ▼
        Claim Event #101
               │
        processing=true
               │
               ▼
             Kafka


Worker 2 ──────┐
               │
               ▼
        SKIP LOCKED
               │
               ▼
        Cannot claim #101
```

---

## Publish Failure Handling

If Kafka publishing fails:

```text
processing=true
       │
       │ Publish failed
       ▼
processing=false
```

The event becomes available for another processing attempt.

This provides **at-least-once delivery semantics**.

---

## Crash Window

There is still a possible crash window:

```text
Claim
  │
  ▼
Publish to Kafka
  │
  X
Worker crashes
  │
  ▼
MarkPublished was never executed
```

The event may therefore be published again when it is retried.

For this reason, consumers should be **idempotent**.

The project uses an Inbox / processed-event mechanism to help prevent duplicate event processing.

A future improvement would be adding a processing lease / timeout to automatically recover events that remain stuck in:

```text
processing=true
```

---

# Kafka

Kafka is used for asynchronous event communication.

Example domain event:

```text
seat.reserved
```

Example payload:

```json
{
  "id": "event-uuid",
  "event_id": 2,
  "seat_id": 15,
  "user_id": 1,
  "occurred_at": "2026-12-24T10:00:00Z"
}
```

The event is first stored in the Outbox table and later published by the Outbox Worker.

---

# gRPC Load Balancing

Booking Service communicates with multiple Event Service instances through gRPC.

The configured addresses are:

```text
event-service-1:50051
event-service-2:50051
event-service-3:50051
```

The gRPC client uses a custom static resolver together with:

```text
round_robin
```

Conceptually:

```text
Request 1 → Event Service 1
Request 2 → Event Service 2
Request 3 → Event Service 3
Request 4 → Event Service 1
Request 5 → Event Service 2
...
```

This allows multiple Event Service instances to receive traffic without requiring an external load balancer for this demonstration.

---

# Docker Compose

The system can be run locally using Docker Compose.

The Event Service is deployed as three instances:

```text
event-service-1
event-service-2
event-service-3
```

Host port mapping:

| Service | HTTP | gRPC |
|---|---:|---:|
| event-service-1 | `8082` | `50052` |
| event-service-2 | `8083` | `50053` |
| event-service-3 | `8084` | `50054` |

Inside the Docker network, the gRPC port remains:

```text
50051
```

Booking Service connects to:

```text
event-service-1:50051
event-service-2:50051
event-service-3:50051
```

---

# Project Structure

```text
High-Concurrency-Ticket-Booking-System/
│
├── booking-service/
│   ├── cmd/
│   ├── internal/
│   │   ├── application/
│   │   ├── domain/
│   │   ├── infrastructure/
│   │   └── interface/
│   ├── test/
│   └── Dockerfile
│
├── event-service/
│   ├── cmd/
│   ├── configs/
│   ├── internal/
│   │   ├── application/
│   │   ├── domain/
│   │   ├── infrastructure/
│   │   ├── interface/
│   │   └── worker/
│   ├── test/
│   │   ├── integration/
│   │   └── unit/
│   └── Dockerfile
│
├── user-service/
│   ├── cmd/
│   ├── internal/
│   └── Dockerfile
│
├── contracts/
│   └── event/
│       └── v1/
│
├── docker-compose.yml
└── README.md
```

---

# Technologies

## Backend

- Go
- Gin
- gRPC
- Protocol Buffers
- Clean Architecture
- Domain-Driven Design concepts

## Database

- PostgreSQL
- GORM

Concurrency mechanisms:

- `SELECT ... FOR UPDATE`
- `SKIP LOCKED`
- Optimistic locking
- Database transactions
- Unique constraints

## Messaging

- Apache Kafka
- Transactional Outbox Pattern
- Inbox / idempotent event processing

## Infrastructure

- Docker
- Docker Compose

## Testing

- Go testing package
- Testify
- Unit tests
- Integration tests
- Concurrent tests

---

# API Example

Create a booking:

```bash
curl --location 'http://localhost:8081/api/booking/create' \
--header 'Content-Type: application/json' \
--header 'Authorization: Bearer YOUR_JWT' \
--data '{
  "event_id": 2,
  "seat_id": 15
}'
```

Example response:

```json
{
  "message": "booking created successfully"
}
```

The exact response depends on the current API implementation.

---

# Testing

Run all tests:

```bash
go test ./...
```

Run tests with verbose output:

```bash
go test ./... -v
```

---

## Outbox Concurrency Test

The project includes an integration test that runs two concurrent workers attempting to claim the same outbox event.

Expected result:

```text
total claimed = 1
```

This verifies that `FOR UPDATE SKIP LOCKED` prevents multiple workers from claiming the same event.

Example:

```bash
go test ./test/integration/worker \
  -run TestOutboxRepository_ClaimUnpublished_Concurrent \
  -v
```

---

## gRPC Load Balancing Test

The project includes an integration test that starts multiple gRPC servers and verifies that requests are distributed across them.

Example result:

```text
requests:
server1=10
server2=10
server3=10
```

This verifies the configured round-robin load balancing.

---

## Concurrent Seat Reservation Test

The Event Service also contains concurrent reservation tests to verify that multiple requests attempting to reserve seats concurrently do not violate seat availability constraints.

The tests verify the behavior of:

```text
Row-level locking
        +
Optimistic locking
        +
Database transactions
```

---

# Running the Project

## 1. Start infrastructure

From the project root:

```bash
docker compose up -d
```

Check running containers:

```bash
docker compose ps
```

---

## 2. View Event Service logs

```bash
docker compose logs -f \
  event-service-1 \
  event-service-2 \
  event-service-3
```

The logs include the instance name, for example:

```text
[event-service-1] gRPC ReserveSeat called
[event-service-2] gRPC ReserveSeat called
[event-service-3] gRPC ReserveSeat called
```

This makes it possible to observe gRPC request distribution across instances.

---

## 3. Test Booking API

```bash
curl --location 'http://localhost:8081/api/booking/create' \
--header 'Content-Type: application/json' \
--header 'Authorization: Bearer YOUR_JWT' \
--data '{
  "event_id": 2,
  "seat_id": 15
}'
```

---

# Concurrent Request Example

To simulate multiple booking requests:

```bash
for seat in 15 16 17 18 19 20 21 22 23 24; do
  curl --silent --location \
    'http://localhost:8081/api/booking/create' \
    --header 'Content-Type: application/json' \
    --header 'Authorization: Bearer YOUR_JWT' \
    --data "{
      \"event_id\": 2,
      \"seat_id\": $seat
    }" &
done

wait
```

The requests run concurrently and can be used to observe:

- gRPC load balancing
- concurrent seat reservation
- database locking
- outbox creation
- Kafka publishing

---

# Observing Outbox State

The Outbox table contains:

```text
published
processing
published_at
```

Example query:

```sql
SELECT
    id,
    event_id,
    event_type,
    published,
    processing,
    published_at
FROM outbox_events
ORDER BY id DESC
LIMIT 20;
```

Successfully processed events should eventually look like:

```text
published = true
processing = false
published_at != NULL
```

---

# Design Goals

This project was built to demonstrate practical backend engineering rather than simply implementing CRUD APIs.

The main goals are:

### Concurrency

Prevent race conditions when multiple requests attempt to reserve seats simultaneously.

### Reliability

Persist events using the Outbox Pattern before publishing them asynchronously.

### Scalability

Run multiple Event Service instances and distribute gRPC requests using client-side round-robin load balancing.

### Consistency

Use database transactions to keep business state and outbox state consistent.

### Idempotency

Use Inbox / processed-event tracking to handle duplicate event delivery safely.

### Testability

Separate domain logic, application logic, infrastructure, and interfaces so that components can be tested independently.

---

# Current Limitations

This project intentionally focuses on backend concurrency and distributed-system fundamentals.

Current limitations include:

- No Kubernetes deployment yet
- No distributed tracing
- No dedicated monitoring stack in the deployment
- Outbox processing does not yet have an automatic stale-processing recovery mechanism
- Kafka delivery follows at-least-once semantics
- External production-grade load balancer is not included
- Authentication is simplified for portfolio demonstration

---

# Future Improvements

Potential future improvements:

- Add `processing_at` / lease-based recovery for stuck Outbox events
- Add Dead Letter Queue (DLQ)
- Add Kafka retry topics
- Add Prometheus metrics
- Add Grafana dashboards
- Add OpenTelemetry distributed tracing
- Add Kubernetes deployment
- Add horizontal autoscaling
- Add dedicated API Gateway
- Add automated load testing
- Add CI/CD pipeline

---

# What This Project Demonstrates

The project demonstrates practical implementation of:

```text
Go Backend
   │
   ├── Clean Architecture
   ├── DDD concepts
   ├── REST
   ├── gRPC
   ├── Client-side Load Balancing
   │
   ├── PostgreSQL
   │   ├── Transactions
   │   ├── Row-level Locking
   │   ├── SELECT FOR UPDATE
   │   ├── SKIP LOCKED
   │   └── Optimistic Locking
   │
   ├── Kafka
   │   ├── Event-driven Architecture
   │   ├── Transactional Outbox
   │   └── Inbox / Idempotency
   │
   ├── Docker Compose
   │
   └── Unit / Integration / Concurrency Tests
```

The main focus is demonstrating how a Go backend can be designed to handle **concurrent requests, distributed service communication, and reliable asynchronous event processing**.