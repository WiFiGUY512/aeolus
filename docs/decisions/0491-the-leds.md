# 0491. The LEDs: off, and AP ID lighting to find an AP

- Status: Accepted (Griff, 2027-01-01: "build the LED management feature, we need a dark feature as well as a disco feature to find an AP")
- Date: 2027-01-01
- Proposed by: a user's request (WiFiGUY512/aeolus#2: LEDs set for a site, with APs that opt out) and Griff. Written up by Claude
- Refines: 0104 (Locate, which blinked every LED for a minute)

## Context

- **APs hang on the ceilings of bedrooms and hospital rooms,** where a blinking light, or a steady green one, bothers whoever lies under it.
- **An AP with a wrong label or a wrong wire run has to be found by eye.**
- **OpenWrt's own way to turn all off (`leds_off`) cannot be undone without a restart:** it forgets what lit the radios' LEDs.

## Decision

- **`system.leds`, for a site or an AP, as any setting: on (the default, OpenWrt's own) or off (every LED).** An AP that differs has its own. There is no choosing of single LEDs (Griff: "we do not need individually selectable lights").
- **AP ID lighting takes Locate's place** (still the `locate` action): every LED flashes together, twice a second, also where they are off. It lasts as many hours and minutes as the asker picks, an hour unless changed and a day at most, as whoever goes to the AP may be hours away (Griff). `locate-stop` ends it. It ends by itself whatever becomes of the manager, and at a restart of the AP. Two flashes a second, as three or more may bring on a seizure.
- **`aeolus-leds` sets the kernel's LEDs, and nothing in the AP's config.** What each did is kept in memory first and put back. A person's own `led` sections stay as they are, and come back with on.
- **The LEDs that say the AP boots, is being flashed or is in failsafe are left to OpenWrt.** So they show at each boot until the agent starts.

## Consequences

- **An agent from before this does Locate for a minute as it did, and refuses `locate-stop`.** It ignores the setting until it updates, which it does by itself.
- **v0.459.0, on the lab alone, had this otherwise:** modes, and lists of LEDs by name. Griff found them too esoteric, and they are gone. It also left the radios' LEDs dark after the flashing though their radios were on: the kernel lights such an LED as its radio goes on, not when its trigger is given back to it. Such an LED is now lit as well.

## Checked

- **On a C-460's real LEDs (2027-01-01):** their start read from the kernel, and each way back to it: AP ID lighting ended by its time and turned off, off and on again, and restore.
- **`agent/test/leds.uc`, the render case `leds`, `TestLEDsOffOnlyAsAsked`.**
- **Not checked:** by eye; a boot with the LEDs off.
