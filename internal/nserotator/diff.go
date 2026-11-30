package nserotator

import (
	"math"
	"sort"
)

// DiffResult is the order plan for one run.
type DiffResult struct {
	Sells []Order
	Buys  []Order
	Holds []string
	// Frozen are held-but-untradeable symbols, reported so the position stays
	// visible but deliberately absent from Sells, Buys and Holds.
	Frozen []string
	// Kept are rank exits left unsold because the gain over average cost is
	// under minSellProfit. They are not holds: the rank rule did not keep them.
	Kept []KeptLoss
}

// minSellProfit is the gain over average cost required before a rank exit
// becomes a sell. 0.20 means the last price must be at least 20% above the
// average. A missing price or average does not clear the bar.
const minSellProfit = 0.20

// KeptLoss is a holding the rank rule would sell, retained because it is below cost.
type KeptLoss struct {
	Symbol    string  `json:"symbol"`
	Qty       int64   `json:"qty"`
	AvgPrice  float64 `json:"avg_price"`
	LastClose float64 `json:"last_close"`
}

// BuildOrders diffs target picks against current holdings (spec 20 §Algorithm):
//   - SELL: held symbol not in target (full quantity), unless keep says the
//     gain over average cost is under 20%. Regime=cash ⇒ target is empty ⇒
//     every held name that is not kept becomes a SELL.
//   - BUY: target symbol not held; qty = floor(capital/topK/lastClose).
//   - HOLD: in both — never resized (no-rebalance decision).
//   - FROZEN: held and in frozen — reported, never traded either way.
//   - KEPT: in keep — rank exit suppressed because profit is under 20%.
//
// lastClose must contain prices for all target symbols; SELLs of symbols with
// no known price get ApproxValue 0 (still listed — user knows their position).
func BuildOrders(holdings []Holding, target []string, lastClose map[string]float64, capitalINR float64, topK int, frozen, keep map[string]bool) DiffResult {
	inTarget := map[string]bool{}
	for _, t := range target {
		inTarget[t] = true
	}
	held := map[string]Holding{}
	for _, h := range holdings {
		held[h.Symbol] = h
	}

	var res DiffResult
	for _, h := range holdings {
		if frozen[h.Symbol] {
			res.Frozen = append(res.Frozen, h.Symbol)
			continue
		}
		if inTarget[h.Symbol] {
			res.Holds = append(res.Holds, h.Symbol)
			continue
		}
		px := lastClose[h.Symbol]
		if keep[h.Symbol] {
			res.Kept = append(res.Kept, KeptLoss{
				Symbol: h.Symbol, Qty: h.Qty, AvgPrice: h.AvgPrice, LastClose: px,
			})
			continue
		}
		res.Sells = append(res.Sells, Order{
			Side:        "SELL",
			Symbol:      h.Symbol,
			Qty:         h.Qty,
			LastClose:   px,
			ApproxValue: orderApproxValue(h.Qty, px),
		})
	}
	if topK <= 0 {
		topK = len(target)
	}
	perSlot := 0.0
	if topK > 0 {
		perSlot = capitalINR / float64(topK)
	}
	for _, t := range target {
		if _, ok := held[t]; ok {
			continue
		}
		if frozen[t] {
			continue // unreachable via Run (frozen names leave the rankings), but
			// BuildOrders is called directly in tests and must not emit a buy.
		}
		px := lastClose[t]
		if px <= 0 {
			continue // no price, no buy — flagged upstream as excluded
		}
		qty := int64(math.Floor(perSlot / px))
		if qty <= 0 {
			continue // slot smaller than one share (e.g. MRF) — skip, note upstream
		}
		res.Buys = append(res.Buys, Order{
			Side:        "BUY",
			Symbol:      t,
			Qty:         qty,
			LastClose:   px,
			ApproxValue: orderApproxValue(qty, px),
		})
	}
	sort.Slice(res.Sells, func(i, j int) bool { return res.Sells[i].Symbol < res.Sells[j].Symbol })
	sort.Slice(res.Buys, func(i, j int) bool { return res.Buys[i].Symbol < res.Buys[j].Symbol })
	sort.Strings(res.Holds)
	sort.Strings(res.Frozen)
	sort.Slice(res.Kept, func(i, j int) bool { return res.Kept[i].Symbol < res.Kept[j].Symbol })
	return res
}

// RetainBelowMinProfit removes a rank exit from the sell list unless the last
// price is at least minSellProfit above the holding's average cost. Each
// retained name displaces one new buy — a target symbol that is not currently
// held — taken from the end of the target, so the book does not grow by a
// slot. When no new buy remains to drop, the name is still kept. A missing
// price or average does not clear the profit bar. Frozen names are left to
// the frozen path.
func RetainBelowMinProfit(target []string, holdings []Holding, lastClose map[string]float64, frozen map[string]bool) (out []string, retained []string) {
	held := make(map[string]bool, len(holdings))
	for _, h := range holdings {
		held[h.Symbol] = true
	}
	inTarget := make(map[string]bool, len(target))
	for _, t := range target {
		inTarget[t] = true
	}
	for _, h := range holdings {
		if frozen[h.Symbol] || inTarget[h.Symbol] {
			continue
		}
		if !profitAtLeast(h.AvgPrice, lastClose[h.Symbol], minSellProfit) {
			retained = append(retained, h.Symbol)
		}
	}
	if len(retained) == 0 {
		return target, nil
	}
	out = append([]string(nil), target...)
	drop := len(retained)
	for drop > 0 && len(out) > 0 {
		idx := -1
		for i := len(out) - 1; i >= 0; i-- {
			if !held[out[i]] {
				idx = i
				break
			}
		}
		if idx < 0 {
			break
		}
		out = append(out[:idx], out[idx+1:]...)
		drop--
	}
	return out, retained
}

func profitAtLeast(avg, px, min float64) bool {
	if avg <= 0 || px <= 0 {
		return false
	}
	return (px-avg)/avg >= min
}

func orderApproxValue(qty int64, price float64) float64 {
	return math.Round(float64(qty) * price)
}
