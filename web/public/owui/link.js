/*
 * Open WebUI sidebar entry that links back to the cost tracker.
 *
 * Open WebUI loads /static/loader.js on every page and ships it empty as a
 * customization hook (see open-webui/backend/open_webui/config.py). The reverse
 * proxy rewrites that path to {BASE_PATH}/owui/link.js, so this file is
 * executed inside the Open WebUI SPA.
 *
 * It is served like any other embedded static asset; the __BASE_PATH__ token is
 * replaced at startup (see internal/api/assets.go). Keep the rewrite target in
 * sync with that asset path.
 *
 * Open WebUI is a Svelte SPA: the sidebar is rendered client-side and rebuilt
 * on navigation, so rather than inserting the entry once we (re)insert it
 * whenever it disappears. rel="external" forces a real navigation to the
 * tracker; without it SvelteKit's router would try to handle the {BASE_PATH}/
 * URL itself.
 */
(() => {
	'use strict';

	const BASE = '__BASE_PATH__';
	const LABEL = 'Cost';

	const ICON = `<svg class="size-4" aria-hidden="true" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
		<path d="M3 20h18" />
		<path d="M6.5 16.5v-5" />
		<path d="M12 16.5v-9" />
		<path d="M17.5 16.5v-3" />
	</svg>`;

	// Full-width entry for the expanded sidebar. Classes mirror Open WebUI's
	// #sidebar-new-chat-button and pinned menu items so it looks native (and so
	// Tailwind has already generated the utilities).
	const expandedEntry = () => {
		const el = document.createElement('div');
		el.id = 'sidebar-cost-entry';
		el.setAttribute('data-cost-entry', '');
		el.className = 'px-1 flex justify-center text-gray-700 dark:text-gray-300';
		el.innerHTML = `<a id="sidebar-cost-button" href="${BASE}" rel="external" draggable="false" aria-label="${LABEL}" class="group grow flex items-center space-x-2 rounded-xl px-2 py-1.5 hover:bg-gray-100 dark:hover:bg-gray-900 transition outline-none">
			<div class="self-center flex size-4 shrink-0 items-center justify-center">${ICON}</div>
			<div class="flex flex-1 self-center translate-y-[0.5px]">
				<div class="self-center text-[0.8125rem] leading-5">${LABEL}</div>
			</div>
		</a>`;
		return el;
	};

	// Icon-only entry for the collapsed sidebar rail. The rail nests its nav
	// items inside the sidebar-toggle <button>, so this is inserted as its
	// sibling instead.
	const railEntry = () => {
		const el = document.createElement('div');
		el.id = 'sidebar-cost-entry-rail';
		el.setAttribute('data-cost-entry', '');
		el.className = 'flex items-center justify-center';
		el.innerHTML = `<a id="sidebar-cost-button-rail" href="${BASE}" rel="external" draggable="false" title="${LABEL}" aria-label="${LABEL}" class="cursor-pointer flex size-8 items-center justify-center transition group">
			<div class="self-center flex size-[calc(30px*var(--app-text-scale,1))] items-center justify-center rounded-lg transition group-hover:bg-gray-100 dark:group-hover:bg-gray-900">${ICON}</div>
		</a>`;
		return el;
	};

	const ensure = () => {
		// #sidebar is whichever sidebar Open WebUI is currently showing: the
		// expanded nav when open, the icon rail when collapsed.
		const sidebar = document.getElementById('sidebar');
		if (!sidebar || sidebar.querySelector('[data-cost-entry]')) {
			return;
		}

		const pinned = sidebar.querySelector('#pinned-menu-items-list');
		if (pinned) {
			pinned.after(expandedEntry());
			return;
		}

		const toggle = sidebar.querySelector(':scope > button');
		if (toggle) {
			toggle.after(railEntry());
		}
	};

	let queued = false;
	const queue = () => {
		if (queued) {
			return;
		}
		queued = true;
		requestAnimationFrame(() => {
			queued = false;
			ensure();
		});
	};

	const start = () => {
		ensure();
		new MutationObserver(queue).observe(document.documentElement, {
			childList: true,
			subtree: true
		});
	};

	if (document.readyState === 'loading') {
		document.addEventListener('DOMContentLoaded', start, { once: true });
	} else {
		start();
	}
})();
