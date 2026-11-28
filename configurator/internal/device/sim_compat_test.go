package device

import (
	"testing"
	"time"

	"github.com/gethiox/rp2350-gamepad/configurator/internal/proto"
)

// These tests run this configurator against the simulator of the oldest
// supported firmware release (protocol 1, v1.0.0). Set
// RP2350_GAMEPAD_SIM_V1 to that simulator binary to run them (CI builds it
// from the v1.0.0 tag).

func TestSimProtocol1(t *testing.T) {
	m := simManagerFrom(t, "RP2350_GAMEPAD_SIM_V1")
	s := m.Snapshot()
	if s.Hello.ProtoVersion != 1 {
		t.Fatalf("expected protocol 1 firmware, got %d", s.Hello.ProtoVersion)
	}
	if f := s.Features(); f.Has(proto.FeatTurbo) || f.Has(proto.FeatBootloader) {
		t.Fatalf("protocol 1 features: %+v", f)
	}
	if old, notes := s.Features().Outdated(); !old || len(notes) != 2 {
		t.Fatalf("protocol 1 should be reported outdated: %v %v", old, notes)
	}
	if s.Limits.MaxButtons == 0 || s.Limits.Ranges[proto.FHidRate] == (proto.Range{}) {
		t.Fatalf("limits not read: %+v", s.Limits)
	}
	if s.Limits.Ranges[proto.FButtonTurboRate] != (proto.Range{}) {
		t.Fatal("turbo range must be n/a on protocol 1")
	}

	// a normal save -> reboot -> verify cycle works
	cfg := s.Config
	cfg.UsbProduct.SetString("old stick")
	cfg.HidRateHz = 500
	m.Do(Op{Kind: OpWriteConfig, Config: cfg})
	if r := waitResult(t, m, OpWriteConfig); !r.OK {
		t.Fatalf("save failed: %+v", r)
	}
	if s = waitState(t, m, Ready, 10*time.Second); s.Config != cfg {
		t.Fatal("config read back after reboot differs")
	}

	// turbo settings (e.g. from a newer backup) are refused by the old
	// firmware itself, and saved once they are stripped
	withTurbo := cfg
	withTurbo.Buttons[0].Flags, withTurbo.Buttons[0].TurboRate, withTurbo.Buttons[0].TurboDuty = proto.BtnTurbo, 100, 50
	m.Do(Op{Kind: OpWriteConfig, Config: withTurbo})
	if r := waitResult(t, m, OpWriteConfig); r.OK || len(r.Errors) == 0 {
		t.Fatalf("protocol 1 firmware should reject turbo: %+v", r)
	}
	if m.Snapshot().State != Ready {
		t.Fatal("device should stay connected after a rejected save")
	}
	if d := proto.StripUnsupported(&withTurbo, s.Features()); len(d) != 1 || withTurbo != cfg {
		t.Fatalf("strip: %v", d)
	}

	// flashing mode is not offered to old firmware, and nothing is sent
	m.Do(Op{Kind: OpBootloader})
	if r := waitResult(t, m, OpBootloader); r.OK {
		t.Fatalf("bootloader should be refused for protocol 1: %+v", r)
	}
	time.Sleep(300 * time.Millisecond)
	if s := m.Snapshot(); s.State != Ready || s.Busy != "" {
		t.Fatalf("device should stay connected: %v %q", s.State, s.Busy)
	}
}
