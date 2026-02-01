# PostgreSQL Driver for commitplan

Типобезопасный драйвер для использования PostgreSQL с библиотекой commitplan.

## Установка

```go
import (
    "github.com/MediStatTech/commitplan"
    "github.com/MediStatTech/commitplan/drivers/postgres"
)
```

## Быстрый старт

### 1. Определите ключи для ваших store (баз данных)

```go
const (
    StoreUsers int = iota
    StoreOrders
    StoreProducts
)
```

### 2. Создайте committer с вашими базами данных

```go
usersDB, _ := sql.Open("postgres", "postgres://localhost/users_db")
ordersDB, _ := sql.Open("postgres", "postgres://localhost/orders_db")

committer := commitplan.NewCommitter(
    commitplan.WithStoreTyped(StoreUsers, postgres.NewPostgresStore(StoreUsers, usersDB)),
    commitplan.WithStoreTyped(StoreOrders, postgres.NewPostgresStore(StoreOrders, ordersDB)),
    commitplan.WithParallelism(8),
    commitplan.WithDrainAfterApply(),
)
```

### 3. Создайте репозитории, которые возвращают мутации

```go
type UserRepository struct{}

func (r *UserRepository) CreateUser(name, email string) *postgres.Mutation {
    return postgres.NewMutation(
        `INSERT INTO users (name, email, created_at) VALUES ($1, $2, NOW())`,
        name, email,
    )
}

func (r *UserRepository) UpdateUser(id int, name string) *postgres.Mutation {
    return postgres.NewMutation(
        `UPDATE users SET name = $1, updated_at = NOW() WHERE id = $2`,
        name, id,
    )
}

func (r *UserRepository) DeleteUser(id int) *postgres.Mutation {
    return postgres.NewMutation(
        `DELETE FROM users WHERE id = $1`,
        id,
    )
}
```

### 4. Соберите мутации в план и примените

```go
userRepo := &UserRepository{}
plan := &commitplan.Plan{}

// Получаем мутации из репозитория
createMut := userRepo.CreateUser("John", "john@example.com")
updateMut := userRepo.UpdateUser(123, "Jane")

// Добавляем в план
handle := postgres.HandleByKey(StoreUsers)
handle.Add(plan, createMut, updateMut)

// Применяем транзакционно
err := committer.ApplyTx(ctx, plan, commitplan.WithIdempotencyKey("operation-123"))
```

## Преимущества паттерна

### 1. Разделение ответственности
- Репозитории только **создают** SQL мутации (чистые функции)
- commitplan **координирует** и выполняет их атомарно
- Бизнес-логика не зависит от деталей транзакций

### 2. Композиция операций
```go
plan := &commitplan.Plan{}

// Собираем операции из разных сервисов
userHandle.Add(plan, userRepo.CreateUser("Alice", "alice@ex.com"))
orderHandle.Add(plan, orderRepo.CreateOrder(123, 99.99))
paymentHandle.Add(plan, paymentRepo.ProcessPayment(123, 99.99))

// Все выполнится атомарно или откатится
committer.ApplyTx(ctx, plan)
```

### 3. Эффекты и побочные действия
```go
// PreWrite - валидация перед записью
plan.AddEffect(commitplan.PreWrite, "validate", func(ctx context.Context) error {
    return validateBusinessRules()
})

// PostWrite - события после успешной записи
plan.AddEffect(commitplan.PostWrite, "notify", func(ctx context.Context) error {
    return publishEvent("UserCreated")
})

// Finalize - всегда выполняется (cleanup, логи)
plan.AddEffect(commitplan.Finalize, "log", func(ctx context.Context) error {
    return logOperation()
})
```

### 4. Встроенная надежность
```go
// Идемпотентность - защита от повторного выполнения
committer.Apply(ctx, plan, commitplan.WithIdempotencyKey("order-123"))

// Retry с backoff
committer.Apply(ctx, plan, commitplan.WithRetryPolicy(myRetryPolicy))
```

## Пример с несколькими БД

```go
// Координируем операции через 3 разные БД атомарно
const (
    StoreUsers int = iota
    StoreOrders
    StorePayments
)

committer := commitplan.NewCommitter(
    commitplan.WithStoreTyped(StoreUsers, postgres.NewPostgresStore(StoreUsers, usersDB)),
    commitplan.WithStoreTyped(StoreOrders, postgres.NewPostgresStore(StoreOrders, ordersDB)),
    commitplan.WithStoreTyped(StorePayments, postgres.NewPostgresStore(StorePayments, paymentsDB)),
)

plan := &commitplan.Plan{}

// Мутации из разных БД
postgres.HandleByKey(StoreUsers).Add(plan,
    postgres.NewMutation(`UPDATE users SET balance = balance - 100 WHERE id = $1`, userID))
postgres.HandleByKey(StoreOrders).Add(plan,
    postgres.NewMutation(`INSERT INTO orders (user_id, amount) VALUES ($1, $2)`, userID, 100))
postgres.HandleByKey(StorePayments).Add(plan,
    postgres.NewMutation(`INSERT INTO payments (user_id, amount) VALUES ($1, $2)`, userID, 100))

// Все 3 БД обновятся в транзакциях или все откатятся
committer.ApplyTx(ctx, plan)
```

## Работа с sqlx

Драйвер поддерживает любую библиотеку, реализующую интерфейс `DB`:

```go
import "github.com/jmoiron/sqlx"

db := sqlx.Connect("postgres", "connection_string")
store := postgres.NewPostgresStore(StoreUsers, db.DB) // используем db.DB
```

## Структура мутации

```go
type Mutation struct {
    SQL  string  // SQL запрос
    Args []any   // Параметры для $1, $2, ...
}

// Создание мутации
mut := postgres.NewMutation(
    `INSERT INTO users (name, email) VALUES ($1, $2)`,
    "John", "john@example.com",
)
```

## Best Practices

1. **Используйте type-safe handles**: `HandleByKey` вместо строковых ID
2. **Определяйте store keys через iota**: `const StoreUsers int = iota`
3. **Репозитории без побочных эффектов**: только возвращают мутации
4. **Группируйте связанные операции**: один план = одна бизнес-транзакция
5. **Используйте идемпотентность**: для защиты от дублирования
6. **Добавляйте эффекты для событий**: не смешивайте с основной логикой

## Тестирование

Для тестов используйте memory driver:

```go
import "github.com/MediStatTech/commitplan/drivers/memory"

// В тестах заменяем на memory store
store := memory.NewMemoryStore(StoreUsers)
committer := commitplan.NewCommitter(
    commitplan.WithStoreTyped(StoreUsers, store),
)
```
