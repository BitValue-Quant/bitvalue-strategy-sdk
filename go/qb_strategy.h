// BitValue Strategy ABI v4
// https://github.com/BitValue-Quant/bitvalue-strategy-sdk
//
// A strategy shared library (.so) must export the six v3 lifecycle functions
// plus the three v4 state-persistence functions defined here (nine total).
// Implement in Go (CGo), Python (Cython), or Rust (cdylib).
//
// Backward compatibility: a v4 .so MUST accept abi_version 3 or 4 in qb_create
// (see below). A pure v3 .so omits the qb_state_* symbols entirely; loaders
// MUST probe their presence via dlsym and fall back to warmup replay when
// absent — never treat a missing qb_state_* symbol as a load error.

#pragma once
#include <stdint.h>
#include <stddef.h>

#define QB_ABI_VERSION 4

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
// abi_version: the caller's ABI version. A v4 strategy MUST accept both 3 and
//   4 and return NULL for anything else. When called with abi_version=3 the
//   engine still works; the v4 state APIs are compiled in but a v3 caller will
//   never invoke them. This is the backward-compat contract that lets an older
//   (v3-only) hermes load a v4 .so unchanged.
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

// ── State persistence (ABI v4+) ───────────────────────────────────────────────
//
// These three functions let a runtime snapshot and restore the full engine
// state across a process restart, avoiding warmup replay and the loss of
// path-dependent state (retest counters, virtual position, dual SL prices).
//
// A pure v3 .so does NOT export these symbols. Loaders MUST resolve them with
// dlsym and treat absence as "state persistence unsupported", not an error.
// See the state envelope format in the SDK Go helpers (sdk.StateEnvelope) and
// tech-design/strategy-sdk/abi-v4-state-persistence.md.

// Export current engine state as a JSON blob into a caller-allocated buffer.
//
// The returned JSON conforms to the qb_state_v4 envelope and contains all
// state required to resume signal generation without warmup replay.
//
// Returns:
//   >= 0   : bytes written (excluding null terminator)
//   -1     : generic error
//   -2     : buffer too small (caller should retry with a larger buf)
//
// The required buf_cap is strategy-specific but for SOXL/ETH15M is < 64KB.
// Conservative default: 65536.
int qb_state_export(void* handle, char* buf, int buf_cap);

// Import a previously exported state. After this call the engine is in the
// same state as the source engine was when qb_state_export returned.
//
// buf:     JSON bytes conforming to the qb_state_v4 envelope. The caller
//          null-terminates at index buf_len (allocation is buf_len+1 bytes);
//          the strategy MUST read at most buf_len bytes (mirrors v3
//          signal_json_len semantics — length excludes the null terminator).
// buf_len: byte length excluding the null terminator.
//
// Transactionality: import MUST be atomic. On any non-zero return the engine
// state MUST be identical to what it was before the call (no partial restore).
// Implement by parsing into a scratch struct, validating everything, then
// swapping into the live engine in a single assignment.
//
// The strategy MUST validate: envelope.abi_version compatibility,
// envelope.strategy_name == qb_name(handle), envelope.strategy_version
// compatibility (strategy-defined), and envelope.checksum_crc32 over the
// canonical encoding of the inner state object.
//
// Returns:
//   0      : restored successfully
//   -1     : malformed JSON or schema mismatch
//   -2     : abi_version too old / too new
//   -3     : strategy_name or strategy_version mismatch
//   -4     : state corruption detected (checksum or invariant violation)
int qb_state_import(void* handle, const char* buf, int buf_len);

// Returns 1 if the .so implements ABI v4 state persistence, 0 if it only
// supports v3 (i.e. qb_state_export/import are stubs returning -1).
//
// This function is itself optional — a pure v3 .so does NOT export it. A
// loader MUST probe its presence via dlsym BEFORE calling, then call it once
// (after qb_create succeeds) to decide between restore-from-snapshot and
// warmup-from-history.
//
// The handle parameter is mandatory even though the current spec expects a
// fixed return value; it reserves room for per-instance capability decisions.
int qb_state_supported(void* handle);
