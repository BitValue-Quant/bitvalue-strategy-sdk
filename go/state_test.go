package sdk

import (
	"encoding/json"
	"strings"
	"testing"
)

// sampleState mirrors the shape of a real strategy payload (a windowed
// indicator plus some scalar state) so the round-trip exercises nested
// objects, arrays and mixed number kinds.
type sampleState struct {
	Indicators struct {
		ATR14 struct {
			Period   int     `json:"period"`
			Count    int     `json:"count"`
			Value    float64 `json:"value"`
			PrevClse float64 `json:"prev_close"`
			Inited   bool    `json:"initialized"`
		} `json:"atr14"`
		ER struct {
			Period int       `json:"period"`
			Closes []float64 `json:"closes"`
		} `json:"er"`
	} `json:"indicators"`
	VirtualPosition struct {
		Dir         string  `json:"dir"`
		AvgPx       float64 `json:"avg_px"`
		LongSLPrice float64 `json:"long_sl_price"`
	} `json:"virtual_position"`
	Engine struct {
		LastTrendDir int `json:"last_trend_dir"`
	} `json:"engine"`
}

func newSampleState() sampleState {
	var s sampleState
	s.Indicators.ATR14.Period = 14
	s.Indicators.ATR14.Count = 14
	s.Indicators.ATR14.Value = 2.31
	s.Indicators.ATR14.PrevClse = 100.5
	s.Indicators.ATR14.Inited = true
	s.Indicators.ER.Period = 14
	s.Indicators.ER.Closes = []float64{100.0, 100.2, 100.4, 99.8, 100.1}
	s.VirtualPosition.Dir = "long"
	s.VirtualPosition.AvgPx = 100.5
	s.VirtualPosition.LongSLPrice = 94.47
	s.Engine.LastTrendDir = 1
	return s
}

func mustMeta() EnvelopeMeta {
	return EnvelopeMeta{
		StrategyName:       "soxl5m-2026q3",
		StrategyVersion:    "2026Q3-SOXL",
		ExportedAtUnixMs:   1748000000000,
		LastBarCloseUnixMs: 1747999500000,
		BarCount:           5234,
	}
}

func TestEnvelopeRoundTrip(t *testing.T) {
	blob, err := BuildEnvelope(mustMeta(), newSampleState())
	if err != nil {
		t.Fatalf("BuildEnvelope: %v", err)
	}

	env, err := ParseEnvelope(blob)
	if err != nil {
		t.Fatalf("ParseEnvelope: %v", err)
	}

	if env.ABIVersion != ABIVersion {
		t.Errorf("abi_version = %d, want %d", env.ABIVersion, ABIVersion)
	}
	if env.EnvelopeVersion != EnvelopeVersion {
		t.Errorf("envelope_version = %q, want %q", env.EnvelopeVersion, EnvelopeVersion)
	}
	if env.StrategyName != "soxl5m-2026q3" || env.StrategyVersion != "2026Q3-SOXL" {
		t.Errorf("identity not preserved: %q / %q", env.StrategyName, env.StrategyVersion)
	}
	if env.BarCount != 5234 || env.LastBarCloseUnixMs != 1747999500000 {
		t.Errorf("counters not preserved: bar_count=%d last_close=%d", env.BarCount, env.LastBarCloseUnixMs)
	}
	if !strings.HasPrefix(env.ChecksumCRC32, "0x") {
		t.Errorf("checksum not hex-prefixed: %q", env.ChecksumCRC32)
	}

	if err := env.VerifyChecksum(); err != nil {
		t.Errorf("VerifyChecksum on untouched envelope: %v", err)
	}
	if code := env.Validate("soxl5m-2026q3"); code != StateOK {
		t.Errorf("Validate = %d, want StateOK", code)
	}

	// State payload must survive byte-for-byte field values. sampleState holds
	// a slice, so compare via canonical re-marshal rather than ==.
	var got sampleState
	if err := json.Unmarshal(env.State, &got); err != nil {
		t.Fatalf("unmarshal state: %v", err)
	}
	gb, _ := json.Marshal(got)
	wb, _ := json.Marshal(newSampleState())
	if string(gb) != string(wb) {
		t.Errorf("state payload mismatch:\n got=%s\nwant=%s", gb, wb)
	}
}

func TestCRC32Validation(t *testing.T) {
	blob, err := BuildEnvelope(mustMeta(), newSampleState())
	if err != nil {
		t.Fatalf("BuildEnvelope: %v", err)
	}

	// Tamper with the state payload after the checksum was computed.
	var env StateEnvelope
	if err := json.Unmarshal(blob, &env); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	tampered := strings.Replace(string(env.State), "94.47", "80.00", 1)
	if tampered == string(env.State) {
		t.Fatal("tamper precondition failed: sentinel value not found")
	}
	env.State = json.RawMessage(tampered)

	if err := env.VerifyChecksum(); err == nil {
		t.Error("VerifyChecksum accepted tampered state")
	}
	if code := env.Validate("soxl5m-2026q3"); code != StateErrCorruption {
		t.Errorf("Validate tampered = %d, want StateErrCorruption (%d)", code, StateErrCorruption)
	}
}

func TestValidateCodes(t *testing.T) {
	blob, err := BuildEnvelope(mustMeta(), newSampleState())
	if err != nil {
		t.Fatalf("BuildEnvelope: %v", err)
	}
	base, err := ParseEnvelope(blob)
	if err != nil {
		t.Fatalf("ParseEnvelope: %v", err)
	}

	// Name mismatch.
	if code := base.Validate("eth15m-2026q3"); code != StateErrIdentity {
		t.Errorf("name mismatch = %d, want StateErrIdentity (%d)", code, StateErrIdentity)
	}

	// abi_version from the future.
	future := *base
	future.ABIVersion = 99
	if code := future.Validate("soxl5m-2026q3"); code != StateErrABI {
		t.Errorf("abi too new = %d, want StateErrABI (%d)", code, StateErrABI)
	}

	// abi_version too old (not a v4 envelope).
	old := *base
	old.ABIVersion = 3
	if code := old.Validate("soxl5m-2026q3"); code != StateErrABI {
		t.Errorf("abi too old = %d, want StateErrABI (%d)", code, StateErrABI)
	}

	// Empty name skips identity check but still verifies checksum.
	if code := base.Validate(""); code != StateOK {
		t.Errorf("empty name = %d, want StateOK", code)
	}
}

func TestParseEnvelopeMalformed(t *testing.T) {
	if _, err := ParseEnvelope([]byte("{not json")); err == nil {
		t.Error("expected error for malformed JSON")
	}
	if _, err := ParseEnvelope([]byte(`{"abi_version":4}`)); err == nil {
		t.Error("expected error for envelope with no state object")
	}
}

func TestStateExportCode(t *testing.T) {
	cases := []struct {
		blobLen, bufCap, want int
	}{
		{10, 64, 10},                   // fits with room to spare
		{10, 11, 10},                   // fits exactly (blob + null = cap)
		{10, 10, ExportErrBufTooSmall}, // no room for null terminator
		{10, 5, ExportErrBufTooSmall},  // far too small
		{10, 0, ExportErr},             // zero capacity
		{10, -1, ExportErr},            // negative capacity
		{0, 1, 0},                      // empty blob needs 1 byte for null
		{0, 0, ExportErr},              // empty blob, zero cap
	}
	for _, c := range cases {
		if got := stateExportCode(c.blobLen, c.bufCap); got != c.want {
			t.Errorf("stateExportCode(%d, %d) = %d, want %d", c.blobLen, c.bufCap, got, c.want)
		}
	}
}

func TestABICompatible(t *testing.T) {
	for _, v := range []int{3, 4} {
		if !abiCompatible(v) {
			t.Errorf("abiCompatible(%d) = false, want true", v)
		}
	}
	for _, v := range []int{0, 1, 2, 5, 99, -1} {
		if abiCompatible(v) {
			t.Errorf("abiCompatible(%d) = true, want false", v)
		}
	}
}

func TestCanonicalizeDeterministic(t *testing.T) {
	// Same logical object, different key order and whitespace.
	a := json.RawMessage(`{"b":2,"a":1,"nested":{"y":true,"x":[3,2,1]}}`)
	b := json.RawMessage("{\n  \"a\": 1,\n  \"nested\": { \"x\": [3, 2, 1], \"y\": true },\n  \"b\": 2\n}")

	ca, err := Canonicalize(a)
	if err != nil {
		t.Fatalf("canonicalize a: %v", err)
	}
	cb, err := Canonicalize(b)
	if err != nil {
		t.Fatalf("canonicalize b: %v", err)
	}
	if string(ca) != string(cb) {
		t.Errorf("canonical forms differ:\n a=%s\n b=%s", ca, cb)
	}

	const want = `{"a":1,"b":2,"nested":{"x":[3,2,1],"y":true}}`
	if string(ca) != want {
		t.Errorf("canonical form = %s, want %s", ca, want)
	}
}

func TestCanonicalizeNumbersAndStrings(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{`{"n":14}`, `{"n":14}`},                   // integer stays integral
		{`{"n":2.31}`, `{"n":2.3100000000000001}`}, // %.17g full precision
		{`{"n":100.5}`, `{"n":100.5}`},             // exact double, trimmed
		{`{"n":0}`, `{"n":0}`},                     // zero
		{`{"s":"a\tb"}`, "{\"s\":\"a\\u0009b\"}"},  // control char (tab) -> \u00XX
		{`{"s":"q\"x\\y"}`, `{"s":"q\"x\\y"}`},     // quote + backslash escaped
		{`{"a":[1,2,3]}`, `{"a":[1,2,3]}`},         // array order preserved
	}
	for _, c := range cases {
		got, err := Canonicalize(json.RawMessage(c.in))
		if err != nil {
			t.Errorf("Canonicalize(%s): %v", c.in, err)
			continue
		}
		if string(got) != c.want {
			t.Errorf("Canonicalize(%s) = %s, want %s", c.in, got, c.want)
		}
	}
}
