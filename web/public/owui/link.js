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
 * whenever it disappears.
 *
 * A plain click shows the dashboard inline: an iframe fixed over Open WebUI's
 * content area, right of the sidebar, so the sidebar keeps working as the way
 * back. Following any other sidebar link (or any navigation) closes it.
 * Opening it adds a history entry, so Back closes it and Forward or a reload
 * reopens it. The iframe is appended to <body>, outside the DOM Svelte
 * manages. On narrow
 * screens, and for modified clicks (new tab/window), the link navigates for
 * real; rel="external" keeps SvelteKit's router from handling the
 * {BASE_PATH}/ URL itself.
 */
(() => {
	'use strict';

	const BASE = '__BASE_PATH__';
	const LABEL = 'Cost';
	// Open WebUI's `mobile` breakpoint (Tailwind md); its sidebar overlays the
	// content there, so the dashboard opens as a page instead.
	const NARROW = window.matchMedia('(max-width: 767px)');
	// Below Open WebUI's modals and mobile sidebar (z-40/z-50).
	const Z_INDEX = '30';
	// Open WebUI's selected sidebar item.
	const ACTIVE = ['bg-gray-100', 'dark:bg-gray-900'];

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
			<div data-cost-highlight class="self-center flex size-[calc(30px*var(--app-text-scale,1))] items-center justify-center rounded-lg transition group-hover:bg-gray-100 dark:group-hover:bg-gray-900">${ICON}</div>
		</a>`;
		return el;
	};

	let frame = null; // the inline dashboard, while shown
	let openedAt = ''; // location.href when it was opened
	// Marks the history entry pushed on open. The entry keeps SvelteKit's own
	// state (its history index), so its router treats returning to it as
	// returning to the page underneath rather than an unknown entry.
	const STATE_KEY = 'costTrackerInline';
	const inlineEntry = () => !!history.state?.[STATE_KEY];
	let observed = null; // sidebar element under resizeObserver

	// Track the sidebar's right edge: it changes width when collapsed to the
	// rail, resized, or animated. The expanded sidebar's resize handle
	// (#sidebar-resizer) overhangs that edge and is only grabbable on the
	// overhang, so start after it.
	const place = () => {
		if (!frame) {
			return;
		}
		const sidebar = document.getElementById('sidebar');
		const handle = document.querySelector('#sidebar-resizer > *');
		const right = Math.max(sidebar?.getBoundingClientRect().right ?? 0, handle?.getBoundingClientRect().right ?? 0);
		const left = !NARROW.matches && sidebar ? Math.round(right) : 0;
		frame.style.left = `${left}px`;
		frame.style.width = `calc(100vw - ${left}px)`;
	};
	const resizeObserver = new ResizeObserver(place);

	// Highlight the entry while the dashboard is shown.
	const mark = () => {
		for (const a of document.querySelectorAll('[data-cost-entry] a')) {
			const target = a.querySelector('[data-cost-highlight]') ?? a;
			for (const c of ACTIVE) {
				target.classList.toggle(c, !!frame);
			}
			if (frame) {
				a.setAttribute('aria-current', 'page');
			} else {
				a.removeAttribute('aria-current');
			}
		}
	};

	const open = () => {
		if (!frame) {
			frame = document.createElement('iframe');
			frame.id = 'cost-tracker-frame';
			frame.title = LABEL;
			frame.src = `${BASE}/`;
			frame.className = 'bg-white dark:bg-gray-900';
			Object.assign(frame.style, {
				position: 'fixed',
				top: '0',
				height: '100%',
				border: '0',
				zIndex: Z_INDEX
			});
			document.body.append(frame);
		}
		openedAt = location.href;
		if (!inlineEntry()) {
			history.pushState({ ...history.state, [STATE_KEY]: true }, '');
		}
		place();
		mark();
	};

	const close = () => {
		if (!frame) {
			return;
		}
		frame.remove();
		frame = null;
		mark();
	};

	const onEntryClick = (e) => {
		if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || NARROW.matches) {
			return;
		}
		e.preventDefault();
		open();
	};

	const entry = (make) => {
		const el = make();
		el.querySelector('a').addEventListener('click', onEntryClick);
		return el;
	};

	const ensure = () => {
		// #sidebar is whichever sidebar Open WebUI is currently showing: the
		// expanded nav when open, the icon rail when collapsed.
		const sidebar = document.getElementById('sidebar');
		if (sidebar !== observed) {
			if (observed) {
				resizeObserver.unobserve(observed);
			}
			if (sidebar) {
				resizeObserver.observe(sidebar);
			}
			observed = sidebar;
		}
		if (!sidebar || sidebar.querySelector('[data-cost-entry]')) {
			return;
		}

		const pinned = sidebar.querySelector('#pinned-menu-items-list');
		if (pinned) {
			pinned.after(entry(expandedEntry));
		} else {
			const toggle = sidebar.querySelector(':scope > button');
			if (toggle) {
				toggle.after(entry(railEntry));
			}
		}
		mark();
	};

	// Any Open WebUI navigation closes the dashboard: either the URL changes,
	// or (e.g. "New Chat" while already on /) another sidebar link is
	// followed.
	const closeOnNavigation = () => {
		if (frame && location.href !== openedAt) {
			close();
		}
	};
	// SvelteKit replaces the entry's state on startup (after a reload) without
	// keeping other keys; mark it again while the dashboard is shown.
	const remark = () => {
		if (frame && location.href === openedAt && !inlineEntry()) {
			history.replaceState({ ...history.state, [STATE_KEY]: true }, '');
		}
	};
	const onPopState = () => {
		if (inlineEntry() && !NARROW.matches) {
			open();
		} else {
			close();
		}
	};
	const closeOnSidebarLink = (e) => {
		const a = e.target instanceof Element ? e.target.closest('#sidebar a[href]') : null;
		if (frame && a && !a.closest('[data-cost-entry]') && !(e.metaKey || e.ctrlKey || e.shiftKey)) {
			close();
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
			closeOnNavigation();
			remark();
			ensure();
			place();
		});
	};

	const start = () => {
		ensure();
		if (inlineEntry() && !NARROW.matches) {
			open();
		}
		document.addEventListener('click', closeOnSidebarLink, true);
		window.addEventListener('popstate', onPopState);
		window.addEventListener('resize', place);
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
