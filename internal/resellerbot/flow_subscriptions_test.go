package resellerbot

import (
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service/panel"
)

func TestSubscriptionButtonLabel(t *testing.T) {
	sub := model.BotSubscription{Id: 42, ClientEmail: "Alex-7"}
	stats := &panel.SubscriptionStats{Total: 32 << 30, Up: 1 << 30, Down: 1 << 30, ExpiryTime: -60 * 86400000}
	if got := subscriptionButtonLabel(sub, stats, langFA); got != "Alex-7 | 30.00GB / 60 روز و 0 ساعت" {
		t.Fatal(got)
	}
	if got := subscriptionButtonLabel(sub, nil, langFA); got != "Alex-7" {
		t.Fatal(got)
	}
	sub.ClientEmail = "تست"
	if got := subscriptionButtonLabel(sub, &panel.SubscriptionStats{}, langEN); got != "Sub-42 | Unlimited / ∞" {
		t.Fatal(got)
	}
}
