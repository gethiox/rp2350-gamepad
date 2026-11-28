# Changelog

## v1.1.0

Settings stored by v1.0.0 are kept when you update.

### Firmware

#### Added

- **Turbo** for any button: autofire while held, with its own frequency
  (0.5-25 Hz) and duty cycle (5-95 %). It starts with a press, so it adds
  no delay, and the button's LEDs blink with it.
- **Flashing mode on command:** the device can restart into its USB
  bootloader (the `RP2350` drive) without the BOOT button.

#### Changed

- **Default USB names** are now "RP2350" (manufacturer) and "RP2350
  Gamepad" (product). A device keeps the names it has saved until you
  change them or reset it to defaults.

### Configurator

#### Added

- **Turbo controls** on every button card: a switch, frequency and duty
  cycle, with the press and release times shown on hover.
- **Enter flashing mode** in the menu restarts the device as the `RP2350`
  drive for a firmware update, so the BOOT button is not needed.

#### Changed

- **Works with older firmware.** This configurator also configures
  devices with v1.0.0 firmware.
  - Features that firmware lacks, such as turbo and flashing mode, are
    still shown but greyed out, with a warning sign. Hovering it says
    which firmware adds the feature.
  - A feature that exists in an older form is configured the way that
    firmware supports it, also marked with a warning sign.
  - A backup that uses missing features is imported without them, with a
    warning.
- **Firmware update notice.** The configurator knows the firmware of its
  own release. When a device runs older firmware, the top bar and the
  Device card say that an update is available, and the tooltip lists what
  the current firmware lacks.
- **Detects newer firmware.** A device with firmware newer than the
  configurator is identified and left untouched: nothing is read from it
  or changed on it beyond identifying it, and the message says which
  side to update.

### Build

- **Faster firmware builds.** `scripts/build-firmware.sh` builds picotool
  and pioasm once and keeps them in `.cache/`. Later builds take a few
  seconds, with byte-identical output. picotool is pinned to a verified
  commit like the SDK and toolchain.

## v1.0.0 - first public release

The project was renamed from *stick-extension-v2* to **rp2350-gamepad**.
Settings stored by earlier development builds are not carried over: after
flashing, the device starts with defaults and needs to be calibrated once.

### Firmware

#### Added

- **Settings checked on the device.** Every configuration is validated on
  the device with readable messages, both before saving and at boot.
  Invalid stored data falls back to defaults instead of crashing.
- **Settings storage.**
  - Power-loss safe: two flash slots, sequence numbers, CRCs and
    read-back verification.
  - Kept across firmware updates, with a format version so future
    releases can migrate settings.
- **Reliability.**
  - Watchdog with crash counting and a safe mode.
  - Sleep: the LEDs go dark and processing pauses when the computer
    sleeps or is off, with an option to stay lit.
- **Calibration.**
  - Only the axes you move are updated.
  - Sticks are calibrated by pushing up and rotating clockwise;
    orientation and mirroring are detected automatically.
  - Repeated or false-started gestures are handled.
- **Axes and sticks.**
  - Per-axis invert, linear mode (throttles) and optional per-axis
    deadzones.
  - Per-stick deadzones and orientation adjustments.
- **Configurable USB identity.** Manufacturer, product and serial number
  (the chip ID by default), report rate and report ID, and gamepad or
  joystick device type.
- **Live LED preview** of unsaved colour and brightness changes, without
  touching gamepad behaviour.
- **LED chains:** each LED pin drives a chain of WS2812 LEDs (64 LEDs in
  total). Chains are sent by DMA, so long chains never stall the input
  loop.
- **Axis LED effects:** Glow, Bar (level meter) and Dot (moving point),
  applied per LED chain; a single selected LED glows as an indicator.
- **Recovery image** `reset-settings.uf2`, which erases the settings
  without reflashing.
- **Reproducible builds**, with versioning from git tags.

#### Fixed (compared with stick-extension-v2)

- **Config writes were accepted unchecked.** Out-of-range counts could
  overflow arrays and crash the device.
- **Every rebuild of the firmware reset the configuration.** It was keyed
  to the build timestamp.
- **Interrupted saves lost data.** Configuration and calibration shared
  one sector that was erased in place, so an interrupted save lost both.
- **Calibration could produce broken axes.**
  - An axis that was not moved got min > max.
  - An incomplete stick gesture made the stick saturate at about 5 %
    deflection.
- **USB descriptor problems.**
  - The device class was wrong for an IAD composite device.
  - Remote wakeup was advertised but not implemented.
  - The serial number was hard-coded.
- **UART pins were claimed.** The board-support init claimed the UART on
  GPIO 0/1 and the LED on GPIO 25.

### Configurator

The configurator was rewritten, with its own UI toolkit replacing raygui.

- **One window.** All settings on one scrolling page, live input in every
  card, and a resizable window with an adjustable interface size.
- **Connecting to other firmware:** a device that answers in another
  protocol (for example older firmware) is reported once as incompatible
  instead of being retried in a loop.
- **Log:** monospace, scrollable, with mouse selection and copy. The
  status bar sits on top of the log and moves with it.
- **Frame rate setting** for high refresh rate displays.
- **Clear edit state.**
  - Unsaved changes are marked per field and can be undone individually.
  - Device-reported errors are shown on the affected fields.
  - Edits survive reconnects and calibration.
- **Always in sync with the device.**
  - The configuration is re-read after every save, and the save is
    verified after the reboot.
  - Calibration is re-read when a session ends, even when it is finished
    with the button on the device.
- **Live views.** A stick visualiser with trail and roundness metrics,
  and live calibration progress.
- **Backups, confirmations and settings.** Backup export/import (also by
  drag and drop), confirmations for destructive actions, and settings
  (scale, USB IDs, live preview, backup folder).
- **Status bar with a log drawer**, plus a log file for troubleshooting.
