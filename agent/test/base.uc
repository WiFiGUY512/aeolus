// What every daemon takes from aeolus.base: TestAgentBase runs this with
// the real ucode, the log module stood in for by agent/test/stubs/log.uc,
// and compares what it prints with base.out.
//
//	ucode -L 'agent/test/stubs/*.uc' -L 'agent/files/usr/share/ucode/*.uc' agent/test/base.uc

'use strict';

import * as fs from 'fs';
import { log, note, read, store, now, answered, test_window } from 'aeolus.base';
import { said } from 'log';   // the stand-in's: what was said, and how

let c = clock(true);
let dir = sprintf('/tmp/aeolus-base-%d-%d', c[0], c[1]);
fs.mkdir(dir);
let f = dir + '/kept';

// A file that is not there reads as null; one stored reads back trimmed,
// and is kept as it was given; its temporary file is gone.
printf('missing %J\n', read(f));
printf('store %J\n', store(f, "  two words \n") == true);
printf('read %J, kept as %J\n', read(f), fs.readfile(f));
printf('its temporary file left %J\n', fs.access(f + '.new') == true);

// A temporary file of the caller's own name, for a file two write.
printf('store again %J, read %J\n', store(f, 'again', '.mine') == true, read(f));
printf('its own temporary file left %J\n', fs.access(f + '.mine') == true);

// Nowhere to write the temporary file: false, and the file is as it was.
printf('nowhere to write %J, still %J\n', store(dir + '/none/kept', 'x'), read(f));
fs.unlink(f);
fs.rmdir(dir);

// Steady time: seconds, as a number with a fraction, that does not go back.
let a = now(), b = now();
printf('now is a %s, of seconds %J, and goes on %J\n', type(a), a > 0 && a < 1e10, b >= a);

// What a request on a connection kept open came to (0397): its answer's
// status where the answer's header came; not answered, 0, where none did,
// whatever status the connection still says from the answer before; and 0
// where it says none.
printf('answered %J, refused %J, over with no answer %J, no status %J %J\n',
	answered(true, 200), answered(true, 401), answered(false, 200), answered(true, null), answered(false, null));

// Whether the AP holds still, in a test window (0344), as its UCI package
// says through the caller's cursor: until the window's end by the AP's
// clock; not past it, with no end said, with one that is no time, or with
// no such section.
let held = (kind, until) => ({ get: (pkg, sec, opt) => pkg != 'aeolus' || sec != 'aeolus_hold' ? null : opt == null ? kind : opt == 'until' ? until : null });
printf('test window %J, over %J, no end %J, no time %J, none %J, another section %J\n',
	test_window(held('hold', '' + (time() + 600))), test_window(held('hold', '' + (time() - 1))), test_window(held('hold', null)),
	test_window(held('hold', 'soon')), test_window(held(null, null)), test_window(held('rrm', '' + (time() + 600))));

// What is said goes to the system log as printf would write it: log as
// information, note as a warning.
log('came %s at %d dBm', 'on', -60);
note('%d%% full', 90);
printf('said %J\n', said);
