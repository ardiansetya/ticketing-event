package consumer

import (
	"time"

	"tiketku/analytics/internal/service"
	"tiketku/pkg/broker"
	"tiketku/pkg/events"
)

var retryDelays = []time.Duration{5 * time.Second, 30 * time.Second, 2 * time.Minute}

var OrderQueue = broker.Queue{Name: service.ConsumerOrder, Bindings: []string{"order.*"}, RetryDelays: retryDelays}

var NotificationQueue = broker.Queue{Name: service.ConsumerNotification, Bindings: []string{events.NotificationSent}, RetryDelays: retryDelays}

func Order(svc *service.AnalyticsService) broker.Handler        { return svc.HandleOrderEvent }
func Notification(svc *service.AnalyticsService) broker.Handler { return svc.HandleNotificationSent }
