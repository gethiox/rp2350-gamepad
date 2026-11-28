package proto

import (
	"encoding/binary"
	"fmt"
	"regexp"
	"strconv"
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
// (fieldCountOf, featureTable, releases) instead of raising MinProtoVersion,
// unless the old version can no longer be supported safely.

// MinProtoVersion is the oldest firmware protocol this configurator supports.
const MinProtoVersion = 1

// releases names the first firmware release of each protocol version.
var releases = map[uint16]string{1: "v1.0.0", 2: "v1.1.0"}

// Release returns the first firmware release with a protocol version.
func Release(protoVersion uint16) string {
	if r, ok := releases[protoVersion]; ok {
		return r
	}
	return fmt.Sprintf("protocol %d", protoVersion)
}

// Feature is something the firmware may or may not support.
type Feature int

const (
	FeatTurbo      Feature = iota // button turbo (flags, turbo_rate, turbo_duty)
	FeatBootloader                // CmdBootloader: restart into the USB bootloader
)

type featureInfo struct {
	name    string
	since   uint16   // first protocol version with the feature
	changes []change // later protocol versions that improved it
}

// change is an improvement of a feature in a later protocol version. The
// configurator still configures the older form on older firmware.
type change struct {
	version uint16
	what    string
}

var featureTable = map[Feature]featureInfo{
	FeatTurbo:      {name: "Turbo", since: 2},
	FeatBootloader: {name: "Flashing mode", since: 2},
}

// FeatureStatus tells how a firmware supports a feature.
type FeatureStatus struct {
	Available bool   // usable, possibly in an older form
	Outdated  bool   // missing, or older than this configurator's version
	Note      string // explanation for the UI when Outdated
}

func statusOf(f featureInfo, protoVersion uint16, fw string) FeatureStatus {
	if fw == "" {
		fw = Release(protoVersion)
	}
	if protoVersion < f.since {
		return FeatureStatus{Outdated: true, Note: fmt.Sprintf(
			"Outdated firmware: %s needs firmware %s or newer. This device runs %s. Update the firmware to use it.",
			f.name, Release(f.since), fw)}
	}
	var newer []string
	need := uint16(0)
	for _, ch := range f.changes {
		if protoVersion < ch.version {
			newer = append(newer, ch.what)
			need = max(need, ch.version)
		}
	}
	if len(newer) == 0 {
		return FeatureStatus{Available: true}
	}
	return FeatureStatus{Available: true, Outdated: true, Note: fmt.Sprintf(
		"Outdated firmware: this device (%s) has an older version of %s. It is configured the way that firmware supports. "+
			"Firmware %s or newer adds: %s.", fw, f.name, Release(need), strings.Join(newer, "; "))}
}

// Features describes what the connected firmware supports.
type Features struct {
	Proto    uint16 // the firmware's protocol version
	Firmware string // its version string, for messages
}

// FeaturesOf returns the features of a protocol version.
func FeaturesOf(protoVersion uint16) Features { return Features{Proto: protoVersion} }

// Has tells whether the firmware supports a feature at all.
func (f Features) Has(feat Feature) bool { return f.Status(feat).Available }

// Status tells how the firmware supports a feature.
func (f Features) Status(feat Feature) FeatureStatus {
	return statusOf(featureTable[feat], f.Proto, f.Firmware)
}

// Outdated tells whether the firmware is older than this configurator's
// protocol, and if so, what is missing or limited because of it.
func (f Features) Outdated() (bool, []string) {
	if f.Proto >= ProtoVersion {
		return false, nil
	}
	var notes []string
	for feat := Feature(0); int(feat) < len(featureTable); feat++ {
		st := f.Status(feat)
		switch {
		case !st.Available:
			notes = append(notes, featureTable[feat].name+" (missing)")
		case st.Outdated:
			notes = append(notes, featureTable[feat].name+" (older version)")
		}
	}
	return true, notes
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
	if !f.Has(FeatTurbo) {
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

var semverRe = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)`)

// semver parses the vX.Y.Z prefix of a version (as produced by git describe,
// e.g. "v1.1.0", "v1.1.0-3-gabc1234-dirty"). exact is false when something
// follows the prefix: such a build is newer than vX.Y.Z itself.
func semver(v string) (n [3]int, exact, ok bool) {
	m := semverRe.FindStringSubmatch(v)
	if m == nil {
		return n, false, false
	}
	for i := range n {
		n[i], _ = strconv.Atoi(m[i+1])
	}
	return n, len(m[0]) == len(v), true
}

// NewestFirmware returns the newest firmware release this configurator
// knows of: its own release (each release ships matching firmware), or for
// a development build, the first release of its protocol.
func NewestFirmware(configuratorVersion string) string {
	if _, exact, ok := semver(configuratorVersion); ok && exact {
		return configuratorVersion
	}
	return Release(ProtoVersion)
}

// FirmwareUpdate tells whether newer firmware than the device's is known to
// this configurator, and which. Release versions are compared directly;
// development builds (no vX.Y.Z version) by protocol version.
func FirmwareUpdate(configuratorVersion, firmwareVersion string, protoVersion uint16) (string, bool) {
	newest := NewestFirmware(configuratorVersion)
	if protoVersion < ProtoVersion {
		return newest, true
	}
	want, _, ok1 := semver(newest)
	have, _, ok2 := semver(firmwareVersion)
	if !ok1 || !ok2 {
		return newest, false
	}
	for i := range want {
		if have[i] != want[i] {
			return newest, have[i] < want[i]
		}
	}
	return newest, false // same version, or a development build after it
}
