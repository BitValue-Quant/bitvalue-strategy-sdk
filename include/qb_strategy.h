// BitValue Strategy ABI v3
// https://github.com/BitValue-Quant/bitvalue-strategy-sdk
//
// A strategy shared library (.so) must export all six functions defined here.
// Implement in Go (CGo), Python (Cython), or Rust (cdylib).

#pragma once
#include <stdint.h>
#include <stddef.h>

#define QB_ABI_VERSION 3

// ── Input types ───────────────────────────────────────────────────────────────

// One closed K-line bar.
typedef struct {
    int64_t ts_ms;      // bar close time, unix milliseconds
    double  open;
    double  high;
    double  low;
    double  close;
    double  volume;
    double  turnover;   // quote volume; 0 if unavailable
} qb_bar_t;

// Real-time last-price tick (for intrabar / retest guard logic).
typedef struct {
    double  price;
    int64_t ts_ms;
} qb_ticker_t;

// Current position held by the execution system.
// Pass NULL to indicate a flat position.
typedef struct {
    int    has_position; // 1 = in position, 0 = flat
    int    direction;    // 1 = long, -1 = short (ignored when has_position=0)
    double qty;
    double avg_price;
} qb_position_t;

// ── Action codes ──────────────────────────────────────────────────────────────

#define QB_ACTION_NOOP         0
#define QB_ACTION_ENTER_LONG   1
#define QB_ACTION_ENTER_SHORT  2
#define QB_ACTION_CLOSE_LONG   3
#define QB_ACTION_CLOSE_SHORT  4
#define QB_ACTION_FLIP_LONG    5
#define QB_ACTION_FLIP_SHORT   6
#define QB_ACTION_UPDATE_PROT  7  // update protection orders only

// ── Output type ───────────────────────────────────────────────────────────────

// Maximum bytes the strategy may write into qb_out_t.signal_json.
#define QB_SIGNAL_JSON_CAP 4096

// Signal output from one qb_on_bar or qb_on_ticker call.
//
// Scalar indicator fields are always populated (even when action=NOOP) so
// that backtesting runtimes can track indicator state without parsing JSON.
//
// signal_json is populated only when action != QB_ACTION_NOOP. It must contain
// a null-terminated JSON string of at most QB_SIGNAL_JSON_CAP-1 bytes.
//
// The caller pre-allocates this struct (stack allocation is fine).
// The strategy must not retain a pointer to it after the function returns.
typedef struct {
    // ── Action ──────────────────────────────────────────────────────────────
    int    action;           // QB_ACTION_*

    // ── Indicator snapshot (always set) ─────────────────────────────────────
    double psar;             // custom ATR-PSAR value
    double atr14;            // ATR(14), Wilder RMA
    double atr_rank;         // percentile rank of ATR/close over 300 bars (0–100)
    double er;               // Kaufman Efficiency Ratio
    double atr_ratio;        // atr14 / atr(300)
    int    trend_dir;        // 1 = long trend, -1 = short trend
    int    trend_bars;       // consecutive bars in current trend direction

    // ── Rich signal (set when action != NOOP) ───────────────────────────────
    char   signal_json[QB_SIGNAL_JSON_CAP];
    int    signal_json_len;  // bytes written, not counting null terminator
} qb_out_t;

// ── Lifecycle functions ───────────────────────────────────────────────────────

// Create a strategy instance.
//
// abi_version: caller passes QB_ABI_VERSION; strategy validates compatibility.
// json_config: UTF-8 JSON with strategy parameters (strategy-defined schema).
//
// Returns an opaque handle on success, NULL on failure.
// The handle is valid until qb_destroy is called.
void* qb_create(int abi_version, const char* json_config);

// Process one closed bar.
//
// pos may be NULL (treated as flat, has_position=0).
// out must be caller-allocated and zeroed before the call.
//
// Returns 0 on success, -1 on error.
int qb_on_bar(void*                handle,
              const qb_bar_t*      bar,
              const qb_position_t* pos,
              qb_out_t*            out);

// Process a real-time ticker update (intrabar / retest guard).
// Only valid after at least one successful qb_on_bar call.
//
// Returns  1 if an action was emitted into out,
//          0 if NOOP (out is not modified),
//         -1 on error.
int qb_on_ticker(void*                handle,
                 const qb_ticker_t*   ticker,
                 const qb_position_t* pos,
                 qb_out_t*            out);

// Write the current strategy snapshot as JSON into buf.
// buf must be caller-allocated with at least buf_cap bytes.
//
// Returns bytes written (excluding null terminator), -1 on error.
int qb_snapshot(void* handle, char* buf, int buf_cap);

// Returns the strategy name as a static C string.
// The returned pointer is valid for the lifetime of the .so.
const char* qb_name(void* handle);

// Destroy a strategy instance and release all associated resources.
// After this call the handle is invalid.
void qb_destroy(void* handle);
