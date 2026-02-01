package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"

	"github.com/MediStatTech/commitplan"
	"github.com/MediStatTech/commitplan/drivers/postgres"
	_ "github.com/lib/pq"
)

const (
	StoreUsers int = iota
	StoreOrders
	StoreNotifications
)


type UserRepository struct{}

func NewUserRepository() *UserRepository {
	return &UserRepository{}
}

func (r *UserRepository) CreateUser(name, email string) *postgres.Mutation {
	return postgres.NewMutation(
		`INSERT INTO users (name, email, created_at)
		 VALUES ($1, $2, NOW())
		 RETURNING id`,
		name, email,
	)
}

func (r *UserRepository) UpdateUserBalance(userID int, amount float64) *postgres.Mutation {
	return postgres.NewMutation(
		`UPDATE users
		 SET balance = balance + $1, updated_at = NOW()
		 WHERE id = $2`,
		amount, userID,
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

type OrderRepository struct{}

func NewOrderRepository() *OrderRepository {
	return &OrderRepository{}
}

func (r *OrderRepository) CreateOrder(userID int, amount float64, items []string) *postgres.Mutation {
	return postgres.NewMutation(
		`INSERT INTO orders (user_id, amount, items, status, created_at)
		 VALUES ($1, $2, $3, 'pending', NOW())`,
		userID, amount, items,
	)
}

func (r *OrderRepository) UpdateOrderStatus(orderID int, status string) *postgres.Mutation {
	return postgres.NewMutation(
		`UPDATE orders
		 SET status = $1, updated_at = NOW()
		 WHERE id = $2`,
		status, orderID,
	)
}

type NotificationRepository struct{}

func NewNotificationRepository() *NotificationRepository {
	return &NotificationRepository{}
}

func (r *NotificationRepository) CreateNotification(userID int, message string) *postgres.Mutation {
	return postgres.NewMutation(
		`INSERT INTO notifications (user_id, message, sent, created_at)
		 VALUES ($1, $2, false, NOW())`,
		userID, message,
	)
}


type OrderService struct {
	committer  *commitplan.Facade
	userRepo   *UserRepository
	orderRepo  *OrderRepository
	notifRepo  *NotificationRepository
}

func NewOrderService(committer *commitplan.Facade) *OrderService {
	return &OrderService{
		committer: committer,
		userRepo:  NewUserRepository(),
		orderRepo: NewOrderRepository(),
		notifRepo: NewNotificationRepository(),
	}
}

func (s *OrderService) PlaceOrder(ctx context.Context, userID int, amount float64, items []string) error {
	plan := &commitplan.Plan{}

	userHandle := postgres.HandleByKey(StoreUsers)
	orderHandle := postgres.HandleByKey(StoreOrders)
	notifHandle := postgres.HandleByKey(StoreNotifications)

	userHandle.Add(plan,
		s.userRepo.UpdateUserBalance(userID, -amount),
	)

	orderHandle.Add(plan,
		s.orderRepo.CreateOrder(userID, amount, items),
	)

	notifHandle.Add(plan,
		s.notifRepo.CreateNotification(userID, fmt.Sprintf("Order placed for $%.2f", amount)),
	)

	plan.AddEffect(commitplan.PreWrite, "validate-balance", func(ctx context.Context) error {
		log.Printf("Validating user %d balance for amount %.2f", userID, amount)
		return nil
	})

	plan.AddEffect(commitplan.PostWrite, "send-email", func(ctx context.Context) error {
		log.Printf("Sending order confirmation email to user %d", userID)
		return nil
	})

	plan.AddEffect(commitplan.Finalize, "log-metrics", func(ctx context.Context) error {
		log.Printf("Order operation completed for user %d", userID)
		return nil
	})

	idempotencyKey := fmt.Sprintf("order-%d-%d", userID, amount)
	return s.committer.ApplyTx(
		ctx,
		plan,
		commitplan.WithIdempotencyKey(commitplan.IdempotencyKey(idempotencyKey)),
	)
}

func (s *OrderService) CancelOrder(ctx context.Context, orderID, userID int, refundAmount float64) error {
	plan := &commitplan.Plan{}

	userHandle := postgres.HandleByKey(StoreUsers)
	orderHandle := postgres.HandleByKey(StoreOrders)
	notifHandle := postgres.HandleByKey(StoreNotifications)

	userHandle.Add(plan, s.userRepo.UpdateUserBalance(userID, refundAmount))
	orderHandle.Add(plan, s.orderRepo.UpdateOrderStatus(orderID, "cancelled"))
	notifHandle.Add(plan, s.notifRepo.CreateNotification(userID, "Your order has been cancelled"))

	plan.AddEffect(commitplan.PostWrite, "refund-notification", func(ctx context.Context) error {
		log.Printf("Refund processed for user %d, amount: %.2f", userID, refundAmount)
		return nil
	})

	return s.committer.ApplyTx(ctx, plan)
}

func main() {
	ctx := context.Background()

	usersDB, err := sql.Open("postgres", "postgres://user:pass@localhost/users_db?sslmode=disable")
	if err != nil {
		log.Fatal(err)
	}
	defer usersDB.Close()

	ordersDB, err := sql.Open("postgres", "postgres://user:pass@localhost/orders_db?sslmode=disable")
	if err != nil {
		log.Fatal(err)
	}
	defer ordersDB.Close()

	notificationsDB, err := sql.Open("postgres", "postgres://user:pass@localhost/notifications_db?sslmode=disable")
	if err != nil {
		log.Fatal(err)
	}
	defer notificationsDB.Close()

	usersStore := postgres.NewPostgresStore(StoreUsers, usersDB)
	ordersStore := postgres.NewPostgresStore(StoreOrders, ordersDB)
	notificationsStore := postgres.NewPostgresStore(StoreNotifications, notificationsDB)

	committer := commitplan.NewCommitter(
		commitplan.WithStoreTyped(StoreUsers, usersStore),
		commitplan.WithStoreTyped(StoreOrders, ordersStore),
		commitplan.WithStoreTyped(StoreNotifications, notificationsStore),
		commitplan.WithParallelism(8),
		commitplan.WithDrainAfterApply(),
		commitplan.WithHooks(commitplan.Hooks{
			OnStart: func(ctx context.Context, hc commitplan.HookContext) {
				log.Printf("[START] StoreID=%s Phase=%s Count=%d", hc.StoreID, hc.Phase, hc.Count)
			},
			OnFinish: func(ctx context.Context, hc commitplan.HookContext) {
				if hc.Err != nil {
					log.Printf("[ERROR] StoreID=%s Phase=%s Error=%v", hc.StoreID, hc.Phase, hc.Err)
				} else {
					log.Printf("[FINISH] StoreID=%s Phase=%s Duration=%v", hc.StoreID, hc.Phase, hc.Duration)
				}
			},
		}),
	)

	orderService := NewOrderService(committer)

	if err := orderService.PlaceOrder(ctx, 123, 99.99, []string{"item1", "item2"}); err != nil {
		log.Fatalf("Failed to place order: %v", err)
	}

	log.Println("Order placed successfully!")
}
