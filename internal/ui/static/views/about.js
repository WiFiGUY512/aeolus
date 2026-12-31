// About Aeolus (0441): what the mark at the top of the rail opens. The
// manager's release, the agent release it gives the APs, and where its code
// is kept, to name in a problem report or to read.

import { h } from '../dom.js';
import { get, managerPath } from '../api.js';

// about opens the About box over the page: shut by Close, Escape, or a
// click outside it.
export function about(ctx) {
	const version = ctx?.who?.version || '';
	const source = ctx?.who?.source || '';
	const agent = h('span', { class: 'sub' }, '…');
	const copy = h('button', { type: 'button', class: 'button small', disabled: !version, title: 'Copy the release, to name it in a problem report' }, 'Copy');
	copy.addEventListener('click', async () => {
		await navigator.clipboard?.writeText(version).catch(() => {});
		copy.textContent = 'Copied';
	});
	const row = (name, help, ...value) => h('tr', null, h('th', { title: help }, name), h('td', null, ...value));
	const close = h('button', { type: 'button', class: 'button' }, 'Close');
	// Its padding is the body's, so a click on the dialog itself is one on
	// the backdrop.
	const dialog = h('dialog', { class: 'about', 'aria-labelledby': 'about-title' }, h('div', { class: 'aboutbody' },
		h('div', { class: 'abouthead' },
			h('img', { class: 'mark', src: managerPath('/ui/mark.svg'), alt: '' }),
			h('div', null, h('h2', { id: 'about-title' }, 'Aeolus'), h('div', { class: 'sub' }, 'The manager for OpenWrt Wi-Fi, free for any OpenWrt hardware.'))),
		h('table', { class: 'aboutrows' },
			row('Release', "This manager's own release, and the commit it was built from", h('span', { class: 'mono' }, version || 'not known: a build made by hand'), ' ', copy),
			row('AP agent', 'The release of the agent the manager gives the APs; each updates itself to it', agent),
			row('Code', 'Where the code is kept, in git: its history, releases and decisions', source
				? h('a', { href: source, target: '_blank', rel: 'noopener noreferrer', class: 'mono' }, source)
				: h('span', { class: 'sub' }, 'not known'))),
		h('div', { class: 'actions' }, close)));
	const shut = () => { dialog.close(); dialog.remove(); };
	close.addEventListener('click', shut);
	dialog.addEventListener('close', () => dialog.remove());
	// A click on the backdrop lands on the dialog itself.
	dialog.addEventListener('click', (e) => { if (e.target === dialog) shut(); });
	document.body.append(dialog);
	dialog.showModal();
	get('/v1/agent/versions').then((r) => {
		agent.className = r.current ? 'mono' : 'sub';
		agent.textContent = r.current || 'not known';
	}, () => { agent.textContent = 'not shown to you'; });
}
