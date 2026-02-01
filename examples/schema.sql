-- Миграции для тестовых баз данных

-- ==========================================
-- База данных для простого примера (simple_example.go)
-- ==========================================

DROP DATABASE IF EXISTS mydb;
CREATE DATABASE mydb;

\c mydb

CREATE TABLE users (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    email VARCHAR(255) UNIQUE NOT NULL,
    active BOOLEAN DEFAULT false,
    created_at TIMESTAMP DEFAULT NOW()
);

-- ==========================================
-- Базы данных для полного примера (repository_pattern.go)
-- ==========================================

-- Users Database
DROP DATABASE IF EXISTS users_db;
CREATE DATABASE users_db;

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

-- Добавим тестовых пользователей
INSERT INTO users (name, email, balance) VALUES
    ('Alice Johnson', 'alice@example.com', 1000.00),
    ('Bob Smith', 'bob@example.com', 500.00),
    ('Charlie Brown', 'charlie@example.com', 750.00);

-- Orders Database
DROP DATABASE IF EXISTS orders_db;
CREATE DATABASE orders_db;

\c orders_db

CREATE TABLE orders (
    id SERIAL PRIMARY KEY,
    user_id INTEGER NOT NULL,
    amount DECIMAL(10,2) NOT NULL,
    items TEXT[],
    status VARCHAR(50) NOT NULL CHECK (status IN ('pending', 'processing', 'completed', 'cancelled')),
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW()
);

CREATE INDEX idx_orders_user_id ON orders(user_id);
CREATE INDEX idx_orders_status ON orders(status);

-- Notifications Database
DROP DATABASE IF EXISTS notifications_db;
CREATE DATABASE notifications_db;

\c notifications_db

CREATE TABLE notifications (
    id SERIAL PRIMARY KEY,
    user_id INTEGER NOT NULL,
    message TEXT NOT NULL,
    sent BOOLEAN DEFAULT false,
    created_at TIMESTAMP DEFAULT NOW(),
    sent_at TIMESTAMP
);

CREATE INDEX idx_notifications_user_id ON notifications(user_id);
CREATE INDEX idx_notifications_sent ON notifications(sent);

-- ==========================================
-- Полезные запросы для проверки
-- ==========================================

-- Проверить пользователей
-- \c users_db
-- SELECT * FROM users;

-- Проверить заказы
-- \c orders_db
-- SELECT * FROM orders ORDER BY created_at DESC;

-- Проверить уведомления
-- \c notifications_db
-- SELECT * FROM notifications ORDER BY created_at DESC;

-- Очистить все данные (для повторного тестирования)
-- \c users_db
-- TRUNCATE users RESTART IDENTITY CASCADE;
-- \c orders_db
-- TRUNCATE orders RESTART IDENTITY CASCADE;
-- \c notifications_db
-- TRUNCATE notifications RESTART IDENTITY CASCADE;
