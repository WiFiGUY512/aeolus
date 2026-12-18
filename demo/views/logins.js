// The Library's switch logins (0440): how the manager signs in to the
// switches it reads, by Arista's eAPI with a user and password, or by SNMP,
// v2c with a community or v3 with a user and its auth and privacy. Each is
// made once and picked for any number of switches; its secrets are sealed
// and never shown. Only an Org admin makes, changes or removes one.

import { h, link } from '../dom.js';
import { post } from '../api.js';
import { flash, redrawNow } from '../refresh.js';

// The ways a switch is read, as the form offers them: its way, SNMP's
// version, and what it is called.
const WAYS = [
	['eapi', '', 'eAPI (Arista)'],
	['snmp', '2c', 'SNMP v2c'],
	['snmp', '3', 'SNMP v3'],
];
const AUTHS = ['none', 'md5', 'sha', 'sha224', 'sha256', 'sha384', 'sha512'];
const PRIVACY = ['none', 'des', 'aes', 'aes192', 'aes256'];

// wayOf is how a login reads, in a few words.
export function wayOf(k) {
	if (k.way === 'eapi') return `eAPI as ${k.user}`;
	if (k.version === '2c') return 'SNMP v2c';
	const sec = k.auth && k.auth !== 'none' ? `, ${k.auth}${k.privacy && k.privacy !== 'none' ? `/${k.privacy}` : ''}` : ', no auth';
	return `SNMP v3 as ${k.user}${sec}`;
}

// loginForm is the form that makes a login, or changes k: only the fields
// of its way are shown, and a secret left empty keeps the one it has. done
// runs once it is saved.
function loginForm(k, done, cancel) {
	// A setting of another's is drawn under it, a level deeper each (0428).
	const field = (label, help, input, level = 0) => h('label', { class: `field${level ? ` under under${level}` : ''}` },
		h('span', { class: 'label', title: help }, label), input);
	const secret = (has, what) => h('input', { type: 'password', autocomplete: 'new-password', maxlength: 128,
		placeholder: has ? `set: empty keeps it` : what, 'aria-label': what });
	const name = h('input', { type: 'text', maxlength: 64, value: k?.name || '', placeholder: 'Lab switches' });
	const way = h('select', null, WAYS.map(([w, v, label], i) => h('option', { value: String(i), selected: k && k.way === w && (k.version || '') === v }, label)));
	const user = h('input', { type: 'text', maxlength: 64, value: k?.user || '', autocomplete: 'off', placeholder: 'aeolus' });
	const password = secret(k?.password, 'its password');
	const community = secret(k?.community, 'the community');
	const auth = h('select', null, AUTHS.map((a) => h('option', { value: a, selected: (k?.auth || 'sha256') === a }, a)));
	const authPassword = secret(k?.auth_password, '8 characters at least');
	const privacy = h('select', null, PRIVACY.map((p) => h('option', { value: p, selected: (k?.privacy || 'aes') === p }, p)));
	const privacyPassword = secret(k?.privacy_password, '8 characters at least');
	const port = h('input', { type: 'number', min: 1, max: 65535, value: k?.port || '' });
	const rows = {
		user: field('User', 'The account on the switch the manager signs in as. Read-only is all it needs: on an Arista, role network-operator.', user),
		password: field('Password', "That account's password. Sealed once saved, and never shown again.", password),
		community: field('Community', 'The read-only community the switch answers SNMP v2c with. Sealed once saved.', community),
		auth: field('Auth', 'How the user proves itself to the switch: sha256 or better where the switch has it; none only where it has nothing else.', auth),
		authPassword: field('Auth password', "The user's auth password, 8 characters at least. Sealed once saved.", authPassword, 1),
		privacy: field('Privacy', 'Whether what the switch answers is encrypted on the wire: aes where the switch has it. Needs auth.', privacy, 1),
		privacyPassword: field('Privacy password', "The user's privacy password, 8 characters at least. Sealed once saved.", privacyPassword, 2),
	};
	const shape = () => {
		const [w, v] = WAYS[Number(way.value)];
		const v3 = w === 'snmp' && v === '3';
		rows.user.hidden = !(w === 'eapi' || v3);
		rows.password.hidden = w !== 'eapi';
		rows.community.hidden = !(w === 'snmp' && v === '2c');
		rows.auth.hidden = !v3;
		rows.authPassword.hidden = !v3 || auth.value === 'none';
		rows.privacy.hidden = !v3 || auth.value === 'none';
		rows.privacyPassword.hidden = rows.privacy.hidden || privacy.value === 'none';
		port.placeholder = w === 'eapi' ? '443' : '161';
	};
	way.addEventListener('change', shape);
	auth.addEventListener('change', shape);
	privacy.addEventListener('change', shape);
	shape();
	const msg = h('div', { class: 'error' });
	const save = h('button', { type: 'submit', class: 'button primary' }, k ? 'Save' : 'Make it');
	const form = h('form', { class: 'fieldform', onsubmit: async (e) => {
		e.preventDefault();
		const [w, v] = WAYS[Number(way.value)];
		const value = { name: name.value.trim(), way: w };
		const put = (key, input) => { if (!input.closest('label').hidden && input.value !== '') value[key] = input.value; };
		put('user', user);
		put('password', password);
		put('community', community);
		if (w === 'snmp') {
			value.version = v;
			if (v === '3') {
				value.auth = auth.value;
				value.privacy = auth.value === 'none' ? 'none' : privacy.value;
				put('auth_password', authPassword);
				if (value.privacy !== 'none') put('privacy_password', privacyPassword);
			}
		}
		if (port.value) value.port = Number(port.value);
		save.disabled = true;
		msg.textContent = '';
		try {
			const op = { kind: 'set-switch-login', value };
			if (k) op.login = k.id;
			const res = await post('/v1/changes', { op });
			flash(`Saved as change #${res.change.seq}. ${k ? `${value.name} is` : 'The new login is'} used for the switches that pick it from their next reading, within a minute.`);
			done();
		} catch (err) {
			msg.textContent = err.message;
			save.disabled = false;
		}
	} },
	h('div', { class: 'fields' },
		field('Name', 'What the login is called where a switch picks it.', name),
		field('Reads by', "How the manager reads the switch: Arista's eAPI over HTTPS, or SNMP for other makes. SNMP v3 is the one that keeps its secrets off the wire.", way),
		rows.user, rows.password, rows.community, rows.auth, rows.authPassword, rows.privacy, rows.privacyPassword,
		field('Port', 'Only where the switch does not answer on its usual port: 443 for eAPI, 161 for SNMP. Empty for the usual.', port)),
	h('div', { class: 'actions' }, save, h('button', { type: 'button', class: 'button', onclick: cancel }, 'Cancel')),
	msg);
	queueMicrotask(() => name.focus());
	return form;
}

// loginsSection is the Library's switch logins: each with how it reads and
// the switches it reads, by site; and for an Org admin, New login…, Edit
// and Remove. lib is GET /v1/library.
export function loginsSection(ctx, lib) {
	const logins = lib.switch_logins || [];
	const edit = lib.switch_logins_edit;
	const form = h('div');
	const open = (k) => form.replaceChildren(loginForm(k, () => { form.replaceChildren(); redrawNow(); }, () => form.replaceChildren()));
	const msg = h('div', { class: 'error', hidden: true });
	const remove = async (k) => {
		if (!window.confirm(`Remove the switch login ${k.name}? Its sealed secrets go with it.`)) return;
		msg.hidden = true;
		try {
			const res = await post('/v1/changes', { op: { kind: 'remove-switch-login', login: k.id } });
			flash(`Saved as change #${res.change.seq}. ${k.name} is gone.`);
			redrawNow();
		} catch (e) {
			msg.textContent = e.message;
			msg.hidden = false;
		}
	};
	const used = (k) => k.used.length === 0
		? h('span', { class: 'sub' }, 'no switch yet')
		: k.used.map((u) => h('div', null, link(`/sites/${encodeURIComponent(u.node)}/wired/switches`, ctx.name('locations', u.node)), ': ',
			u.site ? h('span', { title: 'Every switch of this site and those below it, but those with a login of their own' }, "the site's login")
				: h('span', { class: 'mono' }, u.switches.join(', '))));
	return h('section', { class: 'panel' },
		h('h2', { class: 'withcontrols' }, h('span', { class: 'title' }, 'Switch logins'),
			h('span', { class: 'note' }, 'how the manager signs in to the switches it reads: a site picks one for its switches, and any switch may have one of its own'),
			edit && h('span', { class: 'controls' }, h('button', { type: 'button', class: 'button small', onclick: () => open(null) }, 'New login…'))),
		form,
		logins.length === 0
			? h('p', { class: 'sub pad' }, edit
				? 'No switch login yet. Make one with New login…, then pick it for a site, or for one switch, under the site\'s Wired, Switches.'
				: 'No switch login yet. An admin at the Org makes them.')
			: h('table', { class: 'list' },
				h('tr', null, ['Login', 'Reads by', 'Switches', ''].map((c) => h('th', null, c))),
				logins.map((k) => h('tr', null,
					h('td', null, h('div', null, k.name), h('div', { class: 'mono sub' }, k.id)),
					h('td', null, wayOf(k), k.port ? h('span', { class: 'sub' }, ` port ${k.port}`) : null),
					h('td', null, used(k)),
					h('td', null, k.can_edit && [
						h('button', { type: 'button', class: 'button small', onclick: () => open(k) }, 'Edit'), ' ',
						h('button', { type: 'button', class: 'button small danger', disabled: k.used.length > 0,
							title: k.used.length > 0 ? 'Switches are read with it: pick another login for them first' : 'Take it away', onclick: () => remove(k) }, 'Remove'),
					])))),
		msg);
}
