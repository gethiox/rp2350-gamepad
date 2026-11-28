package proto

import (
	"encoding/binary"
	"fmt"
	"strings"
)

// Compatibility with other firmware versions.
//
// The configurator talks to firmware from protocol MinProtoVersion up to
// ProtoVersion. gp_hello_t never changes layout, so HELLO identifies any
// firmware, including newer firmware that this configurator must not
// talk to beyond HELLO. Everything else is read and written in the layout
// of the firmware's own protocol version.
//
// When ProtoVersion is bumped, add the old version's differences here
// (fieldCountOf, FeaturesOf) instead of raising MinProtoVersion, unless the
// old version can no longer be supported safely.

// MinProtoVersion is the oldest firmware protocol this configurator supports.
const MinProtoVersion = 1

// Features tells what the connected firmware supports.
type Features struct {
	Turbo      bool // button turbo (flags, turbo_rate, turbo_duty)
	Bootloader bool // CmdBootloader: restart into the USB bootloader
}

// FeaturesOf returns the features of a protocol version.
func FeaturesOf(protoVersion uint16) Features {
	return Features{
		Turbo:      protoVersion >= 2,
		Bootloader: protoVersion >= 2,
	}
}

// fieldCountOf returns GP_F_COUNT of a protocol version. gp_limits_t ends
// with one Range per field, so it grows when fields are added.
func fieldCountOf(protoVersion uint16) int {
	if protoVersion < 2 {
		return 48 // protocol 1 had no turbo fields
	}
	return FCount
}

var limitsHeaderSize = binary.Size(Limits{}) - 4*FCount

// LimitsSize returns the size of gp_limits_t in a protocol version.
func LimitsSize(protoVersion uint16) int { return limitsHeaderSize + 4*fieldCountOf(protoVersion) }

// DecodeLimits decodes gp_limits_t as sent by firmware of the given
// protocol version. Fields that the firmware does not know get the range
// 0..0, which means "not applicable".
func DecodeLimits(p []byte, protoVersion uint16) (Limits, error) {
	var l Limits
	if want := LimitsSize(protoVersion); len(p) != want {
		return l, fmt.Errorf("limits are %d bytes, expected %d for protocol %d", len(p), want, protoVersion)
	}
	buf := make([]byte, binary.Size(l))
	copy(buf, p)
	err := Decode(buf, &l)
	return l, err
}

// StripUnsupported clears settings that the firmware does not support, so
// that a configuration from newer firmware (for example a backup) can be
// used with older firmware. It returns a description of each setting that
// was in use and got dropped.
func StripUnsupported(c *Config, f Features) []string {
	var dropped []string
	if !f.Turbo {
		var on []string
		for i := range c.Buttons {
			b := &c.Buttons[i]
			if b.Flags&BtnTurbo != 0 {
				on = append(on, fmt.Sprint(i+1))
			}
			// protocol 1 requires all of these to be 0
			b.Flags, b.TurboRate, b.TurboDuty = 0, 0, 0
		}
		if len(on) > 0 {
			dropped = append(dropped, "turbo on button "+strings.Join(on, ", "))
		}
	}
	return dropped
}

// HelloFirmwareVersion extracts the firmware version string from a HELLO
// payload (without the status byte) of any protocol version, or "".
func HelloFirmwareVersion(p []byte) string {
	const off, n = 32, StrLen // gp_hello_t.fw_version; this layout never changes
	if len(p) < off+n {
		return ""
	}
	s := p[off : off+n]
	if i := strings.IndexByte(string(s), 0); i >= 0 {
		s = s[:i]
	}
	for _, ch := range s {
		if ch < 0x20 || ch > 0x7e {
			return "" // not text: not a HELLO we understand
		}
	}
	return string(s)
}

// Compatibility returns why firmware of protocol version ver cannot be used
// by this configurator, or "" if it can. fw is its version string, if known.
func Compatibility(ver uint16, fw string) string {
	name := "firmware"
	if fw != "" {
		name = "firmware " + fw
	}
	switch {
	case ver > ProtoVersion:
		return fmt.Sprintf("This device runs newer %s (protocol %d) than this configurator supports (protocol %d to %d). "+
			"It stopped after identifying the device, and nothing on it was changed. Update the configurator to the release of the firmware, or newer.",
			name, ver, MinProtoVersion, ProtoVersion)
	case ver < MinProtoVersion:
		return fmt.Sprintf("This device runs older %s (protocol %d) than this configurator supports (protocol %d to %d). "+
			"It stopped after identifying the device, and nothing on it was changed. Flash newer firmware, or use the configurator from the firmware's release.",
			name, ver, MinProtoVersion, ProtoVersion)
	}
	return ""
}
