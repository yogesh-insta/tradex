package nserotator

import (
	"strings"
	"testing"
)

func TestFormatMessageOneLinePerSuggestionWithMarketCap(t *testing.T) {
	msg := FormatMessage(Recommendation{
		Month:          "2026-07",
		RegimeInvested: true,
		NiftyClose:     24238,
		NiftyEMA:       24396,
		Orders: []Order{
			{Side: "BUY", Symbol: "TITAN", CompanyName: "Titan Company Limited", Qty: 10, LastClose: 4721, ApproxValue: 47210, MarketCap: 2.45e12},
			{Side: "SELL", Symbol: "OLDCO", CompanyName: "Old Company Limited", Qty: 5, LastClose: 10000, ApproxValue: 50000, MarketCap: 1.2e11},
		},
		TopRanked: []Ranked{
			{Symbol: "TITAN", CompanyName: "Titan Company Limited", LastClose: 4721, Momentum: 0.45, MarketCap: 2.45e12},
			{Symbol: "BAJFINANCE", CompanyName: "Bajaj Finance Limited", LastClose: 1060, Momentum: 0.38, MarketCap: 8.12e12},
		},
	}, 6, 200)

	if strings.Contains(msg, " | ") {
		t.Fatalf("expected one line per suggestion, got pipe-separated block:\n%s", msg)
	}
	if !strings.Contains(msg, "TITAN — Titan Company Limited · ₹4,721 · +45% · ₹2.45L Cr") {
		t.Fatalf("missing formatted top-ranked line:\n%s", msg)
	}
	if !strings.Contains(msg, "BAJFINANCE — Bajaj Finance Limited · ₹1,060 · +38% · ₹8.12L Cr") {
		t.Fatalf("missing second ranked line:\n%s", msg)
	}
	if !strings.Contains(msg, "BUY  TITAN — Titan Company Limited") || !strings.Contains(msg, "₹2.45L Cr") {
		t.Fatalf("missing buy line with market cap:\n%s", msg)
	}
	if !strings.Contains(msg, "SELL OLDCO — Old Company Limited") || !strings.Contains(msg, "₹12.0K Cr") {
		t.Fatalf("missing sell line with market cap:\n%s", msg)
	}
}

func TestFormatMessageAlwaysPrintsFullSellAndBuyLists(t *testing.T) {
	msg := FormatMessage(Recommendation{
		Month:          "2026-11",
		RegimeInvested: true,
		Orders: []Order{
			{Side: "BUY", Symbol: "PAYTM", Qty: 470, LastClose: 1763, ApproxValue: 828610},
			{Side: "BUY", Symbol: "ETERNAL", Qty: 2259, LastClose: 367, ApproxValue: 829053},
			{Side: "SELL", Symbol: "CGPOWER", Qty: 892, LastClose: 804, ApproxValue: 717168},
		},
	}, 6, 200)
	sellAt := strings.Index(msg, "SELL — full list (1), execute at next open:")
	buyAt := strings.Index(msg, "BUY — full list (2), execute at next open:")
	if sellAt < 0 || buyAt < 0 || sellAt > buyAt {
		t.Fatalf("sell list must precede the buy list:\n%s", msg)
	}
	for _, line := range []string{"SELL CGPOWER", "BUY  PAYTM", "BUY  ETERNAL"} {
		if !strings.Contains(msg, line) {
			t.Fatalf("missing %q:\n%s", line, msg)
		}
	}

	empty := FormatMessage(Recommendation{Month: "2026-11", RegimeInvested: true}, 6, 200)
	if !strings.Contains(empty, "SELL — full list (0), execute at next open:\n  none\n") ||
		!strings.Contains(empty, "BUY — full list (0), execute at next open:\n  none\n") {
		t.Fatalf("empty month must still print both lists:\n%s", empty)
	}
}

func TestFormatMarketCapINR(t *testing.T) {
	cases := []struct {
		in   float64
		want string
	}{
		{0, "MCap n/a"},
		{5e9, "₹500 Cr"},
		{1.2e11, "₹12.0K Cr"},
		{2.45e12, "₹2.45L Cr"},
		{8.12e12, "₹8.12L Cr"},
	}
	for _, tc := range cases {
		if got := formatMarketCapINR(tc.in); got != tc.want {
			t.Errorf("formatMarketCapINR(%v) = %q want %q", tc.in, got, tc.want)
		}
	}
}
