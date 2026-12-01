package resellerbot

import (
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

func TestPlanTableColumnsSelectTheSamePlan(test *testing.T) {
	plans := []model.BotPlan{
		{Id: 7, Enabled: true, TrafficGB: 10, DurationDays: 30, PriceToman: 50000},
		{Id: 8, Enabled: false, TrafficGB: 20},
		{Id: 9, Enabled: true, IsTrial: true},
		{Id: 10, Enabled: true, TrafficGB: 0, DurationDays: 60, PriceToman: 1500000},
	}
	cfg := &model.BotConfig{Presentation: model.BotPresentation{ButtonStyles: map[string]string{
		"plan:7": "danger", "plan:10": "default", "plans:header": "success", "plans:back": "primary",
	}}}
	for _, lang := range []string{langFA, langEN} {
		test.Run(lang, func(test *testing.T) {
			kb := planListKeyboard(plans, lang, cfg)
			if kb == nil || len(kb.InlineKeyboard) != 4 {
				test.Fatalf("expected headers, two sale plans and back: %+v", kb)
			}
			for i, title := range []string{"planVolumeHeader", "planDurationHeader", "planPriceHeader"} {
				cell := kb.InlineKeyboard[0][i]
				if cell.Text != t(lang, title) || cell.CallbackData != "plans:header" || cell.Style != "success" {
					test.Fatalf("invalid table header: %+v", cell)
				}
			}
			for i, callback := range []string{"buy:7", "buy:10"} {
				row := kb.InlineKeyboard[i+1]
				if len(row) != 3 {
					test.Fatalf("plan row has %d columns", len(row))
				}
				style := "danger"
				if i == 1 {
					style = ""
				}
				for _, cell := range row {
					if cell.CallbackData != callback || cell.Style != style {
						test.Fatalf("cell selects wrong plan or color: %+v", cell)
					}
				}
			}
			row := kb.InlineKeyboard[1]
			if row[0].Text != "10GB" || row[1].Text != t(lang, "planDays", 30) || row[2].Text != t(lang, "planPrice", "50,000") {
				test.Fatalf("incorrect values or column order: %+v", row)
			}
			if kb.InlineKeyboard[2][0].Text != t(lang, "unlimited") || kb.InlineKeyboard[2][2].Text != t(lang, "planPrice", "1,500,000") {
				test.Fatal("unlimited traffic or grouped price was lost")
			}
			back := kb.InlineKeyboard[3]
			if len(back) != 1 || back[0].Text != t(lang, "btnBack") || back[0].CallbackData != "plans:back" || back[0].Style != "primary" {
				test.Fatalf("invalid back button: %+v", back)
			}
		})
	}
}

func TestPlanTableEmptyAndDefaultColors(test *testing.T) {
	if planListKeyboard(nil, langFA, nil) != nil || planListKeyboard([]model.BotPlan{{Enabled: false}, {Enabled: true, IsTrial: true}}, langFA, nil) != nil {
		test.Fatal("an empty sale list should retain the no-plans message")
	}
	kb := planListKeyboard([]model.BotPlan{{Id: 1, Enabled: true, TrafficGB: 5, DurationDays: 30}}, langFA, nil)
	if kb.InlineKeyboard[0][0].Style != "primary" || kb.InlineKeyboard[1][0].Style != "success" || kb.InlineKeyboard[2][0].Style != "primary" {
		test.Fatal("default header, plan or back color changed")
	}
	for amount, want := range map[int64]string{0: "0", 999: "999", 1000: "1,000", 1000000: "1,000,000"} {
		if got := planPriceAmount(amount); got != want {
			test.Fatalf("price %d = %q, want %q", amount, got, want)
		}
	}
}

func TestFractionalPlanTrafficLabel(t *testing.T) {
	kb := planListKeyboard([]model.BotPlan{{Id: 1, Enabled: true, TrafficGB: 0.1, DurationDays: 1}}, langEN, nil)
	if kb.InlineKeyboard[1][0].Text != "0.1GB" {
		t.Fatalf("fractional traffic label = %q", kb.InlineKeyboard[1][0].Text)
	}
}

func TestShopRenewalPlanTableUsesSharedStylesAndCallbacks(test *testing.T) {
	cfg := &model.BotConfig{Presentation: model.BotPresentation{ButtonStyles: map[string]string{"plan:7": "danger"}}}
	for _, lang := range []string{langFA, langEN} {
		kb := renewalPlanKeyboard([]model.BotPlan{{Id: 7, Enabled: true, TrafficGB: 0.1, DurationDays: 1, PriceToman: 70000}}, 42, lang, cfg)
		if kb == nil || len(kb.InlineKeyboard) != 3 {
			test.Fatalf("missing renewal table: %+v", kb)
		}
		for _, cell := range kb.InlineKeyboard[1] {
			if cell.CallbackData != "renewplan:42:7" || cell.Style != "danger" {
				test.Fatalf("wrong renewal cell: %+v", cell)
			}
		}
		if kb.InlineKeyboard[1][0].Text != "0.1GB" || kb.InlineKeyboard[1][1].Text != t(lang, "planDays", 1) || kb.InlineKeyboard[1][2].Text != t(lang, "planPrice", "70,000") || kb.InlineKeyboard[2][0].CallbackData != "sub:view:42" {
			test.Fatalf("incorrect renewal content: %+v", kb)
		}
	}
}
