package postgres

import (
	"context"
	"database/sql"

	cp "github.com/MediStatTech/commitplan"
)

// Example usage demonstrating the repository pattern with commitplan.
//
// Your repositories will return mutations that can be collected and applied together.

// Define your store keys using iota for type safety
const (
	StoreUsers int = iota
	StoreOrders
	StorePayments
)

// Example repository that returns mutations instead of executing directly
type UserRepository struct {
	storeKey int
}

func NewUserRepository() *UserRepository {
	return &UserRepository{storeKey: StoreUsers}
}

// CreateUser returns a mutation for creating a user (doesn't execute it).
func (r *UserRepository) CreateUser(name, email string) *Mutation {
	return NewMutation(
		`INSERT INTO users (name, email, created_at) VALUES ($1, $2, NOW())`,
		name, email,
	)
}

// UpdateUser returns a mutation for updating a user.
func (r *UserRepository) UpdateUser(id int, name string) *Mutation {
	return NewMutation(
		`UPDATE users SET name = $1, updated_at = NOW() WHERE id = $2`,
		name, id,
	)
}

// DeleteUser returns a mutation for deleting a user.
func (r *UserRepository) DeleteUser(id int) *Mutation {
	return NewMutation(
		`DELETE FROM users WHERE id = $1`,
		id,
	)
}

// OrderRepository example
type OrderRepository struct {
	storeKey int
}

func NewOrderRepository() *OrderRepository {
	return &OrderRepository{storeKey: StoreOrders}
}

func (r *OrderRepository) CreateOrder(userID int, amount float64) *Mutation {
	return NewMutation(
		`INSERT INTO orders (user_id, amount, status, created_at) VALUES ($1, $2, 'pending', NOW())`,
		userID, amount,
	)
}

// ExampleUsage demonstrates the complete flow:
// 1. Setup stores and committer
// 2. Repositories return mutations
// 3. Collect mutations in a plan
// 4. Apply atomically with commitplan
func ExampleUsage() error {
	ctx := context.Background()

	// 1. Setup your database connections
	usersDB, _ := sql.Open("postgres", "postgres://localhost/users_db")
	ordersDB, _ := sql.Open("postgres", "postgres://localhost/orders_db")

	// 2. Create stores for each database
	usersStore := NewPostgresStore(StoreUsers, usersDB)
	ordersStore := NewPostgresStore(StoreOrders, ordersDB)

	// 3. Create the committer with your stores
	committer := cp.NewCommitter(
		cp.WithStoreTyped(StoreUsers, usersStore),
		cp.WithStoreTyped(StoreOrders, ordersStore),
		cp.WithParallelism(4),
		cp.WithDrainAfterApply(),
	)

	// 4. Create your repositories (they don't need DB connection, just return mutations)
	userRepo := NewUserRepository()
	orderRepo := NewOrderRepository()

	// 5. Create a plan and collect mutations from repositories
	plan := &cp.Plan{}

	// Get mutations from repositories
	createUserMut := userRepo.CreateUser("John Doe", "john@example.com")
	createOrderMut := orderRepo.CreateOrder(123, 99.99)
	updateUserMut := userRepo.UpdateUser(123, "Jane Doe")

	// Add mutations to the plan using type-safe handles
	userHandle := HandleByKey(StoreUsers)
	orderHandle := HandleByKey(StoreOrders)

	userHandle.Add(plan, createUserMut, updateUserMut)
	orderHandle.Add(plan, createOrderMut)

	// 6. Apply all mutations atomically with transactions
	if err := committer.ApplyTx(ctx, plan, cp.WithIdempotencyKey("operation-123")); err != nil {
		return err
	}

	return nil
}

// ExampleWithEffects shows how to add side effects (events, notifications, etc.)
func ExampleWithEffects() error {
	ctx := context.Background()
	db, _ := sql.Open("postgres", "postgres://localhost/mydb")

	store := NewPostgresStore(StoreUsers, db)
	committer := cp.NewCommitter(
		cp.WithStoreTyped(StoreUsers, store),
	)

	userRepo := NewUserRepository()
	plan := &cp.Plan{}

	// Add mutations
	handle := HandleByKey(StoreUsers)
	handle.Add(plan, userRepo.CreateUser("Alice", "alice@example.com"))

	// Add PreWrite effect (validation before DB writes)
	plan.AddEffect(cp.PreWrite, "validate-email", func(ctx context.Context) error {
		// Your validation logic here
		return nil
	})

	// Add PostWrite effect (send event after successful DB commit)
	plan.AddEffect(cp.PostWrite, "send-welcome-email", func(ctx context.Context) error {
		// Send email or publish event
		return nil
	})

	// Add Finalize effect (always runs, even on error - for cleanup/logging)
	plan.AddEffect(cp.Finalize, "log-operation", func(ctx context.Context) error {
		// Log the operation
		return nil
	})

	return committer.ApplyTx(ctx, plan)
}

// ExampleMultiServiceTransaction shows how to coordinate mutations across multiple services
func ExampleMultiServiceTransaction() error {
	ctx := context.Context(context.Background())

	// Three different databases from different services
	usersDB, _ := sql.Open("postgres", "postgres://localhost/users")
	ordersDB, _ := sql.Open("postgres", "postgres://localhost/orders")
	paymentsDB, _ := sql.Open("postgres", "postgres://localhost/payments")

	committer := cp.NewCommitter(
		cp.WithStoreTyped(StoreUsers, NewPostgresStore(StoreUsers, usersDB)),
		cp.WithStoreTyped(StoreOrders, NewPostgresStore(StoreOrders, ordersDB)),
		cp.WithStoreTyped(StorePayments, NewPostgresStore(StorePayments, paymentsDB)),
	)

	plan := &cp.Plan{}

	// Collect mutations from different services
	userHandle := HandleByKey(StoreUsers)
	orderHandle := HandleByKey(StoreOrders)
	paymentHandle := HandleByKey(StorePayments)

	userHandle.Add(plan, NewMutation(`UPDATE users SET balance = balance - 100 WHERE id = $1`, 123))
	orderHandle.Add(plan, NewMutation(`INSERT INTO orders (user_id, amount) VALUES ($1, $2)`, 123, 100))
	paymentHandle.Add(plan, NewMutation(`INSERT INTO payments (user_id, amount) VALUES ($1, $2)`, 123, 100))

	// All mutations applied atomically across all 3 databases with retry
	return committer.ApplyTx(
		ctx,
		plan,
		cp.WithIdempotencyKey("order-payment-123"),
		cp.WithRetryPolicy(nil), // Use default retry policy
	)
}
