// The "hud" layout's menu bar (assist-hud.js mounts it over the three
// columns): Game, Reports, Settings and Help, built from the View's
// sections by id (assist-hud-data.js menuOf), so whatever the core adds
// to them shows here. Game holds the actions: every one in a submenu
// per section, then the starred ones, each with a star to toggle (a
// click on it, or * on the focused item).
//
// Alt+<key> stays the items' (every letter may be an item's key: lists
// take the ones commands don't), so the bar opens as a Windows one does
// without a letter: F10, or Alt pressed and let go on its own; then a
// menu's underlined letter, the arrows, Enter and Esc. Focus is in the
// bar while it is open, so no key reaches the game.
(function () {
	"use strict";
	const { el, sectionsOf, usable } = window.TwHelperKit;
	const { menuOf, isAction, starLabel } = window.TwHud;
	const F10 = "\x1b[21~";
	const MENUS = [["game", "Game"], ["reports", "Reports"], ["settings", "Settings"], ["help", "Help"]];
	const LAYOUT_LABELS = { classic: "Classic", hud: "HUD", off: "Off" };
	const SKIN_LABELS = { win95: "Win95", bbs: "BBS", lcars: "LCARS" };

	class HudMenu {
		constructor(layout) {
			this.L = layout;
			this.h = layout.h;
			this.node = el("nav", "hud-menubar");
			this.node.setAttribute("role", "menubar");
			this.node.setAttribute("aria-label", "Kelvin Helper menu");
			this.dialog = el("div", "assist-hud hud-dialog");
			this.dialog.setAttribute("role", "dialog");
			this.dialog.setAttribute("aria-modal", "true");
			this.dialog.hidden = true;
			this.open = -1; // the open menu's index
			this.sub = -1; // the open menu's open submenu's index
			this.path = []; // the focused item: [index] or [index, sub index]
			this.sig = "";
			this.altAlone = false;
			this.node.addEventListener("keydown", (e) => this.onKey(e));
			this.dialog.addEventListener("keydown", (e) => {
				if (e.key === "Escape" || e.key === "Enter") { e.preventDefault(); this.closeDialog(); }
			});
			this.onDoc = (e) => { if (this.open >= 0 && !this.node.contains(e.target)) this.close(false); };
			// Alt pressed and let go with nothing between opens the bar,
			// wherever focus is (the terminal's textarea included).
			this.onAltDown = (e) => {
				this.altAlone = e.key === "Alt" && !e.repeat;
				// F10 too, before the terminal sends it to the game.
				if (e.key === "F10" && !e.altKey && !e.ctrlKey && !e.metaKey && !e.shiftKey) {
					e.preventDefault();
					e.stopPropagation();
					if (this.open >= 0 || this.node.contains(document.activeElement)) this.close(true); else this.activate();
				}
			};
			this.onAltUp = (e) => {
				if (e.key !== "Alt" || !this.altAlone) return;
				this.altAlone = false;
				e.preventDefault(); // Firefox would show its own menu bar
				if (this.open >= 0) this.close(true); else this.activate();
			};
		}

		mount(area) {
			area.before(this.node);
			document.body.append(this.dialog);
			document.addEventListener("pointerdown", this.onDoc);
			document.addEventListener("keydown", this.onAltDown, true);
			document.addEventListener("keyup", this.onAltUp, true);
		}
		unmount() {
			this.close(false);
			this.closeDialog(false);
			this.node.remove();
			this.dialog.remove();
			document.removeEventListener("pointerdown", this.onDoc);
			document.removeEventListener("keydown", this.onAltDown, true);
			document.removeEventListener("keyup", this.onAltUp, true);
		}

		// key takes the terminal's F10 (the bar's key in Windows).
		key(data) {
			if (data !== F10) return false;
			this.activate();
			return true;
		}

		// menus is the bar's content from the View: for each menu, its
		// items as {label, keys, disabled, run, checked, sub}.
		menus(v) {
			const h = this.h;
			const entry = (it, star) => ({ label: it.label, keys: it.key ? "Alt+" + it.key : "", mn: it.key, title: it.detail || "",
				more: it.more || "", disabled: !usable(v, it) || h.busy(), run: () => h.choose(it),
				star: star ? { on: !!it.starred, label: starLabel(it), toggle: () => h.star(it, !it.starred) } : undefined });
			const fromView = (id) => sectionsOf(v).filter((s) => menuOf(s) === id).flatMap((s) => (s.items || []).map((it) => entry(it)));
			const hang = document.getElementById("play-hangup");
			// Every action in a submenu per section, then the starred ones,
			// each once (an ID may be in two sections). The submenus come
			// first so starring one doesn't move them under the pointer.
			const acts = sectionsOf(v).filter(isAction);
			const seen = new Set();
			const starred = acts.flatMap((s) => s.items || []).filter((it) => it.starred && !seen.has(it.id) && seen.add(it.id))
				.map((it) => entry(it, true));
			const game = acts.filter((s) => (s.items || []).length)
				.map((s) => ({ label: s.title, sub: s.items.map((it) => entry(it, true)) }));
			if (v && !v.offline) {
				game.push({ sep: true }, ...(starred.length ? starred : [{ label: "Nothing starred yet", disabled: true }]));
			}
			if (v && v.running) game.push({ label: "Stop the errand", keys: "Esc", disabled: !!v.running.stopping, run: () => h.stop() });
			game.push({ sep: true }, { label: "Hang up", disabled: !hang || hang.disabled, run: () => hang.click() });
			const settings = fromView("settings");
			const pick = (names, labels, now, set) => names.map((n) => ({
				label: labels[n] || n, checked: n === now, run: () => set(n) }));
			settings.push({ sep: true },
				{ label: "Layout", sub: pick(Object.keys(LAYOUT_LABELS).filter((n) => n in h.layouts), LAYOUT_LABELS, h.layoutName, (n) => h.setLayout(n)) },
				{ label: "Skin", sub: pick(h.skins(), SKIN_LABELS, h.skin, (n) => h.setSkin(n)) });
			// The terminal's text size (play.js): Auto fits the window.
			const font = window.TwTermFont;
			if (font) {
				const sizes = [0, ...font.sizes];
				const labels = Object.fromEntries(sizes.map((n) => [n, n ? n + "px" : "Auto"]));
				settings.push({ label: "Terminal text", sub: pick(sizes, labels, font.get(), (n) => font.set(n)) });
			}
			const items = {
				game, reports: fromView("reports"), settings,
				help: [{ label: "Keys", run: () => this.showKeys() }, { label: "About", run: () => this.showAbout() }],
			};
			return MENUS.map(([id, label]) => ({ id, label, items: items[id] }));
		}

		// render draws the bar; an open menu is drawn again only when what
		// it shows changed (Views come many times a second while an errand
		// runs, and a node replaced under the mouse loses its click).
		render(v) {
			this.view = v;
			this.data = this.menus(v);
			const sig = JSON.stringify(this.data, (k, x) => (typeof x === "function" ? undefined : x)) + [this.open, this.sub, this.path];
			if (sig === this.sig) return;
			this.sig = sig;
			const had = this.node.contains(document.activeElement);
			const hint = el("span", "hud-mhint", "F10: menu");
			hint.setAttribute("aria-hidden", "true");
			this.node.replaceChildren(...this.data.map((m, i) => this.bar(m, i)), hint);
			if (had) this.focusPath();
		}

		bar(m, i) {
			const wrap = el("div", "hud-mwrap");
			const b = el("button", "hud-mbtn");
			b.type = "button";
			b.setAttribute("role", "menuitem");
			b.setAttribute("aria-haspopup", "menu");
			b.setAttribute("aria-expanded", String(this.open === i));
			b.tabIndex = -1;
			b.append(el("u", "", m.label[0]), m.label.slice(1));
			b.addEventListener("click", () => (this.open === i ? this.close(true) : this.openMenu(i, false)));
			b.addEventListener("pointerenter", () => { if (this.open >= 0 && this.open !== i) this.openMenu(i, false); });
			wrap.append(b);
			if (this.open === i) {
				b.classList.add("open");
				wrap.append(this.list(m.items, m.label, [], this.sub));
			}
			return wrap;
		}

		// list is a drop-down: its items, a check, the key at the right.
		list(items, label, at, subOpen) {
			const ul = el("div", "hud-mlist");
			ul.setAttribute("role", "menu");
			ul.setAttribute("aria-label", label);
			items.forEach((it, j) => {
				if (it.sep) {
					const s = el("div", "hud-msep");
					s.setAttribute("role", "separator");
					ul.append(s);
					return;
				}
				const b = el("button", "hud-mitem");
				b.type = "button";
				b.tabIndex = -1;
				b.dataset.path = [...at, j].join(",");
				b.setAttribute("role", it.checked !== undefined ? "menuitemradio" : "menuitem");
				if (it.checked !== undefined) b.setAttribute("aria-checked", String(it.checked));
				// An action that can't run now can still be starred: not
				// disabled, which would swallow its star's click.
				if (it.star) b.setAttribute("aria-disabled", String(!!it.disabled));
				else b.disabled = !!it.disabled;
				if (it.title) b.title = it.title;
				window.TwTip.attach(b, it.more);
				const check = el("span", "hud-mcheck", it.checked ? "•" : "");
				if (it.star) {
					check.className = "hud-mcheck hud-mstar" + (it.star.on ? " on" : "");
					check.textContent = it.star.on ? "\u2605" : "\u2606";
					check.title = it.star.label + " (*)";
					check.addEventListener("click", (e) => { e.stopPropagation(); it.star.toggle(); });
				}
				b.append(check, el("span", "hud-mlabel", it.label),
					el("span", "hud-mkeys", it.keys || ""), el("span", "hud-marrow", it.sub ? "▶" : ""));
				if (it.sub) {
					b.setAttribute("aria-haspopup", "menu");
					b.setAttribute("aria-expanded", String(subOpen === j));
				}
				b.addEventListener("click", () => this.pick([...at, j]));
				b.addEventListener("pointerenter", () => {
					if (it.disabled) return;
					const path = [...at, j], sub = at.length ? this.sub : (it.sub ? j : -1);
					// Only a change redraws: a redraw puts a new node under
					// the pointer, which enters it again, and a redraw on
					// every enter loops, replacing the item between press
					// and release so its click never lands.
					if (sub === this.sub && String(path) === String(this.path)) return;
					this.path = path;
					this.sub = sub;
					this.rerender();
				});
				if (!it.sub) { ul.append(b); return; }
				// A submenu opens beside its item: both in one box.
				const w = el("div", "hud-msubwrap");
				w.append(b);
				if (subOpen === j) w.append(this.list(it.sub, it.label, [j], -1));
				ul.append(w);
			});
			if (at.length) ul.classList.add("hud-msub");
			if (items.some((it) => it.star)) ul.classList.add("hud-mactions");
			return ul;
		}

		rerender() { this.sig = ""; this.render(this.view); this.focusPath(); }

		// activate puts focus on the bar, the first menu marked, closed.
		// activate opens the first menu, its first item focused: a bar
		// merely focused showed too little (players took it for nothing).
		activate() {
			this.render(this.view);
			this.openMenu(0, true);
		}

		openMenu(i, keyboard) {
			this.open = i;
			this.barAt = i;
			const items = this.data[i].items;
			const first = items.findIndex((it) => !it.sep && !it.disabled);
			this.sub = -1;
			this.path = keyboard && first >= 0 ? [first] : [];
			this.rerender();
			if (!keyboard || first < 0) this.node.querySelectorAll(".hud-mbtn")[i].focus();
		}

		// close shuts the open menu; back puts focus in the terminal.
		close(back) {
			const was = this.open, had = this.node.contains(document.activeElement);
			this.open = -1;
			this.sub = -1;
			this.path = [];
			this.sig = "";
			if (this.view !== undefined) this.render(this.view);
			if (back && (was >= 0 || had)) this.h.focusTerm();
		}

		itemAt(path) {
			const m = this.data[this.open];
			let it = m && m.items[path[0]];
			if (it && path.length > 1) it = it.sub && it.sub[path[1]];
			return it;
		}

		focusPath() {
			if (this.open < 0) {
				const b = this.node.querySelectorAll(".hud-mbtn")[this.barAt || 0];
				if (b && this.node.contains(document.activeElement)) b.focus();
				return;
			}
			const b = this.path.length && this.node.querySelector('.hud-mitem[data-path="' + this.path.join(",") + '"]');
			(b || this.node.querySelectorAll(".hud-mbtn")[this.open]).focus();
		}

		pick(path) {
			const it = this.itemAt(path);
			if (!it || it.disabled) return;
			if (it.sub) { this.sub = path[0]; this.path = [path[0], 0]; this.rerender(); return; }
			this.close(true);
			it.run();
		}

		// step moves the focus among a list's live items, round.
		step(items, j, d) {
			for (let n = 0; n < items.length; n++) {
				j = (j + d + items.length) % items.length;
				if (!items[j].sep && !items[j].disabled) return j;
			}
			return -1;
		}

		onKey(e) {
			if (e.altKey || e.ctrlKey || e.metaKey) return;
			const k = e.key, n = MENUS.length;
			const stop = () => { e.preventDefault(); e.stopPropagation(); };
			if (this.open < 0) {
				const i = this.barAt || 0;
				const letter = MENUS.findIndex(([, l]) => l[0].toLowerCase() === k.toLowerCase());
				if (k === "ArrowRight" || k === "ArrowLeft") { stop(); this.barAt = (i + (k === "ArrowRight" ? 1 : n - 1)) % n; this.focusPath(); }
				else if (k === "Enter" || k === " " || k === "ArrowDown") { stop(); this.openMenu(i, true); }
				else if (letter >= 0) { stop(); this.openMenu(letter, true); }
				else if (k === "Escape" || k === "Tab") { stop(); this.close(true); }
				return;
			}
			const items = this.data[this.open].items;
			const inSub = this.path.length > 1;
			const list = inSub ? items[this.path[0]].sub : items;
			const j = this.path.length ? this.path[this.path.length - 1] : -1;
			const at = (x) => (inSub ? [this.path[0], x] : [x]);
			if (k === "ArrowDown" || k === "ArrowUp") {
				stop();
				const to = this.step(list, j < 0 ? (k === "ArrowDown" ? -1 : 0) : j, k === "ArrowDown" ? 1 : -1);
				if (to >= 0) { this.path = at(to); if (!inSub) this.sub = -1; this.rerender(); }
			} else if (k === "ArrowRight") {
				stop();
				if (!inSub && j >= 0 && items[j].sub) { this.sub = j; this.path = [j, 0]; this.rerender(); }
				else this.openMenu((this.open + 1) % n, true);
			} else if (k === "ArrowLeft") {
				stop();
				if (inSub) { this.path = [this.path[0]]; this.sub = -1; this.rerender(); }
				else this.openMenu((this.open + n - 1) % n, true);
			} else if (k === "Enter" || k === " ") {
				stop();
				if (j >= 0) this.pick(this.path);
			} else if (k === "Escape") {
				stop();
				if (inSub) { this.path = [this.path[0]]; this.sub = -1; this.rerender(); }
				else { const i = this.open; this.close(false); this.barAt = i; this.node.querySelectorAll(".hud-mbtn")[i].focus(); }
			} else if (k === "Tab") {
				stop();
				this.close(true);
			} else if (k === "*") {
				stop();
				const it = j >= 0 && list[j];
				if (it && it.star) it.star.toggle();
			} else if (/^[a-z0-9]$/i.test(k)) {
				// An item's own key picks it, as a menu's mnemonic.
				const to = list.findIndex((it) => !it.sep && !it.disabled && String(it.mn || it.label[0]).toLowerCase() === k.toLowerCase());
				if (to >= 0) { stop(); this.pick(at(to)); }
			}
		}

		// showKeys lists every key: the items' (generated from the View)
		// and the page's own.
		showKeys() {
			const v = this.view;
			const dl = el("dl", "hud-dkeys");
			const row = (k, d) => dl.append(el("dt", "", k), el("dd", "", d));
			row("F10 or Alt", "the menu bar");
			row("Esc", "stop an errand, close a question or menu");
			row("Shift+PgUp/PgDn", "read back through the game's screen");
			row("* in a menu", "star or unstar an action: starred ones show on the bar");
			for (const s of sectionsOf(v)) {
				for (const it of s.items || []) if (it.key) row("Alt+" + it.key, it.label + (menuOf(s) ? "" : " (" + s.title + ")"));
			}
			this.showDialog("Keys", dl);
		}

		showAbout() {
			const p = el("div", "hud-dabout");
			p.append(el("p", "hud-dbig", "Kelvin Helper"),
				el("p", "", "TW Kelvin's built-in helper for TradeWars 2002: it reads only what the game shows you, and plays the moves you ask for."),
				el("p", "", "Alt+key runs an item; F10 or Alt opens this menu bar."));
			this.showDialog("About", p);
		}

		showDialog(title, body) {
			const ok = el("button", "hud-btn hud-default", "OK");
			ok.type = "button";
			ok.addEventListener("click", () => this.closeDialog());
			const head = el("div", "hud-dtitle", title);
			head.id = "hud-dialog-title";
			this.dialog.setAttribute("aria-labelledby", head.id);
			const foot = el("div", "hud-dfoot");
			foot.append(ok);
			this.dialog.replaceChildren(head, el("div", "hud-dbody"), foot);
			this.dialog.querySelector(".hud-dbody").append(body);
			this.dialog.hidden = false;
			ok.focus();
		}
		closeDialog(back = true) {
			if (this.dialog.hidden) return;
			this.dialog.hidden = true;
			this.dialog.replaceChildren();
			if (back) this.h.focusTerm();
		}
	}

	window.TwHudMenu = HudMenu;
})();
