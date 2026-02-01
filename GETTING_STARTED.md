# Быстрый старт с commitplan + PostgreSQL

Пошаговое руководство для использования commitplan с PostgreSQL в вашем проекте.

## Установка

```bash
go get github.com/MediStatTech/commitplan
go get github.com/lib/pq  # или используйте pgx, sqlx
```

## Шаг 1: Определите Store Keys

Создайте файл с константами для ваших баз данных:

```go
// internal/stores/keys.go
package stores

const (
    StoreUsers int = iota
    StoreOrders
    StorePayments
    StoreNotifications
)
```

## Шаг 2: Инициализируйте Committer

Создайте файл для настройки commitplan (один раз при старте приложения):

```go
// internal/commitplan/setup.go
package commitplan

import (
    "database/sql"

    cp "github.com/MediStatTech/commitplan"
    "github.com/MediStatTech/commitplan/drivers/postgres"
    "yourproject/internal/stores"
)

func NewCommitter(usersDB, ordersDB, paymentsDB *sql.DB) *cp.Facade {
    return cp.NewCommitter(
        cp.WithStoreTyped(stores.StoreUsers, postgres.NewPostgresStore(stores.StoreUsers, usersDB)),
        cp.WithStoreTyped(stores.StoreOrders, postgres.NewPostgresStore(stores.StoreOrders, ordersDB)),
        cp.WithStoreTyped(stores.StorePayments, postgres.NewPostgresStore(stores.StorePayments, paymentsDB)),
        cp.WithParallelism(8),
        cp.WithDrainAfterApply(),
    )
}
```

## Шаг 3: Создайте Репозитории

Репозитории **возвращают мутации**, а не выполняют SQL напрямую:

```go
// internal/repository/user_repository.go
package repository

import "github.com/MediStatTech/commitplan/drivers/postgres"

type UserRepository struct{}

func NewUserRepository() *UserRepository {
    return &UserRepository{}
}

// CreateUser возвращает мутацию, не выполняет её
func (r *UserRepository) CreateUser(name, email string) *postgres.Mutation {
    return postgres.NewMutation(
        `INSERT INTO users (name, email, created_at)
         VALUES ($1, $2, NOW())
         RETURNING id`,
        name, email,
    )
}

func (r *UserRepository) UpdateBalance(userID int, delta float64) *postgres.Mutation {
    return postgres.NewMutation(
        `UPDATE users
         SET balance = balance + $1, updated_at = NOW()
         WHERE id = $2`,
        delta, userID,
    )
}

func (r *UserRepository) DeactivateUser(userID int) *postgres.Mutation {
    return postgres.NewMutation(
        `UPDATE users
         SET active = false, updated_at = NOW()
         WHERE id = $1`,
        userID,
    )
}
```

```go
// internal/repository/order_repository.go
package repository

import "github.com/MediStatTech/commitplan/drivers/postgres"

type OrderRepository struct{}

func NewOrderRepository() *OrderRepository {
    return &OrderRepository{}
}

func (r *OrderRepository) CreateOrder(userID int, amount float64) *postgres.Mutation {
    return postgres.NewMutation(
        `INSERT INTO orders (user_id, amount, status, created_at)
         VALUES ($1, $2, 'pending', NOW())`,
        userID, amount,
    )
}

func (r *OrderRepository) UpdateStatus(orderID int, status string) *postgres.Mutation {
    return postgres.NewMutation(
        `UPDATE orders
         SET status = $1, updated_at = NOW()
         WHERE id = $2`,
        status, orderID,
    )
}
```

## Шаг 4: Создайте Service Layer

Service координирует репозитории и использует commitplan:

```go
// internal/service/order_service.go
package service

import (
    "context"
    "fmt"

    cp "github.com/MediStatTech/commitplan"
    "github.com/MediStatTech/commitplan/drivers/postgres"
    "yourproject/internal/repository"
    "yourproject/internal/stores"
)

type OrderService struct {
    committer *cp.Facade
    userRepo  *repository.UserRepository
    orderRepo *repository.OrderRepository
}

func NewOrderService(committer *cp.Facade) *OrderService {
    return &OrderService{
        committer: committer,
        userRepo:  repository.NewUserRepository(),
        orderRepo: repository.NewOrderRepository(),
    }
}

func (s *OrderService) PlaceOrder(ctx context.Context, userID int, amount float64) error {
    // 1. Создаем план
    plan := &cp.Plan{}

    // 2. Получаем handles для stores
    userHandle := postgres.HandleByKey(stores.StoreUsers)
    orderHandle := postgres.HandleByKey(stores.StoreOrders)

    // 3. Собираем мутации из репозиториев
    userHandle.Add(plan, s.userRepo.UpdateBalance(userID, -amount))
    orderHandle.Add(plan, s.orderRepo.CreateOrder(userID, amount))

    // 4. Добавляем эффекты (опционально)
    plan.AddEffect(cp.PreWrite, "validate", func(ctx context.Context) error {
        // Валидация перед записью
        return nil
    })

    plan.AddEffect(cp.PostWrite, "notify", func(ctx context.Context) error {
        // Отправка события после успешной записи
        return nil
    })

    // 5. Применяем атомарно
    idempotencyKey := fmt.Sprintf("order-%d-%.2f", userID, amount)
    return s.committer.ApplyTx(
        ctx,
        plan,
        cp.WithIdempotencyKey(cp.IdempotencyKey(idempotencyKey)),
    )
}
```

## Шаг 5: Используйте в Handler/Controller

```go
// internal/handler/order_handler.go
package handler

import (
    "net/http"
    "yourproject/internal/service"
)

type OrderHandler struct {
    orderService *service.OrderService
}

func NewOrderHandler(orderService *service.OrderService) *OrderHandler {
    return &OrderHandler{orderService: orderService}
}

func (h *OrderHandler) PlaceOrder(w http.ResponseWriter, r *http.Request) {
    // Parse request...
    userID := 123
    amount := 99.99

    if err := h.orderService.PlaceOrder(r.Context(), userID, amount); err != nil {
        http.Error(w, err.Error(), http.StatusInternalServerError)
        return
    }

    w.WriteHeader(http.StatusCreated)
}
```

## Шаг 6: Main Application Setup

```go
// cmd/app/main.go
package main

import (
    "database/sql"
    "log"
    "net/http"

    _ "github.com/lib/pq"
    "yourproject/internal/commitplan"
    "yourproject/internal/handler"
    "yourproject/internal/service"
)

func main() {
    // Подключение к БД
    usersDB, _ := sql.Open("postgres", "postgres://localhost/users_db")
    ordersDB, _ := sql.Open("postgres", "postgres://localhost/orders_db")

    // Создаем committer
    committer := commitplan.NewCommitter(usersDB, ordersDB, nil)

    // Создаем сервисы
    orderService := service.NewOrderService(committer)

    // Создаем handlers
    orderHandler := handler.NewOrderHandler(orderService)

    // Setup routes
    http.HandleFunc("/orders", orderHandler.PlaceOrder)

    log.Println("Server starting on :8080")
    log.Fatal(http.ListenAndServe(":8080", nil))
}
```

## Структура проекта

```
yourproject/
├── cmd/
│   └── app/
│       └── main.go              # Entry point
├── internal/
│   ├── commitplan/
│   │   └── setup.go             # Committer setup
│   ├── stores/
│   │   └── keys.go              # Store key constants
│   ├── repository/
│   │   ├── user_repository.go   # User mutations
│   │   └── order_repository.go  # Order mutations
│   ├── service/
│   │   └── order_service.go     # Business logic
│   └── handler/
│       └── order_handler.go     # HTTP handlers
├── go.mod
└── go.sum
```

## Best Practices

### 1. Репозитории - чистые функции
```go
// ✅ Хорошо - только возвращает мутацию
func (r *UserRepo) CreateUser(name string) *postgres.Mutation {
    return postgres.NewMutation("INSERT INTO users...", name)
}

// ❌ Плохо - выполняет SQL напрямую
func (r *UserRepo) CreateUser(name string) error {
    _, err := r.db.Exec("INSERT INTO users...", name)
    return err
}
```

### 2. Service координирует операции
```go
// Service собирает мутации из разных репозиториев
func (s *OrderService) PlaceOrder(ctx context.Context, ...) error {
    plan := &cp.Plan{}

    // Композиция операций
    userHandle.Add(plan, s.userRepo.UpdateBalance(...))
    orderHandle.Add(plan, s.orderRepo.CreateOrder(...))
    notifHandle.Add(plan, s.notifRepo.CreateNotification(...))

    return s.committer.ApplyTx(ctx, plan)
}
```

### 3. Используйте эффекты правильно
```go
// PreWrite - валидация, проверки (может отменить операцию)
plan.AddEffect(cp.PreWrite, "validate", func(ctx context.Context) error {
    return validateBusinessRules()
})

// PostWrite - события, уведомления (после успешного commit)
plan.AddEffect(cp.PostWrite, "publish", func(ctx context.Context) error {
    return publishEvent("OrderCreated")
})

// Finalize - логирование, метрики (всегда выполняется)
plan.AddEffect(cp.Finalize, "log", func(ctx context.Context) error {
    return logMetrics()
})
```

### 4. Идемпотентность для критических операций
```go
// Используйте уникальный ключ для защиты от повторного выполнения
idempotencyKey := fmt.Sprintf("payment-%s-%d", sessionID, timestamp)
s.committer.ApplyTx(
    ctx,
    plan,
    cp.WithIdempotencyKey(cp.IdempotencyKey(idempotencyKey)),
)
```

## Что дальше?

- Изучите [примеры](./examples/) для более сложных сценариев
- Прочитайте [PostgreSQL driver README](./drivers/postgres/README.md)
- Добавьте observability через хуки
- Настройте retry политику для критических операций
