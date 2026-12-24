# High-Concurrency Ticket Booking System

A backend-focused distributed ticket booking system built with **Go**, designed to demonstrate **high-concurrency seat reservation**, **distributed service communication**, **event-driven architecture**, **reliable asynchronous processing**, and **application observability**.

The project focuses on practical backend engineering concepts including:

- High-concurrency seat reservation
- PostgreSQL transactions and row-level locking
- `SELECT ... FOR UPDATE`
- Optimistic locking
- gRPC service-to-service communication
- Client-side gRPC round-robin load balancing
- Apache Kafka event-driven architecture
- Transactional Outbox Pattern
- Outbox event claiming with `FOR UPDATE SKIP LOCKED`
- Inbox / idempotent event processing
- Booking expiration workflow
- Docker Compose multi-instance deployment
- Prometheus metrics
- Grafana dashboards
- Unit, integration, and concurrency testing
- CI/CD with GitHub Actions

---

## Architecture

```text
                              ┌───────────────────┐
                              │      Client       │
                              └─────────┬─────────┘
                                        │
                                       REST
                                        │
                                        ▼
                              ┌───────────────────┐
                              │  Booking Service  │
                              │      :8081        │
                              └───────┬─────┬─────┘
                                      │     │
                              gRPC    │     │    gRPC
                                      │     │
                       ┌──────────────┘     └──────────────┐
                       │                                   │
                       ▼                                   ▼
             ┌───────────────────┐               ┌───────────────────┐
             │   Event Service    │               │    User Service   │
             │   round_robin      │               │      :50051       │
             └─────────┬─────────┘               └───────────────────┘
                       │
             ┌─────────┼─────────┐
             ▼         ▼         ▼
       ┌──────────┐ ┌──────────┐ ┌──────────┐
       │ Event Svc│ │ Event Svc│ │ Event Svc│
       │    #1    │ │    #2    │ │    #3    │
       └────┬─────┘ └────┬─────┘ └────┬─────┘
            │            │            │
            └────────────┼────────────┘
                         │
                         ▼
                 ┌───────────────┐
                 │   PostgreSQL  │
                 └───────┬───────┘
                         │
                    Transactional
                       Outbox
                         │
                         ▼
                 ┌───────────────┐
                 │     Kafka     │
                 └───────┬───────┘
                         │
                         ▼
                  Event Consumers


        ┌──────────────────────────────────────┐
        │            Observability             │
        │                                      │
        │  Services → Prometheus → Grafana     │
        └──────────────────────────────────────┘
```

---

# Services

## Booking Service

Responsible for:

- Booking API
- JWT authentication context
- Booking workflow
- Calling Event Service through gRPC
- Calling User Service through gRPC
- Booking expiration
- Booking domain events
- Kafka consumers and producers
- Booking metrics

Main endpoint:

```text
POST /api/booking/create
```

---

## Event Service

Responsible for:

- Event management
- Seat reservation
- Seat state management
- Concurrency control
- Database transactions
- Domain events
- Transactional Outbox
- Kafka publishing
- Kafka consumers
- Inbox / processed-event tracking
- Event and seat metrics

The Event Service is deployed as **3 instances**:

```text
event-service-1
event-service-2
event-service-3
```

Each instance runs its own Outbox Worker.

---

## User Service

Responsible for:

- User management
- User lookup
- User-related data
- gRPC communication
- User metrics

---

# Key Backend Concepts

## 1. High-Concurrency Seat Reservation

The system is designed to prevent multiple concurrent requests from successfully reserving the same seat.

Seat reservation uses a database transaction with PostgreSQL row-level locking.

```sql
SELECT *
FROM seats
WHERE event_id = ?
  AND id = ?
FOR UPDATE;
```

The seat row is locked while the transaction is executing.

Conceptually:

```text
Request A
    │
    ▼
BEGIN TRANSACTION
    │
    ▼
SELECT FOR UPDATE
    │
    ▼
Lock Seat
    │
    ▼
Check Seat Status
    │
    ▼
Reserve Seat
    │
    ▼
Create Outbox Event
    │
    ▼
COMMIT
```

A concurrent request attempting to reserve the same seat must wait until the first transaction completes.

This protects the seat state from concurrent modifications.

---

# 2. Optimistic Locking

Seat records also use a version field.

Example:

```text
version = 1
```

After a successful update:

```text
version = 2
```

The version is used to detect conflicting updates.

The project therefore demonstrates both:

```text
Pessimistic Locking
        +
Optimistic Locking
```

with database transactions providing the consistency boundary.

---

# 3. Transactional Outbox Pattern

Business state and the corresponding Outbox Event are persisted within the same database transaction.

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

The Outbox Worker then publishes the persisted event asynchronously to Kafka.

This separates the database transaction from asynchronous message publishing while ensuring the event is persisted together with the business state.

---

# 4. Multi-Instance Outbox Processing

Each Event Service instance runs its own Outbox Worker.

Without an event claiming mechanism, multiple workers could read the same unpublished event:

```text
Worker 1 ──┐
           │
Worker 2 ──┼──> Read Event #101
           │
Worker 3 ──┘
```

The project prevents this using PostgreSQL:

```sql
FOR UPDATE SKIP LOCKED
```

together with a `processing` state.

---

## Outbox State Transition

```text
published=false
processing=false
        │
        │ Claim
        ▼
published=false
processing=true
        │
        │ Publish to Kafka
        ▼
published=true
processing=false
```

The worker selects only events where:

```sql
WHERE published = false
  AND processing = false
```

and claims them using:

```sql
FOR UPDATE SKIP LOCKED
```

The selected rows are then marked:

```text
processing = true
```

inside the same database transaction.

This allows multiple workers to process different events concurrently without claiming the same event.

---

## Example

```text
Worker 1
   │
   ▼
Claim Event #101
   │
processing=true
   │
   ▼
Publish to Kafka


Worker 2
   │
   ▼
SKIP LOCKED
   │
   ▼
Cannot claim Event #101
```

---

# 5. Outbox Failure Handling

If Kafka publishing fails:

```text
processing=true
       │
       │ Kafka publish failed
       ▼
processing=false
```

The event is released so that it can be processed again.

This provides **at-least-once delivery semantics**.

---

# 6. Outbox Crash Window

There is still a possible failure window between Kafka publishing and updating the Outbox record:

```text
Claim Event
    │
    ▼
Publish to Kafka
    │
    X
Worker crashes
    │
    ▼
MarkPublished was not executed
```

The event may therefore be published again during a later retry.

This is an expected characteristic of an at-least-once Outbox implementation.

Consumers should therefore be idempotent.

The Event Service includes an Inbox / processed-event mechanism to prevent already-processed events from being handled repeatedly.

---

# 7. Inbox / Idempotent Event Processing

The Event Service uses a processed-event store to track events that have already been handled.

Conceptually:

```text
Kafka Event
    │
    ▼
Check processed_events
    │
    ├── Already exists → Ignore
    │
    └── Not found
          │
          ▼
      Process Event
          │
          ▼
    Store Event ID
```

This helps protect consumers from duplicate event delivery.

---

# 8. Booking Expiration

The Booking Service contains a dedicated expiration worker.

The worker handles bookings that have reached their expiration time and performs the required booking state transition and related event processing.

This allows time-based booking workflows to run asynchronously without requiring an API request to trigger expiration.

---

# Kafka

Apache Kafka is used for asynchronous event communication between services.

The project contains domain events such as:

```text
booking.created
booking.confirmed
booking.cancelled
booking.expired
seat.reserved
seat.released
```

The exact event flow depends on the workflow between Booking Service and Event Service.

Example event payload:

```json
{
  "id": "event-uuid",
  "event_id": 2,
  "seat_id": 15,
  "user_id": 1,
  "occurred_at": "2026-12-24T10:00:00Z"
}
```

The event is persisted to the Outbox table first and published asynchronously by an Outbox Worker.

---

# gRPC Load Balancing

Booking Service communicates with multiple Event Service instances through gRPC.

Configured addresses inside Docker:

```text
event-service-1:50051
event-service-2:50051
event-service-3:50051
```

The gRPC client uses:

- Custom static resolver
- `round_robin` load-balancing policy

Conceptually:

```text
Request 1 → Event Service 1
Request 2 → Event Service 2
Request 3 → Event Service 3
Request 4 → Event Service 1
Request 5 → Event Service 2
...
```

The project includes an integration test that verifies requests are distributed across multiple Event Service instances.

---

# Observability

The project includes application metrics using **Prometheus** and dashboards using **Grafana**.

## Prometheus

Services expose metrics for areas including:

- HTTP requests
- Database operations
- Kafka operations
- Booking operations
- Event operations

Prometheus configuration:

```text
prometheus.yml
```

---

## Grafana

Grafana dashboards are included for Booking Service and Event Service.

```text
monitoring/
└── grafana/
    ├── dashboards/
    │   ├── booking.json
    │   └── event.json
    └── provisioning/
        ├── dashboards/
        └── datasources/
```

---

# Docker Compose

The local environment uses Docker Compose.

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

Inside the Docker network, each Event Service listens on:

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
│   ├── configs/
│   ├── internal/
│   │   ├── application/
│   │   ├── domain/
│   │   ├── infrastructure/
│   │   ├── interface/
│   │   └── worker/
│   ├── migrations/
│   ├── pkg/
│   ├── test/
│   └── Dockerfile
│
├── event-service/
│   ├── cmd/
│   ├── configs/
│   ├── internal/
│   │   ├── application/
│   │   ├── domain/
│   │   ├── grpc/
│   │   ├── infrastructure/
│   │   ├── interface/
│   │   └── worker/
│   ├── migrations/
│   ├── test/
│   └── Dockerfile
│
├── user-service/
│   ├── cmd/
│   ├── configs/
│   ├── internal/
│   │   ├── application/
│   │   ├── domain/
│   │   ├── grpc/
│   │   ├── infrastructure/
│   │   └── interface/
│   ├── migrations/
│   ├── test/
│   └── Dockerfile
│
├── contracts/
│   ├── event/
│   │   └── v1/
│   └── user/
│       └── v1/
│
├── monitoring/
│   └── grafana/
│
├── init-db/
│   └── init.sql
│
├── docker-compose.yml
├── prometheus.yml
├── Makefile
├── command.txt
├── go.mod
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

- Database transactions
- `SELECT ... FOR UPDATE`
- `SKIP LOCKED`
- Optimistic locking
- Unique constraints

## Messaging

- Apache Kafka
- Transactional Outbox Pattern
- Inbox / idempotent event processing

## Infrastructure

- Docker
- Docker Compose

## Observability

- Prometheus
- Grafana

## Testing

- Go testing package
- Testify
- Unit tests
- Integration tests
- Concurrent tests

## CI/CD

- GitHub Actions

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

---

# Running the Project

## 1. Start the system

Run from the project root:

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

The logs include the instance name:

```text
[event-service-1] gRPC ReserveSeat called
[event-service-2] gRPC ReserveSeat called
[event-service-3] gRPC ReserveSeat called
```

This makes it possible to observe round-robin request distribution.

---

## 3. Test the Booking API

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

To simulate concurrent booking requests:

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

This can be used to observe:

- gRPC load balancing
- Concurrent seat reservation
- PostgreSQL locking
- Outbox creation
- Kafka publishing
- Application metrics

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

Successfully processed events should eventually reach:

```text
published = true
processing = false
published_at != NULL
```

---

# Testing

Run all Go tests:

```bash
go test ./...
```

Run tests with verbose output:

```bash
go test ./... -v
```

---

## Outbox Concurrency Test

The Event Service includes an integration test where two workers concurrently attempt to claim the same Outbox event.

Example:

```bash
go test ./test/integration/worker \
  -run TestOutboxRepository_ClaimUnpublished_Concurrent \
  -v
```

Expected behavior:

```text
total claimed = 1
```

This verifies that concurrent workers cannot claim the same event.

---

## gRPC Load Balancing Test

The Booking Service includes an integration test that starts multiple gRPC servers and verifies request distribution.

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

The Event Service includes integration tests for concurrent seat reservation.

The tests cover the interaction between:

```text
Row-level locking
        +
Optimistic locking
        +
Database transactions
```

to ensure concurrent reservation requests do not violate seat availability.

---

# CI/CD

The project uses **GitHub Actions** for CI/CD.

The pipeline automatically validates changes through the configured workflow when code is pushed or submitted through pull requests.

The CI/CD process includes automated project validation such as:

```text
Push / Pull Request
        │
        ▼
   GitHub Actions
        │
        ├── Build
        ├── Test
        └── Validation
```

---

# Design Goals

This project focuses on practical backend engineering rather than simply implementing CRUD APIs.

## Concurrency

Prevent race conditions when multiple requests attempt to reserve the same seat.

## Reliability

Persist domain events using the Transactional Outbox Pattern before asynchronous Kafka publishing.

## Scalability

Run multiple Event Service instances and distribute gRPC requests using client-side round-robin load balancing.

## Consistency

Use database transactions to keep business state and Outbox state consistent.

## Idempotency

Use Inbox / processed-event tracking to safely handle duplicate event delivery.

## Observability

Expose application metrics through Prometheus and visualize them using Grafana.

## Testability

Separate domain, application, infrastructure, interface, and worker responsibilities so that components can be tested independently.

---

# Current Limitations

The project currently has the following limitations:

- Outbox processing does not yet have automatic stale-processing recovery
- A worker crash after Kafka publish but before `MarkPublished` can result in duplicate event publication
- Kafka delivery therefore follows at-least-once semantics
- No distributed tracing / OpenTelemetry yet
- No Kubernetes deployment yet
- No external production-grade load balancer is required for the local Docker Compose demonstration

---

# Future Improvements

Potential future improvements include:

- Add `processing_at` / lease-based recovery for stuck Outbox events
- Add Dead Letter Queue (DLQ)
- Add Kafka retry topics
- Add OpenTelemetry distributed tracing
- Add Kubernetes deployment
- Add horizontal autoscaling
- Add API Gateway
- Add automated load testing
- Improve production deployment and security configuration

---

# What This Project Demonstrates

```text
Go Backend
│
├── Clean Architecture
├── DDD Concepts
├── REST API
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
├── Apache Kafka
│   ├── Event-driven Architecture
│   ├── Transactional Outbox
│   ├── Inbox / Idempotency
│   └── Asynchronous Processing
│
├── Distributed Services
│   ├── Booking Service
│   ├── Event Service
│   └── User Service
│
├── Observability
│   ├── Prometheus
│   └── Grafana
│
├── Infrastructure
│   ├── Docker
│   └── Docker Compose
│
└── Engineering Practices
    ├── Unit Testing
    ├── Integration Testing
    ├── Concurrency Testing
    └── CI/CD
```

The main focus of this project is demonstrating how a Go backend can handle **concurrent requests, distributed service communication, reliable asynchronous event processing, and observable multi-instance service deployment**.