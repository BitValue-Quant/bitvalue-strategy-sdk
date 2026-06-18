package sdk

/*
#include "qb_strategy.h"
#include <string.h>
*/
import "C"
import (
	"time"
	"unsafe"
)

// BarFromC converts a C qb_bar_t pointer to a Go Bar.
func BarFromC(b *C.qb_bar_t) Bar {
	return Bar{
		Time:     time.UnixMilli(int64(b.ts_ms)),
		Open:     float64(b.open),
		High:     float64(b.high),
		Low:      float64(b.low),
		Close:    float64(b.close),
		Volume:   float64(b.volume),
		Turnover: float64(b.turnover),
	}
}

// TickerFromC converts a C qb_ticker_t pointer to a Go Ticker.
func TickerFromC(t *C.qb_ticker_t) Ticker {
	return Ticker{
		Price: float64(t.price),
		Time:  time.UnixMilli(int64(t.ts_ms)),
	}
}

// PosFromC converts a C qb_position_t pointer to a Go Position.
// A nil pointer is treated as a flat position.
func PosFromC(p *C.qb_position_t) Position {
	if p == nil || p.has_position == 0 {
		return Position{}
	}
	return Position{
		HasPosition: true,
		Direction:   int(p.direction),
		Qty:         float64(p.qty),
		AvgPrice:    float64(p.avg_price),
	}
}

// WriteOut writes a Go Output into a caller-allocated C qb_out_t.
func WriteOut(out *C.qb_out_t, o Output) {
	out.action = C.int(o.Action)
	out.psar = C.double(o.PSAR)
	out.atr14 = C.double(o.Indicators.ATR14)
	out.atr_rank = C.double(o.Indicators.ATRRank)
	out.er = C.double(o.Indicators.ER)
	out.atr_ratio = C.double(o.Indicators.ATRRatio)
	out.trend_dir = C.int(o.TrendDir)
	out.trend_bars = C.int(o.TrendBars)

	if len(o.SignalJSON) > 0 {
		n := len(o.SignalJSON)
		cap := int(C.QB_SIGNAL_JSON_CAP) - 1
		if n > cap {
			n = cap
		}
		C.memcpy(unsafe.Pointer(&out.signal_json[0]), unsafe.Pointer(&o.SignalJSON[0]), C.size_t(n))
		out.signal_json[n] = 0
		out.signal_json_len = C.int(n)
	} else {
		out.signal_json_len = 0
	}
}

// WriteCString writes data into a caller-allocated C char buffer.
// Returns bytes written (excluding null terminator), or -1 on error.
//
// NOTE: when data does not fit, WriteCString TRUNCATES and returns the
// truncated length (a positive number). This is what qb_snapshot wants — its
// caller detects truncation via the grow-and-retry loop (n == bufCap-1) and
// retries with a bigger buffer. It is the WRONG behavior for qb_state_export,
// whose ABI contract demands a -2 return on overflow. Use WriteStateExport
// there instead.
func WriteCString(buf *C.char, bufCap int, data []byte) C.int {
	if buf == nil || bufCap <= 0 {
		return -1
	}
	n := len(data)
	if n == 0 {
		*buf = 0
		return 0
	}
	if n >= bufCap {
		n = bufCap - 1
	}
	C.memcpy(unsafe.Pointer(buf), unsafe.Pointer(&data[0]), C.size_t(n))
	// null-terminate
	*(*C.char)(unsafe.Pointer(uintptr(unsafe.Pointer(buf)) + uintptr(n))) = 0
	return C.int(n)
}

// WriteStateExport writes a state-envelope blob into a qb_state_export output
// buffer per the ABI v4 contract:
//
//	>= 0 : bytes written (excluding the null terminator)
//	-2   : buffer too small — the blob was NOT written; the runtime must retry
//	       with a larger buffer (ExportErrBufTooSmall)
//	-1   : nil buffer / non-positive capacity (ExportErr)
//
// Unlike WriteCString it never truncates: returning a truncated-but-positive
// length would make the runtime persist an invalid (cut-off) JSON envelope and
// believe the export succeeded. Use this in every qb_state_export.
func WriteStateExport(buf *C.char, bufCap C.int, blob []byte) C.int {
	if buf == nil {
		return ExportErr
	}
	if code := stateExportCode(len(blob), int(bufCap)); code < 0 {
		return C.int(code) // never write a truncated envelope
	}
	return WriteCString(buf, int(bufCap), blob)
}

// CheckABI returns true if the caller's ABI version is compatible with a v4
// strategy. A v4 .so MUST accept abi_version 3 or 4: a v3 caller never invokes
// the qb_state_* functions, so the same engine serves both. Anything else is
// rejected (qb_create should return NULL).
func CheckABI(callerVersion C.int) bool {
	return abiCompatible(int(callerVersion))
}

// ReadStateBuffer copies bufLen bytes from a C char buffer into a fresh Go
// slice, for use inside qb_state_import. It reads exactly bufLen bytes and
// ignores any null terminator (mirrors v3 signal_json_len semantics). Returns
// nil for a nil buffer or non-positive length.
func ReadStateBuffer(buf *C.char, bufLen C.int) []byte {
	if buf == nil || bufLen <= 0 {
		return nil
	}
	return C.GoBytes(unsafe.Pointer(buf), bufLen)
}
