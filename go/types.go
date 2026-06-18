// Package sdk provides Go type bindings and CGo helpers for the BitValue
// Strategy ABI v4. Import this package in your strategy implementation.
//
// ABI v4 adds state persistence (qb_state_export / qb_state_import /
// qb_state_supported). The pure-Go envelope helpers for those functions live
// in state.go (StateEnvelope, BuildEnvelope, ParseEnvelope, VerifyChecksum);
// the CGo buffer helpers (WriteCString, ReadStateBuffer) live in convert.go.
package sdk

import "time"

// Bar represents one closed K-line bar.
type Bar struct {
	Time     time.Time
	Open     float64
	High     float64
	Low      float64
	Close    float64
	Volume   float64
	Turnover float64
}

// Ticker represents a real-time last-price update.
type Ticker struct {
	Price float64
	Time  time.Time
}

// Position represents the current position held by the execution system.
type Position struct {
	HasPosition bool
	Direction   int     // 1 = long, -1 = short
	Qty         float64
	AvgPrice    float64
}

// Action mirrors the QB_ACTION_* constants from qb_strategy.h.
type Action int

const (
	ActionNoop       Action = 0
	ActionEnterLong  Action = 1
	ActionEnterShort Action = 2
	ActionCloseLong  Action = 3
	ActionCloseShort Action = 4
	ActionFlipLong   Action = 5
	ActionFlipShort  Action = 6
	ActionUpdateProt Action = 7
)

func (a Action) String() string {
	switch a {
	case ActionNoop:
		return "NOOP"
	case ActionEnterLong:
		return "ENTER_LONG"
	case ActionEnterShort:
		return "ENTER_SHORT"
	case ActionCloseLong:
		return "CLOSE_LONG"
	case ActionCloseShort:
		return "CLOSE_SHORT"
	case ActionFlipLong:
		return "FLIP_LONG"
	case ActionFlipShort:
		return "FLIP_SHORT"
	case ActionUpdateProt:
		return "UPDATE_PROT"
	default:
		return "UNKNOWN"
	}
}

// Indicators holds the scalar indicator values emitted with every bar output.
type Indicators struct {
	ATR14    float64
	ATRRank  float64
	ER       float64
	ATRRatio float64
}

// Output is the Go-side representation of qb_out_t.
type Output struct {
	Action     Action
	PSAR       float64
	Indicators Indicators
	TrendDir   int
	TrendBars  int
	// SignalJSON is the JSON-encoded full signal. Set when Action != ActionNoop.
	// Must not exceed QB_SIGNAL_JSON_CAP-1 bytes (4095 bytes).
	SignalJSON []byte
}

// Noop returns an Output with ActionNoop and no signal JSON.
func Noop() Output { return Output{Action: ActionNoop} }
