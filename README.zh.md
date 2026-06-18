# bitvalue-strategy-sdk

BitValue 策略 ABI —— 开发兼容量化策略的插件合约。

本仓库只定义**接口**：策略共享库（`.so`）必须实现的数据结构和函数签名。你的策略逻辑完全保留在你自己的 fork 中。

支持 **Go**、**Python**、**Rust** 三种语言实现，产物均为标准 C ABI `.so`。

---

## 仓库结构

```
bitvalue-strategy-sdk/
├── include/
│   └── qb_strategy.h     ← 标准 C ABI 头文件（语言无关）
├── go/                   ← Go SDK：CGo 类型绑定 + export 辅助函数
├── python/               ← Python SDK：Cython 模板 + 类型 stub（即将支持）
├── rust/                 ← Rust SDK：trait 定义 + qb_export! 宏（即将支持）
└── README.md
```

---

## 选择你的语言

| 语言 | 构建产物 | 适用场景 |
|------|---------|---------|
| [Go](#go) | `eth15m.so`（`go build -buildmode=c-shared`） | 复杂有状态策略，生产环境首选 |
| [Python](#python) | `eth15m.so`（Cython 编译） | 研究阶段，快速迭代 |
| [Rust](#rust) | `libeth15m.so`（`cargo build --release`） | 高性能指标计算，强类型安全 |

---

## Go

### 1. Fork 并初始化

```bash
git clone git@github.com:<your-org>/bitvalue-strategy-sdk.git
mkdir -p my-strategy && cd my-strategy
go mod init github.com/<your-org>/my-strategy
go get github.com/BitValue-Quant/bitvalue-strategy-sdk/go
```

### 2. 实现策略逻辑

```go
// strategy.go — 你的策略逻辑
package main

type MyStrategy struct { /* 你的指标状态 */ }

func New(cfg Config) *MyStrategy { ... }
func (s *MyStrategy) OnBar(bar sdk.Bar, pos sdk.Position) sdk.Output { ... }
func (s *MyStrategy) OnTicker(t sdk.Ticker, pos sdk.Position) sdk.Output { ... }
func (s *MyStrategy) Snapshot() []byte { ... }
```

```go
// exports.go — 将策略接入 C ABI
package main

/*
#include "../include/qb_strategy.h"
*/
import "C"
import (
    "unsafe"
    sdk "github.com/BitValue-Quant/bitvalue-strategy-sdk/go"
)

var reg = sdk.NewRegistry[*MyStrategy]()  // 即将在 sdk 中提供

//export qb_create
func qb_create(abiVersion C.int, jsonConfig *C.char) unsafe.Pointer {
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
    o := s.OnTicker(sdk.TickerFromC(t), sdk.PosFromC(pos))
    if o.Action == sdk.ActionNoop { return 0 }
    sdk.WriteOut(out, o)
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

### 3. 编译

```bash
CGO_ENABLED=1 GOOS=linux GOARCH=amd64 \
  go build -buildmode=c-shared \
  -o my-strategy-v1.0.0-linux-amd64.so ./...
```

---

## Python

（即将支持，基于 Cython）

---

## Rust

（即将支持，基于 `cdylib` + `qb_export!` 宏）

---

## ABI 参考

完整规范：[`include/qb_strategy.h`](include/qb_strategy.h)

### 输入类型

| 类型 | 说明 |
|------|------|
| `qb_bar_t` | 一根闭合 K 线：时间戳（毫秒）、OHLCV、成交额 |
| `qb_ticker_t` | 实时最新价 tick |
| `qb_position_t` | 当前持仓：方向（±1）、数量、均价 |

### 输出（`qb_out_t`）

| 字段 | 类型 | 说明 |
|------|------|------|
| `action` | `int` | `QB_ACTION_*`（NOOP / ENTER\_LONG / ENTER\_SHORT / CLOSE\_LONG / CLOSE\_SHORT / FLIP\_LONG / FLIP\_SHORT） |
| `psar` | `double` | ATR-PSAR 值（用于图表展示） |
| `atr14` | `double` | ATR(14) |
| `atr_rank` | `double` | ATR 百分位排名（0–100） |
| `er` | `double` | Kaufman 效率比率 |
| `atr_ratio` | `double` | ATR(14) / ATR(300) |
| `trend_dir` | `int` | 1 = 多头趋势，-1 = 空头趋势 |
| `trend_bars` | `int` | 当前趋势方向持续 bar 数 |
| `signal_json` | `char[4096]` | 完整信号 JSON（action != NOOP 时填写） |
| `signal_json_len` | `int` | signal_json 实际写入字节数 |

### Action 枚举

```c
#define QB_ACTION_NOOP         0   // 无操作
#define QB_ACTION_ENTER_LONG   1   // 开多
#define QB_ACTION_ENTER_SHORT  2   // 开空
#define QB_ACTION_CLOSE_LONG   3   // 平多
#define QB_ACTION_CLOSE_SHORT  4   // 平空
#define QB_ACTION_FLIP_LONG    5   // 反手做多
#define QB_ACTION_FLIP_SHORT   6   // 反手做空
#define QB_ACTION_UPDATE_PROT  7   // 更新保护单
```

### 必须导出的函数

| 函数 | 签名 |
|------|------|
| `qb_create` | `void* (int abi_version, const char* json_config)` |
| `qb_on_bar` | `int (void* h, const qb_bar_t*, const qb_position_t*, qb_out_t*)` |
| `qb_on_ticker` | `int (void* h, const qb_ticker_t*, const qb_position_t*, qb_out_t*)` |
| `qb_snapshot` | `int (void* h, char* buf, int cap)` |
| `qb_name` | `const char* (void* h)` |
| `qb_destroy` | `void (void* h)` |
| `qb_state_export`（v4） | `int (void* h, char* buf, int cap)` |
| `qb_state_import`（v4） | `int (void* h, const char* buf, int len)` |
| `qb_state_supported`（v4） | `int (void* h)` |

前六个在所有 ABI 版本都必须导出。三个 `qb_state_*` 是 ABI v4 新增：纯 v3 `.so` 不导出它们，runtime 探测缺失后回退 warmup replay。详见下文 **ABI v4 状态持久化**。

---

## signal_json 格式

`action != QB_ACTION_NOOP` 时填写，供实盘 runtime 反序列化为完整信号。回测 runtime 可直接忽略此字段，只读 scalar 字段。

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

## ABI v4 状态持久化

ABI v4 新增三个函数，让 runtime 在进程重启前后快照并恢复完整引擎状态——避免 warmup replay，也不丢失路径依赖状态（回踩计数、virtual position、双向 SL 价格）。规范见 [`tech-design/strategy-sdk/abi-v4-state-persistence.md`](https://github.com/BitValue-Quant/genie/blob/main/tech-design/strategy-sdk/abi-v4-state-persistence.md)。

SDK 提供纯 Go 信封辅助，策略无需重复实现 wire 格式与校验：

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
    n := sdk.WriteCString(buf, int(cap), blob)
    if n < 0 { return sdk.ExportErrBufTooSmall } // buf 太小 -> 调用方放大重试
    return n
}

//export qb_state_import
func qb_state_import(h unsafe.Pointer, buf *C.char, blen C.int) C.int {
    s, ok := sdk.LoadHandle[*MyStrategy](h)
    if !ok { return sdk.StateErrMalformed }
    env, err := sdk.ParseEnvelope(sdk.ReadStateBuffer(buf, blen))
    if err != nil { return sdk.StateErrMalformed }
    if code := env.Validate(s.Name()); code != sdk.StateOK { return C.int(code) }
    if !s.AcceptsStateVersion(env.StrategyVersion) { return sdk.StateErrIdentity } // strategy_version 兼容由策略自定
    var scratch MyState
    if err := json.Unmarshal(env.State, &scratch); err != nil { return sdk.StateErrMalformed }
    s.RestoreFrom(scratch) // 事务性：先全部校验，再单次赋值替换
    return sdk.StateOK
}

//export qb_state_supported
func qb_state_supported(h unsafe.Pointer) C.int { return 1 }
```

`import` 必须事务性：任何非零返回时引擎状态必须与调用前一致。信封 `checksum_crc32` 是对内层 `state` 对象 canonical 编码（`sdk.Canonicalize`）的 IEEE CRC32，任何语言的消费方都能重算校验。

---

## ABI 稳定性承诺

- **v3 类型稳定**：`qb_bar_t`、`qb_position_t`、`qb_out_t` 现有字段的偏移、类型、语义不会改变
- **v4 为纯增量**：仅新增三个 `qb_state_*` 函数，未改任何 v3 类型/签名，故 v3 `.so` 仍可被加载运行
- 新字段只追加到 struct 尾部
- `signal_json` JSON schema 可自由演进，消费方按 `omitempty` 风格宽松解析

---

## 许可证

MIT —— 可自由 fork，策略逻辑保持私有。
