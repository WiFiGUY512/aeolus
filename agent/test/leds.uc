// What an AP's LEDs do and are to do (0491), run on any machine with ucode:
//	ucode -L 'agent/files/usr/share/ucode/*.uc' agent/test/leds.uc
// leds.out is what it must print.

'use strict';

import { OFF, lamp, lit, does, late } from 'aeolus.leds';

printf('lamp %J %J %J\n', lamp('green:power'), lamp('mmc0::'), lamp('90000.mdio-1:19:green:lan-1'));
// A radio's LED is lit where its radio is on, and no other is.
let radio = { trigger: 'phy1radio', brightness: 1 };
printf('lit %J %J %J %J %J\n', lit(radio, { phy1: true }), lit(radio, { phy0: true }), lit(OFF, { phy1: true }), lit({ trigger: 'phy1tpt' }, { phy1: true }), lit(radio, null));
let lan = { trigger: 'netdev', dev: 'lan1', modes: ['rx', 'tx', 'link'] };
printf('does %J %J %J %J %J\n', does(OFF, OFF), does({ trigger: 'none', brightness: 1 }, OFF), does({ trigger: 'none', brightness: 255 }, { trigger: 'none', brightness: 1 }),
	does(lan, { ...lan, modes: ['link', 'tx', 'rx'] }), does(lan, { ...lan, modes: ['link'] }));
printf('a dark radio LED: %J with its radio on, %J with it off\n', does({ trigger: 'phy1radio', brightness: 0 }, radio, { phy1: true }), does({ trigger: 'phy1radio', brightness: 0 }, radio, {}));
// A radio's trigger that came after the rest was kept is OpenWrt's; the
// flashing's is not.
printf('late %J %J %J\n', late(radio, OFF), late({ trigger: 'timer' }, OFF), late(OFF, radio));
