// How busy each of the AP's cores was (0405): TestAgentCores runs this with
// the real ucode and compares what it prints with cores.out.
//
//	ucode -L 'agent/files/usr/share/ucode/*.uc' agent/test/cores.uc

'use strict';

import * as cores from 'aeolus.cores';

// /proc/stat as a four-core AP has it, twice, five minutes apart: core 0
// handled packets all through (softirq), core 2 was half busy with
// processes, the others idled.
let was = "cpu  1000 0 1000 100000 0 0 400 0 0 0\ncpu0 250 0 250 25000 0 0 100 0 0 0\ncpu1 250 0 250 25000 0 0 100 0 0 0\n" +
	"cpu2 250 0 250 25000 0 0 100 0 0 0\ncpu3 250 0 250 25000 0 0 100 0 0 0\nintr 12345 0 0\nctxt 99\nbtime 1795200000\n";
let now = "cpu  16300 0 1600 180100 0 0 29400 0 0 0\ncpu0 300 0 350 26050 0 0 28900 0 0 0\ncpu1 300 0 300 54800 0 0 200 0 0 0\r\n" +
	"cpu2 15400 0 600 39400 100 0 100 0 0 0\ncpu3 300 0 350 54750 0 0 200 0 0 0\nintr 99999 0 0\n";

// Each core's counts, by its number; not the line of them all, nor what is
// no core's.
printf('read %J\n', cores.read(was));
printf('read nothing %J %J, a line cut short %J\n', cores.read(''), cores.read(null), cores.read("cpu0 1 2 3\ncpu1 1 2 3 4 5 6 7 8\n"));

// The busiest between the two: core 0, nearly all of it softirqs.
printf('busiest %J\n', cores.busiest(cores.read(was), cores.read(now)));
// With nothing before, or no time between, none; a core that came since is
// passed over; of two as busy, the lower.
printf('first %J, no time %J, a core since %J\n', cores.busiest(null, cores.read(now)), cores.busiest(cores.read(now), cores.read(now)),
	cores.busiest({ '1': { total: 0, idle: 0, softirq: 0 } }, { '0': { total: 100, idle: 0, softirq: 0 }, '1': { total: 100, idle: 50, softirq: 10 } }));
printf('as busy %J, idle %J\n', cores.busiest({ '0': { total: 0, idle: 0, softirq: 0 }, '1': { total: 0, idle: 0, softirq: 0 } },
	{ '0': { total: 100, idle: 20, softirq: 0 }, '1': { total: 100, idle: 20, softirq: 70 } }),
	cores.busiest({ '0': { total: 0, idle: 0, softirq: 0 } }, { '0': { total: 200, idle: 200, softirq: 0 } }));
