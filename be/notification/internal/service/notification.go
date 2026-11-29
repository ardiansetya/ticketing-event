package service

import (
	"context"
	"fmt"
	"html"
	"log/slog"
	"strings"
	"time"

	"github.com/skip2/go-qrcode"
	"tiketku/notification/internal/client"
	"tiketku/notification/internal/repository"
	"tiketku/pkg/broker"
	"tiketku/pkg/events"
)

const ConsumerOrderPaid = "notification.order_paid"

var wib = time.FixedZone("WIB", 7*60*60)

type NotificationService struct {
	repo     *repository.NotificationRepository
	lookup   *client.Client
	pub      *broker.Publisher
	smtpAddr string
	from     string
	log      *slog.Logger
}

func NewNotificationService(repo *repository.NotificationRepository, lookup *client.Client, pub *broker.Publisher, smtpAddr, from string, log *slog.Logger) *NotificationService {
	return &NotificationService{repo: repo, lookup: lookup, pub: pub, smtpAddr: smtpAddr, from: from, log: log}
}

// HandleOrderPaid emails the e-ticket. The duplicate check runs before the send because email
// can't be rolled back; a returned error goes to the retry queues, then the DLQ.
func (s *NotificationService) HandleOrderPaid(ctx context.Context, env events.Envelope) error {
	data, err := events.Decode[events.OrderData](env)
	if err != nil {
		return err
	}
	done, err := s.repo.AlreadyHandled(ctx, env.EventID, ConsumerOrderPaid, data.OrderID)
	if err != nil || done {
		return err
	}
	if err := s.send(ctx, data); err != nil {
		if rerr := s.repo.RecordFailure(ctx, data.OrderID, err); rerr != nil {
			s.log.ErrorContext(ctx, "record notification failure", "err", rerr)
		}
		return err
	}
	s.log.InfoContext(ctx, "e-ticket sent", "order_id", data.OrderID)
	if err := s.repo.RecordSent(ctx, env.EventID, ConsumerOrderPaid, data.OrderID); err != nil {
		return err
	}
	// notification.sent only feeds analytics (P1): a lost one undercounts emails, so log instead of retrying
	// (a retry would be skipped as already handled anyway).
	sent, err := events.New(events.NotificationSent, env.CorrelationID, data)
	if err == nil {
		err = s.pub.Publish(ctx, events.NotificationSent, sent)
	}
	if err != nil {
		s.log.WarnContext(ctx, "publish notification.sent", "order_id", data.OrderID, "err", err)
	}
	return nil
}

func (s *NotificationService) send(ctx context.Context, d events.OrderData) error {
	user, err := s.lookup.User(ctx, d.UserID)
	if err != nil {
		return err
	}
	ev, err := s.lookup.Event(ctx, d.EventID)
	if err != nil {
		return err
	}
	qr, err := qrcode.Encode(d.OrderID, qrcode.Medium, 320)
	if err != nil {
		return fmt.Errorf("qr code: %w", err)
	}
	body := fmt.Sprintf(`<div style="font-family:sans-serif;max-width:480px">
<h2 style="margin:0 0 8px">%s</h2>
<p style="margin:0;color:#555">%s<br>%s WIB</p>
<p>%d tiket, total Rp %s. Tunjukkan QR ini saat masuk.</p>
<img src="cid:qr" alt="QR e-tiket" width="240" height="240">
<p style="color:#888;font-size:12px">Pesanan %s</p></div>`,
		html.EscapeString(ev.Name), html.EscapeString(ev.Venue), ev.StartsAt.In(wib).Format("02 Jan 2006 15:04"),
		d.Qty, rupiah(d.Amount), d.OrderID)
	msg := buildTicketMail(s.from, user.Email, "E-tiket: "+ev.Name, body, qr)
	return sendMail(s.smtpAddr, s.from, user.Email, msg)
}

// rupiah formats 1500000 as "1.500.000".
func rupiah(n int64) string {
	s := fmt.Sprint(n)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	return b.String()
}
