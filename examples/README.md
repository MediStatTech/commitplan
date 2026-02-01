# Примеры использования commitplan с PostgreSQL

## Примеры

### 1. simple_example.go
Базовый пример для быстрого старта:
- Одна база данных
- Несколько SQL мутаций
- Применение в транзакции

```bash
go run simple_example.go
```

### 2. repository_pattern.go
Полноценный пример с архитектурными паттернами:
- Несколько баз данных (users, orders, notifications)
- Репозитории, которые возвращают мутации
- Service layer для бизнес-логики
- Effects (PreWrite, PostWrite, Finalize)
- Idempotency и retry
- Observability hooks

```bash
go run repository_pattern.go
```

## Подготовка к запуску

### 1. Установите PostgreSQL
```bash
# macOS
brew install postgresql
brew services start postgresql

# Ubuntu/Debian
sudo apt-get install postgresql
sudo systemctl start postgresql
```

### 2. Создайте тестовые базы данных

```sql
-- Для simple_example.go
CREATE DATABASE mydb;

\c mydb

CREATE TABLE users (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    email VARCHAR(255) UNIQUE NOT NULL,
    active BOOLEAN DEFAULT false,
    created_at TIMESTAMP DEFAULT NOW()
);

-- Для repository_pattern.go
CREATE DATABASE users_db;
CREATE DATABASE orders_db;
CREATE DATABASE notifications_db;

\c users_db
CREATE TABLE users (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    email VARCHAR(255) UNIQUE NOT NULL,
    balance DECIMAL(10,2) DEFAULT 0,
    active BOOLEAN DEFAULT true,
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW()
);

\c orders_db
CREATE TABLE orders (
    id SERIAL PRIMARY KEY,
    user_id INTEGER NOT NULL,
    amount DECIMAL(10,2) NOT NULL,
    items TEXT[],
    status VARCHAR(50) NOT NULL,
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW()
);

\c notifications_db
CREATE TABLE notifications (
    id SERIAL PRIMARY KEY,
    user_id INTEGER NOT NULL,
    message TEXT NOT NULL,
    sent BOOLEAN DEFAULT false,
    created_at TIMESTAMP DEFAULT NOW()
);
```

### 3. Настройте connection string

В примерах замените connection string на ваш:
```go
db, err := sql.Open("postgres", "postgres://YOUR_USER:YOUR_PASSWORD@localhost/YOUR_DB?sslmode=disable")
```

### 4. Установите зависимости

```bash
go mod init your-project
go get github.com/MediStatTech/commitplan
go get github.com/lib/pq
```

## Ключевые концепции

### Репозитории возвращают мутации, а не выполняют их
```go
// ❌ Плохо - репозиторий выполняет SQL напрямую
func (r *UserRepository) CreateUser(name string) error {
    _, err := r.db.Exec("INSERT INTO users (name) VALUES ($1)", name)
    return err
}

// ✅ Хорошо - репозиторий возвращает мутацию
func (r *UserRepository) CreateUser(name string) *postgres.Mutation {
    return postgres.NewMutation(
        "INSERT INTO users (name) VALUES ($1)",
        name,
    )
}
```

### Собираем мутации в план
```go
plan := &commitplan.Plan{}
handle := postgres.HandleByKey(StoreUsers)

// Собираем операции из разных репозиториев
handle.Add(plan,
    userRepo.CreateUser("Alice"),
    userRepo.UpdateBalance(123, -50.00),
    userRepo.DeactivateUser(456),
)
```

### Применяем атомарно
```go
// Все мутации выполнятся в одной транзакции или все откатятся
committer.ApplyTx(ctx, plan)
```

## Преимущества подхода

1. **Композиция** - легко собирать сложные операции из простых
2. **Тестируемость** - репозитории чистые функции, легко мокать
3. **Атомарность** - координация нескольких БД в одной транзакции
4. **Типобезопасность** - ошибки на этапе компиляции
5. **Наблюдаемость** - встроенные хуки для метрик
6. **Надежность** - idempotency и retry из коробки
