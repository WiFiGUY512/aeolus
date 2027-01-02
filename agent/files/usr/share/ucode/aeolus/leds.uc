// The AP's LEDs (0491): which are lamps, and whether one does what it is
// to. Pure: it reads and writes nothing, so it is tested anywhere
// (test/leds.uc). aeolus-leds turns them off, flashes them and puts them
// back.
//
// What an LED does is { trigger, brightness, max, dev?, modes? }, as the
// kernel has it, dev and modes being of the netdev trigger alone.

'use strict';

// The modes of the netdev trigger, as the files of an LED name them.
const MODES = ['link', 'link_10', 'link_100', 'link_1000', 'link_2500', 'link_5000', 'link_10000', 'half_duplex', 'full_duplex', 'tx', 'rx', 'tx_err', 'rx_err'];

// What an LED that is off does.
const OFF = { trigger: 'none', brightness: 0 };

// lamp says whether an LED is one a person could see: mmc0:: and its like
// have no colour and no function, and are the kernel's own bookkeeping.
function lamp(name) {
	return substr(name, -2) != '::';
}

// lit says whether an LED a radio's trigger has is to be lit now: the kernel
// lights it as the radio goes on, and not when the trigger is given to it
// while the radio is on already. up is whether each radio is on, by phy.
function lit(to, up) {
	let m = match(to.trigger ?? '', /^(phy[0-9]+)radio$/);
	return !!(m && up?.[m[1]]);
}

// does says whether an LED does already what it is to. The brightness is
// its own only where no trigger drives it; a radio's, left dark by its
// trigger given back to it, does not.
function does(now, to, up) {
	if (now.trigger != to.trigger || (now.brightness == 0 && lit(to, up)))
		return false;
	if (to.trigger == 'none')
		return (now.brightness > 0) == (to.brightness > 0);
	if (to.trigger != 'netdev' || to.dev == null)
		return true;
	return now.dev == to.dev && join(' ', sort([ ...(now.modes ?? []) ])) == join(' ', sort([ ...(to.modes ?? []) ]));
}

// late says whether what an LED does now is OpenWrt's own, come since its
// state was kept: a radio's trigger takes its LED when the radio's driver
// loads, which may be after.
function late(now, was) {
	return now.trigger != was.trigger && match(now.trigger ?? '', /^phy[0-9]+(radio|assoc|tpt|tx|rx)$/) != null;
}

export { MODES, OFF, lamp, lit, does, late };
