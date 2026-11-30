// A stand-in for ucode's log module, for a test of what goes through it
// (agent/test/base.uc): syslog keeps what it is given, written out as the
// system log would write it, with how it was said. CI's ucode is built
// without the module itself (0040).

let said = [];
const LOG_INFO = 'info';
const LOG_WARNING = 'warning';

function syslog(level, fmt, ...args) {
	push(said, level + ': ' + sprintf(fmt, ...args));
}

export { said, syslog, LOG_INFO, LOG_WARNING };
