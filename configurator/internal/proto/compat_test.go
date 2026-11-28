package proto

import (
	"encoding/binary"
	"strings"
	"testing"
)

func TestLimitsSize(t *testing.T) {
	if got, want := LimitsSize(ProtoVersion), binary.Size(Limits{}); got != want {
		t.Fatalf("current protocol: %d, struct is %d", got, want)
	}
	// gp_limits_t of firmware v1.0.0 (protocol/layout.json at that tag)
	if got := LimitsSize(1); got != 252 {
		t.Fatalf("protocol 1: %d, want 252", got)
	}
}

func TestDecodeLimitsProtocol1(t *testing.T) {
	var full Limits
	full.MaxButtons = 32
	for i := range full.Ranges {
		full.Ranges[i] = Range{uint16(i + 1), uint16(100 + i)}
	}
	old := Encode(full)[:LimitsSize(1)] // what protocol 1 firmware sends

	l, err := DecodeLimits(old, 1)
	if err != nil {
		t.Fatal(err)
	}
	if l.MaxButtons != 32 {
		t.Fatalf("header not decoded: %+v", l)
	}
	for i := 0; i < 48; i++ {
		if l.Ranges[i] != full.Ranges[i] {
			t.Fatalf("range %d: %v, want %v", i, l.Ranges[i], full.Ranges[i])
		}
	}
	if l.Ranges[FButtonTurboRate] != (Range{}) || l.Ranges[FButtonTurboDuty] != (Range{}) {
		t.Fatal("fields unknown to protocol 1 must be n/a (0..0)")
	}

	if _, err := DecodeLimits(old, 2); err == nil {
		t.Fatal("protocol 1 limits accepted as protocol 2")
	}
	if _, err := DecodeLimits(Encode(full), 2); err != nil {
		t.Fatal(err)
	}
}

func TestFeatures(t *testing.T) {
	if f := FeaturesOf(1); f.Turbo || f.Bootloader {
		t.Fatalf("protocol 1: %+v", f)
	}
	if f := FeaturesOf(ProtoVersion); !f.Turbo || !f.Bootloader {
		t.Fatalf("current protocol: %+v", f)
	}
}

func TestStripUnsupported(t *testing.T) {
	var c Config
	c.Buttons[0].Flags, c.Buttons[0].TurboRate, c.Buttons[0].TurboDuty = BtnTurbo, 100, 50
	c.Buttons[3].Flags, c.Buttons[3].TurboRate, c.Buttons[3].TurboDuty = BtnTurbo, 50, 30
	c.Buttons[5].TurboRate, c.Buttons[5].TurboDuty = 100, 50 // set but off: dropped silently
	c.Buttons[0].Pin = 7

	keep := c
	if d := StripUnsupported(&keep, FeaturesOf(ProtoVersion)); d != nil || keep != c {
		t.Fatalf("current firmware: dropped %v", d)
	}

	d := StripUnsupported(&c, FeaturesOf(1))
	if len(d) != 1 || d[0] != "turbo on button 1, 4" {
		t.Fatalf("dropped %q", d)
	}
	for i, b := range c.Buttons {
		if b.Flags != 0 || b.TurboRate != 0 || b.TurboDuty != 0 {
			t.Fatalf("button %d not cleared: %+v", i+1, b)
		}
	}
	if c.Buttons[0].Pin != 7 {
		t.Fatal("other settings must stay")
	}
}

func TestCompatibility(t *testing.T) {
	for v := uint16(MinProtoVersion); v <= ProtoVersion; v++ {
		if r := Compatibility(v, "v1.0.0"); r != "" {
			t.Fatalf("protocol %d rejected: %s", v, r)
		}
	}
	if r := Compatibility(ProtoVersion+1, "v9.0.0"); !strings.Contains(r, "newer firmware v9.0.0") ||
		!strings.Contains(r, "Update the configurator") {
		t.Fatalf("newer firmware: %q", r)
	}
	if r := Compatibility(MinProtoVersion-1, ""); !strings.Contains(r, "older firmware (protocol") {
		t.Fatalf("older firmware: %q", r)
	}
}

func TestHelloFirmwareVersion(t *testing.T) {
	var h Hello
	copy(h.FwVersion[:], "v1.2.3")
	copy(h.Board[:], "board")
	p := Encode(h)
	if v := HelloFirmwareVersion(p); v != "v1.2.3" {
		t.Fatalf("got %q", v)
	}
	// a newer firmware's HELLO may be longer; the prefix stays the same
	if v := HelloFirmwareVersion(append(p, make([]byte, 40)...)); v != "v1.2.3" {
		t.Fatalf("longer hello: %q", v)
	}
	if v := HelloFirmwareVersion(p[:40]); v != "" {
		t.Fatalf("short hello: %q", v)
	}
	p[32] = 0x01
	if v := HelloFirmwareVersion(p); v != "" {
		t.Fatalf("binary garbage: %q", v)
	}
}
