package device

import (
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gethiox/rp2350-gamepad/configurator/internal/proto"
	"github.com/gethiox/rp2350-gamepad/configurator/internal/settings"
)

// futureDevice pretends to be firmware with a newer protocol than this
// configurator. It answers HELLO and records every command it receives.
type futureDevice struct {
	mu   sync.Mutex
	cmds []byte
}

func (d *futureDevice) Find([]settings.DeviceID) ([]Candidate, error) {
	return []Candidate{{Port: "future", Label: "Future device"}}, nil
}

func (d *futureDevice) Open(Candidate) (Transport, error) {
	toDev, fromHost := io.Pipe()
	toHost, fromDev := io.Pipe()
	go func() {
		var p proto.Parser
		buf := make([]byte, 4096)
		for {
			n, err := toDev.Read(buf)
			if err != nil {
				return
			}
			for _, f := range p.Feed(buf[:n]) {
				d.mu.Lock()
				d.cmds = append(d.cmds, f.Cmd)
				d.mu.Unlock()
				if f.Cmd != proto.CmdHello {
					continue // a real newer device might do anything here
				}
				var h proto.Hello
				h.ProtoVersion = proto.ProtoVersion + 1
				h.ConfigVersion = 7 // anything may change in a newer protocol
				copy(h.FwVersion[:], "v9.0.0")
				payload := append([]byte{proto.StatusOk}, proto.Encode(h)...)
				payload = append(payload, make([]byte, 24)...) // and HELLO may grow
				if _, err := fromDev.Write(proto.EncodeFrame(proto.CmdHello, payload)); err != nil {
					return
				}
			}
		}
	}()
	return &pipeTransport{r: toHost, w: fromHost, closers: []io.Closer{toDev, toHost, fromHost, fromDev}}, nil
}

func (d *futureDevice) received() []byte {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]byte(nil), d.cmds...)
}

type pipeTransport struct {
	r       io.Reader
	w       io.Writer
	closers []io.Closer
}

func (p *pipeTransport) Read(b []byte) (int, error)  { return p.r.Read(b) }
func (p *pipeTransport) Write(b []byte) (int, error) { return p.w.Write(b) }
func (p *pipeTransport) Close() error {
	for _, c := range p.closers {
		_ = c.Close()
	}
	return nil
}

// Newer firmware is identified from HELLO and then left alone: nothing but
// HELLO is ever sent to it, and the reason names both sides' versions.
func TestNewerFirmwareIsNotTouched(t *testing.T) {
	dev := &futureDevice{}
	m := NewManager(dev, []settings.DeviceID{settings.DefaultDeviceID})
	m.Start()
	t.Cleanup(m.Stop)

	s := waitState(t, m, Incompatible, 5*time.Second)
	for _, want := range []string{"newer firmware v9.0.0", "Update the configurator", "nothing on it was changed"} {
		if !strings.Contains(s.Incompatible, want) {
			t.Fatalf("reason %q does not mention %q", s.Incompatible, want)
		}
	}
	// operations are refused instead of being queued
	m.Do(Op{Kind: OpFactoryReset})
	if r := waitResult(t, m, OpFactoryReset); r.OK {
		t.Fatalf("factory reset accepted for an incompatible device: %+v", r)
	}
	time.Sleep(1500 * time.Millisecond) // the manager keeps running meanwhile

	cmds := dev.received()
	if len(cmds) == 0 {
		t.Fatal("no HELLO received")
	}
	for _, c := range cmds {
		if c != proto.CmdHello {
			t.Fatalf("command %#x sent to newer firmware (all: %x)", c, cmds)
		}
	}
	if s := m.Snapshot(); s.State != Incompatible || s.Hello.ProtoVersion != 0 {
		t.Fatalf("state %v, hello %+v", s.State, s.Hello)
	}
}
