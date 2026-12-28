package kafka

import (
	"context"

	"github.com/twmb/franz-go/pkg/kgo"

	"flashsale/pkg/shared/events"
	"flashsale/services/order-service/internal/domain"
)

type Publisher struct{ Client *kgo.Client }

func (p Publisher) Publish(ctx context.Context, msgs []domain.OutboxMessage) error {
	records := make([]*kgo.Record, len(msgs))
	for i, m := range msgs {
		records[i] = &kgo.Record{Topic: events.TopicOrders, Key: []byte(m.Key), Value: m.Payload}
	}
	return p.Client.ProduceSync(ctx, records...).FirstErr()
}
