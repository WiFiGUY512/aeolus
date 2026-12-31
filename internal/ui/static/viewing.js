// The viewing listener's pages (0464), which another site shows inside its
// own, as Home Assistant's sidebar does: they only show.

import { h } from './dom.js';

// openManager is the button to the manager's own pages, where things are
// changed. The manager says where those are if it knows; else they are taken
// to be on this host, at the manager's port.
export function openManager(viewing) {
	return h('a', { class: 'button small primary', href: viewing.manage || `https://${location.hostname}:8443`, target: '_blank', rel: 'noopener noreferrer' }, 'Open the manager');
}
