package infra

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/JY01095902/rc_shiyanxun/domain"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type notificationDoc struct {
	ID           string    `bson:"_id"`
	URL          string    `bson:"url"`
	Payload      string    `bson:"payload"`
	Status       string    `bson:"status"`
	AttemptCount int       `bson:"attempt_count"`
	NextRetryAt  time.Time `bson:"next_retry_at"`
	LastError    string    `bson:"last_error"`
	CreatedAt    time.Time `bson:"created_at"`
}

func toDoc(n *domain.Notification) notificationDoc {
	return notificationDoc{
		ID:           n.ID,
		URL:          n.URL,
		Payload:      string(n.Payload),
		Status:       string(n.Status),
		AttemptCount: n.AttemptCount,
		NextRetryAt:  n.NextRetryAt,
		LastError:    n.LastError,
		CreatedAt:    n.CreatedAt,
	}
}

func toDomain(doc notificationDoc) *domain.Notification {
	return &domain.Notification{
		ID:           doc.ID,
		URL:          doc.URL,
		Payload:      json.RawMessage([]byte(doc.Payload)),
		Status:       domain.Status(doc.Status),
		AttemptCount: doc.AttemptCount,
		NextRetryAt:  doc.NextRetryAt,
		LastError:    doc.LastError,
		CreatedAt:    doc.CreatedAt,
	}
}

type MongoNotificationRepository struct {
	col *mongo.Collection
}

func NewMongoNotificationRepository(ctx context.Context, uri string) (*MongoNotificationRepository, error) {
	client, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		return nil, fmt.Errorf("connect mongodb: %w", err)
	}
	if err := client.Ping(ctx, nil); err != nil {
		return nil, fmt.Errorf("ping mongodb: %w", err)
	}
	col := client.Database("notifications").Collection("notifications")
	return &MongoNotificationRepository{col: col}, nil
}

func (r *MongoNotificationRepository) Save(ctx context.Context, n *domain.Notification) error {
	_, err := r.col.InsertOne(ctx, toDoc(n))
	return err
}

func (r *MongoNotificationRepository) FindByID(ctx context.Context, id string) (*domain.Notification, error) {
	var doc notificationDoc
	err := r.col.FindOne(ctx, bson.M{"_id": id}).Decode(&doc)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return toDomain(doc), nil
}

func (r *MongoNotificationRepository) FindForRecovery(ctx context.Context) ([]*domain.Notification, error) {
	cursor, err := r.col.Find(ctx, bson.M{"status": bson.M{"$in": []string{
		string(domain.StatusPending),
		string(domain.StatusDelivering),
	}}})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var results []*domain.Notification
	for cursor.Next(ctx) {
		var doc notificationDoc
		if err := cursor.Decode(&doc); err != nil {
			return nil, err
		}
		results = append(results, toDomain(doc))
	}
	return results, cursor.Err()
}

func (r *MongoNotificationRepository) Update(ctx context.Context, n *domain.Notification) error {
	doc := toDoc(n)
	_, err := r.col.ReplaceOne(ctx, bson.M{"_id": n.ID}, doc)
	return err
}
