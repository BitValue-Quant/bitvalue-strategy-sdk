# bitvalue-strategy-sdk

[中文文档](README.zh.md)

BitValue Strategy ABI — the plug-in contract for building compatible quantitative strategies.

This repository defines **only the interface**: data structures and function signatures that a strategy shared library (`.so`) must implement. Your strategy logic stays entirely in your own fork.

Implement your strategy in **Go**, **Python**, or **Rust** — all produce the same `.so` ABI.

---

## Repository Layout

```
bitvalue-strategy-sdk/
├── include/
│   └── qb_strategy.h     ← canonical C ABI header (language-agnostic)
├── go/                   ← Go SDK: CGo bindings + export helpers
├── python/               ← Python SDK: Cython template + type stubs
├── rust/                 ← Rust SDK: trait definition + qb_export! macro
└── README.md
```

---

## Choose Your Language

| Language | Build output | Recommended for |
|----------|-------------|-----------------|
| [Go](#go) | `eth15m.so` via `go build -buildmode=c-shared` | Complex stateful strategies, production use |
| [Python](#python) | `eth15m.so` via Cython | Research-stage strategies, rapid iteration |
| [Rust](#rust) | `libeth15m.so` via `cargo build --release` | Performance-critical indicators, safety guarantees |

All three produce a standard C ABI `.so` loadable by any compatible runtime.

---

## Go

### 1. Fork and set up

```bash
git clone git@github.com:<your-org>/bitvalue-strategy-sdk.git
mkdir -p my-strategy && cd my-strategy
go mod init github.com/<your-org>/my-strategy
go get github.com/BitValue-Quant/bitvalue-strategy-sdk/go
```

### 2. Implement

```go
// strategy.go — your logic here
package main

type MyStrategy struct { /* your state */ }

func New(cfg Config) *MyStrategy { ... }
func (s *MyStrategy) OnBar(bar sdk.Bar, pos sdk.Position) sdk.Output { ... }
func (s *MyStrategy) OnTicker(t sdk.Ticker, pos sdk.Position) sdk.Output { ... }
func (s *MyStrategy) Snapshot() []byte { ... }
```

```go
// exports.go — wire your strategy to the C ABI
package main

/*
#include "../include/qb_strategy.h"
*/
import "C"
import (
    "unsafe"
    sdk "github.com/BitValue-Quant/bitvalue-strategy-sdk/go"
)

//export qb_create
func qb_create(abiVersion C.int, jsonConfig *C.char) unsafe.Pointer {
    // CheckABI accepts both 3 and 4 so an older (v3-only) runtime can still
    // load this v4 .so; a v3 caller simply never invokes the qb_state_* funcs.
    if !sdk.CheckABI(abiVersion) { return nil }
    s, err := New(sdk.ParseConfig(C.GoString(jsonConfig)))
    if err != nil { return nil }
    return sdk.NewHandle(s)
}

//export qb_on_bar
func qb_on_bar(h unsafe.Pointer, bar *C.qb_bar_t, pos *C.qb_position_t, out *C.qb_out_t) C.int {
    s, ok := sdk.LoadHandle[*MyStrategy](h)
    if !ok { return -1 }
    sdk.WriteOut(out, s.OnBar(sdk.BarFromC(bar), sdk.PosFromC(pos)))
    return 0
}

//export qb_on_ticker
func qb_on_ticker(h unsafe.Pointer, t *C.qb_ticker_t, pos *C.qb_position_t, out *C.qb_out_t) C.int {
    s, ok := sdk.LoadHandle[*MyStrategy](h)
    if !ok { return -1 }
    sdk.WriteOut(out, s.OnTicker(sdk.TickerFromC(t), sdk.PosFromC(pos)))
    return 1
}

//export qb_snapshot
func qb_snapshot(h unsafe.Pointer, buf *C.char, cap C.int) C.int {
    s, ok := sdk.LoadHandle[*MyStrategy](h)
    if !ok { return -1 }
    return sdk.WriteCString(buf, int(cap), s.Snapshot())
}

//export qb_name
func qb_name(_ unsafe.Pointer) *C.char { return C.CString("my-strategy") }

//export qb_destroy
func qb_destroy(h unsafe.Pointer) { sdk.DeleteHandle(h) }

func main() {}
```

### 3. Build

```bash
CGO_ENABLED=1 GOOS=linux GOARCH=amd64 \
  go build -buildmode=c-shared \
  -o my-strategy-v1.0.0-linux-amd64.so ./...
```

---

## Python

Uses [Cython](https://cython.org/) to export C-compatible symbols from Python code.

### 1. Fork and set up

```bash
pip install cython bitvalue-strategy-sdk
# copy python/template/ into your project
cp -r bitvalue-strategy-sdk/python/template/ my-strategy/
cd my-strategy
```

### 2. Implement

```python
# strategy.py — your logic here
from dataclasses import dataclass
from qb_strategy import Bar, Position, Output, Action

@dataclass
class Config:
    atr_length: int = 14
    er_threshold: float = 50.0

class MyStrategy:
    def __init__(self, cfg: Config):
        self.cfg = cfg
        # init your indicators

    def on_bar(self, bar: Bar, pos: Position) -> Output:
        # your signal logic
        return Output(action=Action.NOOP)

    def on_ticker(self, price: float, pos: Position) -> Output:
        return Output(action=Action.NOOP)

    def snapshot(self) -> dict:
        return {}
```

```python
# exports.py — filled in by the SDK template, you rarely touch this
from qb_strategy.exporter import export_strategy
from strategy import MyStrategy, Config
export_strategy(MyStrategy, Config, name="my-strategy")
```

### 3. Build

```bash
python setup.py build_ext --inplace
# outputs: my_strategy.so (Cython-compiled, C ABI compatible)
```

---

## Rust

Uses `cdylib` crate type and the `qb_export!` macro to generate all C exports from a single trait implementation.

### 1. Fork and set up

```bash
cargo new --lib my-strategy
cd my-strategy
# add to Cargo.toml:
#   [lib]
#   crate-type = ["cdylib"]
#   [dependencies]
#   bitvalue-strategy-sdk = { git = "https://github.com/BitValue-Quant/bitvalue-strategy-sdk" }
```

### 2. Implement

```rust
// src/lib.rs
use bitvalue_strategy_sdk::{Bar, Position, Output, Action, QbStrategy, qb_export};
use serde::Deserialize;

#[derive(Deserialize)]
struct Config {
    atr_length: usize,
    er_threshold: f64,
}

struct MyStrategy {
    cfg: Config,
    // your indicator state
}

impl QbStrategy for MyStrategy {
    type Config = Config;

    fn new(cfg: Self::Config) -> Self {
        MyStrategy { cfg, /* init indicators */ }
    }

    fn on_bar(&mut self, bar: &Bar, pos: &Position) -> Output {
        // your signal logic
        Output { action: Action::Noop, ..Default::default() }
    }

    fn on_ticker(&mut self, price: f64, pos: &Position) -> Output {
        Output::noop()
    }

    fn snapshot(&self) -> serde_json::Value {
        serde_json::json!({})
    }

    fn name() -> &'static str { "my-strategy" }
}

// generates all qb_create / qb_on_bar / qb_on_ticker / qb_snapshot / qb_name / qb_destroy exports
qb_export!(MyStrategy);
```

### 3. Build

```bash
cargo build --release
# outputs: target/release/libmy_strategy.so
```

---

## ABI Reference

Full specification: [`include/qb_strategy.h`](include/qb_strategy.h)

### Input types

| Type | Description |
|------|-------------|
| `qb_bar_t` | One closed K-line: timestamp (ms), OHLCV, turnover |
| `qb_ticker_t` | Real-time last price tick |
| `qb_position_t` | Current position: direction (±1), qty, avg\_price |

### Output (`qb_out_t`)

| Field | Type | Description |
|-------|------|-------------|
| `action` | `int` | `QB_ACTION_*` (NOOP / ENTER\_LONG / ENTER\_SHORT / CLOSE\_LONG / CLOSE\_SHORT / FLIP\_LONG / FLIP\_SHORT) |
| `psar` | `double` | PSAR value for charting |
| `atr14` | `double` | ATR(14) |
| `atr_rank` | `double` | ATR percentile rank (0–100) |
| `er` | `double` | Kaufman Efficiency Ratio |
| `atr_ratio` | `double` | ATR(14) / ATR(300) |
| `trend_dir` | `int` | 1 = long trend, −1 = short trend |
| `trend_bars` | `int` | Consecutive bars in current trend |
| `signal_json` | `char[4096]` | Full signal JSON (set when `action != NOOP`) |
| `signal_json_len` | `int` | Bytes written to `signal_json` |

### Action codes

```c
#define QB_ACTION_NOOP         0
#define QB_ACTION_ENTER_LONG   1
#define QB_ACTION_ENTER_SHORT  2
#define QB_ACTION_CLOSE_LONG   3
#define QB_ACTION_CLOSE_SHORT  4
#define QB_ACTION_FLIP_LONG    5
#define QB_ACTION_FLIP_SHORT   6
#define QB_ACTION_UPDATE_PROT  7
```

### Functions your `.so` must export

| Function | Signature |
|----------|-----------|
| `qb_create` | `void* (int abi_version, const char* json_config)` |
| `qb_on_bar` | `int (void* h, const qb_bar_t*, const qb_position_t*, qb_out_t*)` |
| `qb_on_ticker` | `int (void* h, const qb_ticker_t*, const qb_position_t*, qb_out_t*)` |
| `qb_snapshot` | `int (void* h, char* buf, int cap)` |
| `qb_name` | `const char* (void* h)` |
| `qb_destroy` | `void (void* h)` |
| `qb_state_export` (v4) | `int (void* h, char* buf, int cap)` |
| `qb_state_import` (v4) | `int (void* h, const char* buf, int len)` |
| `qb_state_supported` (v4) | `int (void* h)` |

The first six are mandatory in every ABI version. The three `qb_state_*`
functions are ABI v4: a pure v3 `.so` omits them and runtimes fall back to
warmup replay. See **ABI v4 state persistence** below.

---

## `signal_json` format

Populate when `action != QB_ACTION_NOOP`. Runtimes that only need scalar fields (e.g. backtesting) can skip this field.

```json
{
  "signal_id":      "my-strategy-ETHUSDT-15m-20260523T080000Z-ENTER_LONG-v1",
  "strategy_name":  "my-strategy",
  "action":         "ENTER_LONG",
  "position_side":  "LONG",
  "price_ref":      2540.5,
  "desired_position": { "target_side": "LONG", "target_notional_pct": 1.0 },
  "desired_orders": [
    { "purpose": "TP", "order_type": "LIMIT",       "price_offset_pct":  0.05, "qty_percent": 0.5, "reduce_only": true },
    { "purpose": "SL", "order_type": "STOP_MARKET", "price_offset_pct": -0.03, "qty_percent": 1.0, "reduce_only": true }
  ],
  "indicators": { "atr14": 45.3, "atr_rank": 82.5, "er": 55.1 }
}
```

---

## ABI v4 state persistence

ABI v4 adds three functions that let a runtime snapshot and restore the full
engine state across a process restart — avoiding warmup replay and the loss of
path-dependent state (retest counters, virtual position, dual SL prices). Spec:
[`tech-design/strategy-sdk/abi-v4-state-persistence.md`](https://github.com/BitValue-Quant/genie/blob/main/tech-design/strategy-sdk/abi-v4-state-persistence.md).

The SDK provides pure-Go envelope helpers so strategies don't reimplement the
wire format or checksum:

```go
//export qb_state_export
func qb_state_export(h unsafe.Pointer, buf *C.char, cap C.int) C.int {
    s, ok := sdk.LoadHandle[*MyStrategy](h)
    if !ok { return sdk.ExportErr }
    blob, err := sdk.BuildEnvelope(sdk.EnvelopeMeta{
        StrategyName: s.Name(), StrategyVersion: s.Version(),
        ExportedAtUnixMs: nowMs(), LastBarCloseUnixMs: s.LastBarCloseMs(), BarCount: s.BarCount(),
    }, s.StateSnapshot())
    if err != nil { return sdk.ExportErr }
    // WriteStateExport returns ExportErrBufTooSmall (-2) without truncating when
    // buf can't hold the whole envelope, so the runtime retries with a larger buf.
    return sdk.WriteStateExport(buf, cap, blob)
}

//export qb_state_import
func qb_state_import(h unsafe.Pointer, buf *C.char, blen C.int) C.int {
    s, ok := sdk.LoadHandle[*MyStrategy](h)
    if !ok { return sdk.StateErrMalformed }
    env, err := sdk.ParseEnvelope(sdk.ReadStateBuffer(buf, blen))
    if err != nil { return sdk.StateErrMalformed }
    if code := env.Validate(s.Name()); code != sdk.StateOK { return C.int(code) }
    // strategy_version compat is strategy-defined:
    if !s.AcceptsStateVersion(env.StrategyVersion) { return sdk.StateErrIdentity }
    var scratch MyState
    if err := json.Unmarshal(env.State, &scratch); err != nil { return sdk.StateErrMalformed }
    s.RestoreFrom(scratch) // atomic swap: validate everything first, then assign
    return sdk.StateOK
}

//export qb_state_supported
func qb_state_supported(h unsafe.Pointer) C.int { return 1 }
```

`import` MUST be atomic: on any non-zero return the engine state must be
unchanged. The envelope's `checksum_crc32` is an IEEE CRC32 over the canonical
encoding of the inner `state` object (`sdk.Canonicalize`), so a consumer in any
language can recompute and verify it.

---

## ABI Stability

- **v3 types are stable**: `qb_bar_t` / `qb_position_t` / `qb_out_t` existing
  fields will not change offset, type, or semantics.
- **v4 is additive**: it adds the three `qb_state_*` functions only; no v3 type
  or function signature changed, so a v3 `.so` still loads and runs unchanged.
- New struct fields are appended to tails only.
- `signal_json` schema evolves freely; consumers parse with `omitempty`-style tolerance.

---

## License

MIT — fork freely, keep your strategy logic private.
