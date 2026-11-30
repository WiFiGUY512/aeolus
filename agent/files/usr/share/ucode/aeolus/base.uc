// What every daemon of the agent needs: to say a thing in the system log,
// to read a small file and to write one whole, to tell steady time, to tell
// whether what it sent the manager was answered, and to tell whether the AP
// holds still in a test window.
// Seven daemons each had their own copy of these, the same but for a name.
//
// It imports fs and log alone, which each of those daemons imports itself:
// the agent's files outlive a sysupgrade and its packages do not, and a
// daemon that needs none of the packages still starts while they are
// missing (0234, 0237). Anything more imported here would stop every
// daemon that takes this in that window. It keeps nothing of its own, so
// it is the same to each of them.
//
// The agent itself (aeolus-agent) does not take it: what it says, reads and
// writes is its own, and it must start whatever becomes of this file.

'use strict';

import * as fs from 'fs';
import { syslog, LOG_INFO, LOG_WARNING } from 'log';

// log says a thing in the system log, as printf would write it, under the
// name the daemon gave openlog; note says it as a warning.
function log(fmt, ...args) {
	syslog(LOG_INFO, fmt, ...args);
}

function note(fmt, ...args) {
	syslog(LOG_WARNING, fmt, ...args);
}

// read is a file's text, trimmed, or null where it cannot be read.
function read(path) {
	let v = fs.readfile(path);
	return v == null ? null : trim(v);
}

// store writes a file whole, through a temporary one beside it, so it is
// never half written. suffix names the temporary one where '.new' may be
// another writer's: two writers of one temporary file could rename the
// other's half-written one into place.
function store(path, data, suffix) {
	let tmp = path + (suffix ?? '.new');
	if (fs.writefile(tmp, data) == null)
		return false;
	return fs.rename(tmp, path);
}

// now is steady time in seconds, to the microsecond: the clock's own steps
// move nothing that is timed by it.
function now() {
	let c = clock(true);
	return c[0] + c[1] / 1e9;
}

// answered is what a request on a connection kept open came to, asked as
// the connection says it is over (data_eof): the status of its answer where
// that answer's header came since it was sent (head), and 0, not answered,
// where none did. status is what the connection says its status is.
//
// A connection the manager closed while nothing was on it is not known to
// be gone. The next request on it is over at once with no answer, told as
// one that ended well is, and libuclient still gives the status of the
// answer before, which it keeps from one request to the next. Taken for
// this request's own, a 200 from before had what was sent let go as taken:
// an AP that was recording lost a minute at the manager's restart (0397).
function answered(head, status) {
	return head && type(status) == 'int' ? status : 0;
}

// test_window says whether the AP holds still now, in a test window
// (0344), as the agent's UCI package says it, read through c, the caller's
// cursor: until the window's end, by the AP's own clock. A daemon asks at
// each of its looks, so a window that begins or ends takes hold within
// one. The cursor is the caller's: this module imports no package (above).
function test_window(c) {
	if (c.get('aeolus', 'aeolus_hold') != 'hold')
		return false;
	let until = int(c.get('aeolus', 'aeolus_hold', 'until') ?? 0);
	return until > 0 && time() < until;
}

// Exported in one statement: this ucode version cannot parse a comment
// that follows an exported function declaration.
export { log, note, read, store, now, answered, test_window };
