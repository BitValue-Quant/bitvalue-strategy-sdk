# bitvalue-strategy-sdk — Agent 工作指南

## 仓库定位

`bitvalue-strategy-sdk` 是 BitValue 策略插件的公共 ABI 合约，**public repo**。

职责：
- 定义 `include/qb_strategy.h`（C ABI v4，语言无关；v3 六个生命周期函数 + v4 三个 `qb_state_*` 状态持久化函数）
- 提供各语言 SDK 辅助包（当前：Go；规划中：Python、Rust）
- 不包含任何策略逻辑、交易参数或信号生成代码

下游依赖方：
- `strategies`（私有）：策略实现，编译为 `.so`
- `hermes/signal`（私有）：实盘 runtime，加载 `.so`
- `athena/runner`（私有）：回测 runtime，加载 `.so`

## 目录结构

```
include/qb_strategy.h      ← 唯一 ABI 定义，所有改动必须向后兼容
go/
  go.mod                   ← module: github.com/BitValue-Quant/bitvalue-strategy-sdk/go
  qb_strategy.h            ← include/qb_strategy.h 的副本，供 CGo #include 用
  types.go                 ← Bar / Ticker / Position / Action / Output（纯 Go）
  handle.go                ← NewHandle / LoadHandle / DeleteHandle（runtime/cgo）
  convert.go               ← BarFromC / PosFromC / WriteOut / WriteCString / ReadStateBuffer / CheckABI（CGo）
  state.go                 ← v4 状态信封：StateEnvelope / BuildEnvelope / ParseEnvelope / Validate / Canonicalize（纯 Go）
  state_test.go            ← 信封往返 + CRC32 校验 + canonicalize 确定性测试
python/                    ← 规划中
rust/                      ← 规划中
```

## 开发原则

1. **ABI 向后兼容**：`qb_strategy.h` 中现有 struct 字段不得改变偏移、类型、语义；新字段只追加到尾部。v4 仅**新增** `qb_state_*` 三个函数，未改任何 v3 类型/签名，故 v3 `.so` 仍可被加载
2. **不含策略逻辑**：任何指标计算、入场条件、参数配置都不属于本仓库
3. **Go module 版本**：`go/` 目录是独立 Go module，打 tag 格式为 `go/v0.x.x`（ABI v4 对应 `go/v0.2.0`）
4. **同步 header**：修改 `include/qb_strategy.h` 时必须同步更新 `go/qb_strategy.h`（两份必须字节一致）

## 常用命令

```bash
# 编译验证
cd go && CGO_ENABLED=1 go build ./...

# 运行测试（如有）
cd go && CGO_ENABLED=1 go test ./...

# 打版本 tag
git tag go/v0.1.0
git push origin go/v0.1.0
```

## 与其他仓库的关系

```
bitvalue-strategy-sdk (本仓库, public)
        ↑ go get / vendored
strategies/eth15m    → 实现 ABI，编译 .so
hermes/signal        → soengine 加载 .so，引用 Go SDK 做类型转换
athena/runner        → backtest engine 加载 .so
```

本地开发时在 BitValue 工作区根目录（`../`）维护 `go.work`，将本仓库和下游 module 统一注册，无需 `replace` 指令。
