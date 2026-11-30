// aeolus.cores: how busy each of the AP's cores was, of /proc/stat (0405).
//
// The agent says how busy the processor was as one figure, of all its cores
// together (0119). An AP whose packets are all handled on one core has that
// core pinned while the figure reads a quarter, or less: on a four-core
// C-460 forwarding all it could, one core ran at 94 to 100% and the other
// three idled (2026-11-21). So the busiest core is said beside it, with how
// much of it went on softirqs, which is where packets are handled.
//
// It imports nothing, and keeps nothing: the judgement and no more.

'use strict';

// read is each core's counts in /proc/stat's text, by its number as a
// string: all its time, the time it idled or waited on storage, and the
// time it spent on softirqs. The line of all the cores together is left
// out, and a line that is no core's.
function read(text) {
	let out = {};
	for (let line in split(text ?? '', '\n')) {
		let f = split(trim(line), /[ \t]+/);
		let m = match(f[0] ?? '', /^cpu([0-9]+)$/);
		if (!m || length(f) < 8)
			continue;
		let total = 0;
		for (let i = 1; i <= 8 && i < length(f); i++)
			total += int(f[i]);
		out[m[1]] = { total: total, idle: int(f[4]) + int(f[5]), softirq: int(f[7]) };
	}
	return out;
}

// busiest is the core that was busiest between two readings: its number,
// how busy it was in percent of itself, and how much of itself went on
// softirqs. The lowest of those as busy. null where no core has time
// between the two, as at the first reading.
function busiest(was, now) {
	let out = null;
	for (let n in sort(keys(now ?? {}), (a, b) => +a - +b)) {
		let c = now[n], w = was?.[n];
		if (!w || !(c.total > w.total))
			continue;
		let span = c.total - w.total;
		let busy = max(0, min(100, int(100 - 100.0 * (c.idle - w.idle) / span + 0.5)));
		if (out && busy <= out.busy)
			continue;
		out = { core: +n, busy: busy, softirq: max(0, min(100, int(100.0 * (c.softirq - w.softirq) / span + 0.5))) };
	}
	return out;
}

export { read, busiest };
