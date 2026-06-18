package sdk

// ABI v4 state-persistence envelope helpers.
//
// These are pure-Go (no CGo) so they can be unit-tested without a strategy
// .so and reused verbatim by every strategy implementing qb_state_export /
// qb_state_import. The on-wire format and canonicalization rules are defined
// in tech-design/strategy-sdk/abi-v4-state-persistence.md §4.
//
// Producer (inside qb_state_export):
//
//	blob, err := sdk.BuildEnvelope(sdk.EnvelopeMeta{
//	    StrategyName: name, StrategyVersion: ver,
//	    ExportedAtUnixMs: nowMs, LastBarCloseUnixMs: lastCloseMs, BarCount: n,
//	}, stateStruct)
//	// write blob into the C buffer via WriteCString
//
// Consumer (inside qb_state_import):
//
//	env, err := sdk.ParseEnvelope(buf)        // -> StateErrMalformed on err
//	if code := env.Validate(name); code != sdk.StateOK { return code }
//	var scratch MyState
//	json.Unmarshal(env.State, &scratch)       // validate, then swap in atomically

import (
	"bytes"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"sort"
	"strconv"
	"strings"
)

// ABIVersion is the ABI revision this SDK implements. Mirrors QB_ABI_VERSION
// in qb_strategy.h. Kept as a plain Go const so non-CGo code (this file, its
// tests) can reference it without pulling in the C header.
const ABIVersion = 4

// EnvelopeVersion identifies the envelope format itself, independent of
// ABIVersion, so the wrapper can evolve without bumping the ABI.
const EnvelopeVersion = "v4.0"

// qb_state_import return codes (mirror qb_strategy.h).
const (
	StateOK            = 0  // restored successfully
	StateErrMalformed  = -1 // malformed JSON or schema mismatch
	StateErrABI        = -2 // abi_version too old / too new
	StateErrIdentity   = -3 // strategy_name or strategy_version mismatch
	StateErrCorruption = -4 // checksum or invariant violation
)

// qb_state_export return codes (mirror qb_strategy.h).
const (
	ExportErr            = -1 // generic error
	ExportErrBufTooSmall = -2 // buffer too small; retry with a larger buf
)

// StateEnvelope is the fixed top-level wrapper around a strategy-specific
// state payload. See abi-v4-state-persistence.md §4.1.
type StateEnvelope struct {
	ABIVersion         int             `json:"abi_version"`
	EnvelopeVersion    string          `json:"envelope_version"`
	StrategyName       string          `json:"strategy_name"`
	StrategyVersion    string          `json:"strategy_version"`
	ExportedAtUnixMs   int64           `json:"exported_at_unix_ms"`
	LastBarCloseUnixMs int64           `json:"last_bar_close_unix_ms"`
	BarCount           int64           `json:"bar_count"`
	ChecksumCRC32      string          `json:"checksum_crc32"`
	State              json.RawMessage `json:"state"`
}

// EnvelopeMeta carries the producer-supplied envelope fields for BuildEnvelope.
// ABIVersion, EnvelopeVersion and ChecksumCRC32 are filled in automatically.
type EnvelopeMeta struct {
	StrategyName       string
	StrategyVersion    string
	ExportedAtUnixMs   int64
	LastBarCloseUnixMs int64
	BarCount           int64
}

// BuildEnvelope marshals state, computes the CRC32 over its canonical encoding,
// and returns the full envelope JSON ready to hand to WriteCString. The state
// written into the envelope keeps Go's natural field order; the checksum is
// always taken over the canonical form so a consumer in any language can
// recompute it (see §4.4).
func BuildEnvelope(meta EnvelopeMeta, state any) ([]byte, error) {
	stateRaw, err := json.Marshal(state)
	if err != nil {
		return nil, fmt.Errorf("sdk: marshal state: %w", err)
	}
	canon, err := Canonicalize(stateRaw)
	if err != nil {
		return nil, fmt.Errorf("sdk: canonicalize state: %w", err)
	}
	env := StateEnvelope{
		ABIVersion:         ABIVersion,
		EnvelopeVersion:    EnvelopeVersion,
		StrategyName:       meta.StrategyName,
		StrategyVersion:    meta.StrategyVersion,
		ExportedAtUnixMs:   meta.ExportedAtUnixMs,
		LastBarCloseUnixMs: meta.LastBarCloseUnixMs,
		BarCount:           meta.BarCount,
		ChecksumCRC32:      CRC32Hex(canon),
		State:              stateRaw,
	}
	return json.Marshal(env)
}

// ParseEnvelope unmarshals an envelope blob. A returned error maps to the
// qb_state_import StateErrMalformed (-1) code.
func ParseEnvelope(data []byte) (*StateEnvelope, error) {
	var env StateEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, fmt.Errorf("sdk: parse envelope: %w", err)
	}
	if len(env.State) == 0 {
		return nil, fmt.Errorf("sdk: parse envelope: empty state object")
	}
	return &env, nil
}

// Validate runs the ABI-level checks every qb_state_import must perform and
// returns the matching return code (StateOK on success). It checks, in order:
// abi_version compatibility, strategy_name identity, and the CRC32 checksum.
//
// It deliberately does NOT check strategy_version: that compatibility rule is
// strategy-defined, so the strategy must compare env.StrategyVersion itself
// (returning StateErrIdentity on mismatch) before or after calling Validate.
//
// Pass the expected strategy name (typically qb_name(handle)); pass "" to skip
// the identity check.
func (e *StateEnvelope) Validate(strategyName string) int {
	if e.ABIVersion < 4 || e.ABIVersion > ABIVersion {
		return StateErrABI
	}
	if strategyName != "" && e.StrategyName != strategyName {
		return StateErrIdentity
	}
	if err := e.VerifyChecksum(); err != nil {
		return StateErrCorruption
	}
	return StateOK
}

// VerifyChecksum recomputes the CRC32 over the canonical encoding of the inner
// state object and compares it to the envelope's checksum_crc32. Comparison is
// case-insensitive on the hex digits.
func (e *StateEnvelope) VerifyChecksum() error {
	canon, err := Canonicalize(e.State)
	if err != nil {
		return fmt.Errorf("sdk: canonicalize state for checksum: %w", err)
	}
	got := CRC32Hex(canon)
	if !strings.EqualFold(got, e.ChecksumCRC32) {
		return fmt.Errorf("sdk: checksum mismatch: envelope=%s computed=%s", e.ChecksumCRC32, got)
	}
	return nil
}

// CRC32Hex returns the IEEE CRC32 of b as a "0x%08x" string.
func CRC32Hex(b []byte) string {
	return fmt.Sprintf("0x%08x", crc32.ChecksumIEEE(b))
}

// abiCompatible reports whether a caller's ABI version is acceptable to this
// v4 strategy: 3 (a v3 caller never invokes qb_state_*) or 4. Pure-Go seam for
// CheckABI so it can be tested without cgo.
func abiCompatible(v int) bool {
	return v == ABIVersion || v == 3
}

// stateExportCode computes the qb_state_export return code for writing a blob
// of blobLen bytes into a buffer of bufCap bytes, WITHOUT performing the write:
// the byte count (>= 0) when the blob plus its null terminator fit, otherwise a
// negative Export* code. Pure-Go seam for WriteStateExport's contract logic.
func stateExportCode(blobLen, bufCap int) int {
	if bufCap <= 0 {
		return ExportErr
	}
	if blobLen+1 > bufCap { // +1 for the null terminator
		return ExportErrBufTooSmall
	}
	return blobLen
}

// Canonicalize returns the canonical JSON encoding of raw per §4.4:
//
//  1. object keys sorted by UTF-8 byte order (recursively),
//  2. no insignificant whitespace,
//  3. every number emitted as an IEEE-754 double via %.17g,
//  4. strings UTF-8 with \u escapes only for < 0x20 control chars, '"' and '\',
//  5. array order preserved.
//
// The result is used only to compute the checksum; it is never the bytes
// written into the envelope's "state" field.
func Canonicalize(raw json.RawMessage) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := canonValue(&buf, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func canonValue(buf *bytes.Buffer, v any) error {
	switch t := v.(type) {
	case nil:
		buf.WriteString("null")
	case bool:
		if t {
			buf.WriteString("true")
		} else {
			buf.WriteString("false")
		}
	case json.Number:
		f, err := t.Float64()
		if err != nil {
			return fmt.Errorf("canonicalize: number %q: %w", t.String(), err)
		}
		// Rule 3: round-trip-safe double representation. strconv 'g'/17 matches
		// printf %.17g and trims trailing zeros, so integers stay integral
		// ("14") and non-exact doubles get full precision.
		buf.WriteString(strconv.FormatFloat(f, 'g', 17, 64))
	case string:
		canonString(buf, t)
	case []any:
		buf.WriteByte('[')
		for i, e := range t {
			if i > 0 {
				buf.WriteByte(',')
			}
			if err := canonValue(buf, e); err != nil {
				return err
			}
		}
		buf.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys) // byte-wise == UTF-8 byte order (rule 1)
		buf.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				buf.WriteByte(',')
			}
			canonString(buf, k)
			buf.WriteByte(':')
			if err := canonValue(buf, t[k]); err != nil {
				return err
			}
		}
		buf.WriteByte('}')
	default:
		return fmt.Errorf("canonicalize: unsupported type %T", v)
	}
	return nil
}

const hexDigits = "0123456789abcdef"

// canonString writes s as a canonical JSON string (rule 4). Iterating bytes is
// safe: only single-byte control chars, '"' and '\' are escaped; all other
// bytes (including multi-byte UTF-8 sequences) are copied verbatim.
func canonString(buf *bytes.Buffer, s string) {
	buf.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"':
			buf.WriteString(`\"`)
		case c == '\\':
			buf.WriteString(`\\`)
		case c < 0x20:
			buf.WriteString(`\u00`)
			buf.WriteByte(hexDigits[c>>4])
			buf.WriteByte(hexDigits[c&0x0f])
		default:
			buf.WriteByte(c)
		}
	}
	buf.WriteByte('"')
}
