// The words the UI calls the two trees by (0439). The API, the change log
// and the stored IDs keep their own: locations and services. People see
// sites, which hold APs and smaller sites, and profiles, which hold
// networks and are used at sites. A page's address says the same words.

export const TREES = {
	locations: { path: 'sites', one: 'site', many: 'sites', title: 'Sites' },
	services: { path: 'profiles', one: 'profile', many: 'profiles', title: 'Profiles' },
};

// treeOfPath is the tree an address's first part names, new words or old.
const TREE_OF = { sites: 'locations', profiles: 'services', locations: 'locations', services: 'services' };

export function treeOfPath(part) {
	return TREE_OF[part] || null;
}

// treePath is the address part of a tree: sites or profiles.
export function treePath(tree) {
	return TREES[tree]?.path || tree;
}

// treeHref is the address of a node of a tree, a tab under it where given,
// without its #.
export function treeHref(tree, id, tab) {
	return `/${treePath(tree)}${id ? `/${encodeURIComponent(id)}` : ''}${tab ? `/${tab}` : ''}`;
}

// oneOf is what one node of a tree is called: a site or a profile.
export function oneOf(tree) {
	return TREES[tree]?.one || 'site';
}

// manyOf is more than one: sites or profiles.
export function manyOf(tree) {
	return TREES[tree]?.many || 'sites';
}

// titleOf is a tree's name as a section's: Sites or Profiles.
export function titleOf(tree) {
	return TREES[tree]?.title || tree;
}

// Built-in names people see in new words: the builtin isolated site in
// which new APs wait was named Landing Zone (0032), and its name is
// replayed from the change log as it was made, so it is shown as New APs.
const SHOWN = { 'landing-zone': ['Landing Zone', 'New APs'] };

// shownName is the name a node is shown by: its own, but for a builtin
// still named as it was made.
export function shownName(n) {
	const s = SHOWN[n.id];
	return s && n.name === s[0] ? s[1] : n.name;
}
