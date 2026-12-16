// The sector map at the top of the HUD's helper pane: the ship's
// sector as a dot, its warps on the inner ring and the sectors past
// them on the outer one (View.nearby, assist/nearby.go: only what the
// player was shown). Each warp's slice of the circle is as wide as
// what lies past it, so a busy warp gets room.
//
// Symbols, not words, on the map; the words are on hover and keyboard
// focus (tip.js) and in each label's aria-label, so it needs no key.
// Shape carries the meaning, colour only adds to it, and density is
// the weight of the number.
(function () {
	"use strict";
	const NS = "http://www.w3.org/2000/svg";
	const sv = (tag, attrs, text) => {
		const e = document.createElementNS(NS, tag);
		for (const k in attrs) if (attrs[k] !== undefined && attrs[k] !== "") e.setAttribute(k, attrs[k]);
		if (text !== undefined) e.textContent = text;
		return e;
	};
	// Past this many outer sectors the labels are numbers alone (and
	// staggered), so six warps of six stay legible at the pane's 280px.
	const CROWDED = 20;

	// The flags a label carries after its number, in order.
	const FLAGS = [
		["◒", "g-planet", (x) => x.planets > 0],
		["▲", "g-ftr", (x) => !!x.fighters],
		["✕", "g-hit", (x) => !!x.hit || !!x.mines],
		["●", "g-ship", (x) => x.traders && x.traders.length > 0],
		["◇", "g-fed", (x) => x.fed],
		["★", "g-dock", (x) => x.dock],
		["▪", "g-end", (x) => x.dead_end],
		["→", "g-ow", (x) => x.one_way],
	];
	// NOTE marks a sector the player wrote a note on (Note sector): shown
	// even where a crowded map leaves the other marks to the tooltip.
	const NOTE = "✎";

	const HIT = { mine_hit: "Hit here: mines", attacked: "Hit here: figs", quasar_blast: "Hit here: quasar",
		"ship destroyed": "Died here", "avoided by the game": "Game avoids it" };
	// hit "noted avoid" is the player's own "avoid" note: its Note line says so.

	// lines is what the player knows of a sector, a fact a line, terse:
	// the tooltip (the number is what the pointer is on, so not again).
	function lines(x) {
		const out = [];
		if (!x.explored) out.push("Unexplored");
		if (x.note) out.push("Note: " + x.note);
		const p = x.port;
		if (p && p.class !== 9) out.push("Port: " + (p.trade || "class " + p.class));
		if (x.fighters) out.push("Figs: " + x.fighters.count + (x.fighters.owner ? " (" + x.fighters.owner + ")" : ""));
		if (x.mines) out.push("Mines: " + x.mines.count + (x.mines.owner ? " (" + x.mines.owner + ")" : ""));
		if (x.planets) {
			const own = x.own ? (x.own === x.planets ? "yours" : x.own + " yours") : "";
			out.push(x.planets === 1 ? "Planet: " + (own || "yes") : "Planets: " + x.planets + (own ? " (" + own + ")" : ""));
		}
		if (x.traders && x.traders.length) out.push("Traders: " + x.traders.join(", "));
		if (x.hit && x.hit !== "noted avoid") out.push(HIT[x.hit] || "Hit here");
		if (x.fed) out.push("FedSpace");
		if (x.dock) out.push("StarDock");
		if (x.dead_end) out.push("Dead end");
		if (x.one_way) out.push("One-way");
		const d = x.density;
		if (d) out.push("Density: " + (d.guess ? "~" : "") + d.d + (d.days ? " (" + d.days + "d)" : ""));
		return out;
	}

	// Four weights: 0, 1-99, 100-499, 500+; no reading the plain one.
	const step = (d) => (!d ? 1 : d.d >= 500 ? 3 : d.d >= 100 ? 2 : d.d > 0 ? 1 : 0);

	// label is a sector's number and marks, over a halo of the ground's
	// colour so lines stop short of the text without a box.
	function label(x, px, py, anchor, kind, terse) {
		const ls = lines(x);
		const name = "Sector " + x.s + (kind === "here" ? " (here)" : "");
		const g = sv("g", { class: "smap-lab " + kind + (x.explored ? "" : " unx") + (x.port ? " port" : ""),
			tabindex: "-1", role: "img", "aria-label": [name, ...ls].join(", "), "data-s": x.s });
		const t = sv("text", { x: px, y: py, "text-anchor": anchor, class: "smap-num w" + step(x.density) });
		t.append(sv("tspan", {}, String(x.s)));
		const p = x.port;
		if (kind === "warp" && p && p.trade) t.append(sv("tspan", { class: "smap-cls" }, " " + p.trade));
		else if (p && !x.dock) t.append(sv("tspan", { class: "smap-gl g-port" }, "◆"));
		if (!terse) for (const [glyph, cls, on] of FLAGS) if (on(x)) t.append(sv("tspan", { class: "smap-gl " + cls }, glyph));
		if (x.note) t.append(sv("tspan", { class: "smap-gl g-note" }, NOTE));
		const halo = t.cloneNode(true);
		halo.classList.add("smap-halo");
		halo.setAttribute("aria-hidden", "true");
		g.append(halo, t);
		window.TwTip.attach(g, ls.length ? ls.join("\n") : name);
		return g;
	}

	// Labels' boxes are estimated, the map being drawn off the page where
	// nothing can be measured: a digit about .6em wide, letters and
	// symbols smaller.
	function width(x, kind, terse) {
		let n = String(x.s).length;
		if (kind === "warp" && x.port && x.port.trade) n += 2.6;
		else if (x.port && !x.dock) n += 0.6;
		if (!terse) n += FLAGS.filter((f) => f[2](x)).length * 0.6;
		if (x.note) n += 0.6;
		return n * 0.62;
	}

	// place finds a label a spot clear of those already placed, stepping
	// out and in along its ray in turn (at(f): the spot f times as far
	// out); it keeps the first spot when none is clear inside the map.
	function place(taken, at, em, fs, W, H) {
		let first = null;
		for (const f of [1, 1.07, 0.93, 1.14, 0.86, 1.21, 0.8, 0.74]) {
			const p = at(f);
			const w = em * fs;
			const x0 = p.anchor === "middle" ? p.x - w / 2 : p.anchor === "end" ? p.x - w : p.x;
			const b = { x0: x0 - 1, x1: x0 + w + 1, y0: p.y - fs * 0.85 - 1, y1: p.y + fs * 0.2 };
			if (!first) first = [p, b];
			const inside = b.x0 >= 0 && b.x1 <= W && b.y0 >= 0 && b.y1 <= H;
			if (inside && !taken.some((t) => b.x0 < t.x1 && t.x0 < b.x1 && b.y0 < t.y1 && t.y0 < b.y1)) {
				taken.push(b);
				return p;
			}
		}
		taken.push(first[1]);
		return first[0];
	}

	// draw is the map's SVG for a View's nearby.
	function draw(nb) {
		const W = 244, H = 316, cx = W / 2, cy = H / 2;
		const svg = sv("svg", { viewBox: `0 0 ${W} ${H}`, class: "smap-svg", role: "group", "aria-label": "Sectors near " + nb.sector });
		const gl = sv("g", {}), dots = sv("g", {}), inner = sv("g", {}), outer = sv("g", {});
		const outerCount = nb.warps.reduce((n, w) => n + w.next.length, 0);
		const crowded = outerCount > CROWDED;
		if (crowded) svg.classList.add("crowded");
		const r1 = [48, 64], r2 = [82, 112], rl = [89, 124];
		const fsWarp = 17, fsFar = crowded ? 14 : 15; // the widest skin's (bbs: VGA), near enough
		const share = nb.warps.map((w) => w.next.length + 1.5);
		const total = share.reduce((p, q) => p + q, 0) || 1;
		const taken = [{ x0: cx - 6, x1: cx + 6, y0: cy - 6, y1: cy + 6 }];
		// The warps first, each in the middle of its slice; then the
		// sectors past them, spread over the slice.
		let at = -Math.PI / 2 - (Math.PI * (share[0] || 0)) / total;
		const warps = nb.warps.map((w, i) => {
			const span = (2 * Math.PI * share[i]) / total;
			const a = at + span / 2;
			at += span;
			const c = Math.cos(a), s = Math.sin(a);
			const p = place(taken, (f) => ({ x: cx + r1[0] * f * c, y: cy + r1[1] * f * s + 6, anchor: "middle" }),
				width(w, "warp", false), fsWarp, W, H);
			return { w, a, span, x: p.x, y: p.y - 6, p };
		});
		const order = []; // focus order: each warp, then what is past it
		for (const { w, a, span, x, y, p } of warps) {
			gl.append(sv("line", { x1: cx, y1: cy, x2: x, y2: y, class: "smap-line warp" + (w.one_way ? " ow" : "") }));
			const wl = label(w, p.x, p.y, "middle", "warp", false);
			inner.append(wl);
			order.push(wl);
			const wedge = span * 0.9;
			w.next.forEach((k, j) => {
				const b = a - wedge / 2 + (wedge * (j + 0.5)) / w.next.length;
				const c = Math.cos(b), s = Math.sin(b);
				const px = cx + r2[0] * c, py = cy + r2[1] * s;
				gl.append(sv("line", { x1: x, y1: y, x2: px, y2: py, class: "smap-line" + (k.one_way ? " ow" : "") }));
				dots.append(sv("circle", { cx: px, cy: py, r: 1.8, class: "smap-dot" + (k.explored ? " seen" : "") }));
				const anchor = Math.abs(c) < 0.35 ? "middle" : c > 0 ? "start" : "end";
				const q = place(taken, (f) => ({ x: cx + rl[0] * f * c, y: cy + rl[1] * f * s + 5, anchor }),
					width(k, "far", crowded), fsFar, W, H);
				const ol = label(k, q.x, q.y, anchor, "far", crowded);
				outer.append(ol);
				order.push(ol);
			});
		}
		// The ship's sector: a dot, with what is known of it on hover.
		const here = sv("g", { class: "smap-lab here", tabindex: "-1", role: "img", "data-s": nb.sector,
			"aria-label": ["Sector " + nb.sector + " (here)", ...lines(nb.here)].join(", ") });
		here.append(sv("circle", { cx, cy, r: 8, class: "smap-hit" }), sv("circle", { cx, cy, r: 4, class: "smap-here" }));
		window.TwTip.attach(here, ["Here: " + nb.sector, ...lines(nb.here)].join("\n"));
		order.unshift(here);
		svg.append(gl, dots, inner, outer, here);
		rove(svg, order);
		return svg;
	}

	// rove makes the labels one tab stop: Tab reaches the map once, the
	// arrows (and Home, End) go from label to label.
	function rove(svg, order) {
		if (!order.length) return;
		order[0].setAttribute("tabindex", "0");
		svg.addEventListener("keydown", (e) => {
			const i = order.indexOf(e.target);
			if (i < 0) return;
			const to = { ArrowRight: i + 1, ArrowDown: i + 1, ArrowLeft: i - 1, ArrowUp: i - 1, Home: 0, End: order.length - 1 }[e.key];
			if (to === undefined) return;
			e.preventDefault();
			e.stopPropagation();
			const next = order[(to + order.length) % order.length];
			e.target.setAttribute("tabindex", "-1");
			next.setAttribute("tabindex", "0");
			next.focus();
		});
	}

	// SectorMap keeps one map element across renders, drawn again only
	// when the neighbourhood changes, so a focused label keeps focus.
	class SectorMap {
		constructor() {
			this.box = document.createElement("div");
			this.box.className = "smap";
			this.key = "";
		}

		// render is the map's element for a View, or null without one.
		render(v) {
			const nb = v && !v.offline ? v.nearby : null;
			if (!nb || !Array.isArray(nb.warps)) return null;
			const key = JSON.stringify(nb);
			if (key !== this.key) {
				const had = this.box.contains(document.activeElement) ? document.activeElement.dataset.s : "";
				this.key = key;
				this.box.replaceChildren(draw(nb));
				// The centre has no label, so its note is a line under the map.
				if (nb.here && nb.here.note) {
					const n = document.createElement("div");
					n.className = "smap-note";
					n.textContent = NOTE + " " + nb.here.note;
					n.tabIndex = 0;
					n.setAttribute("aria-label", "Your note on " + nb.sector + ": " + nb.here.note);
					window.TwTip.attach(n, nb.here.note);
					this.box.append(n);
				}
				const back = had && this.box.querySelector(`[data-s="${had}"]`);
				if (back) {
					for (const n of this.box.querySelectorAll("[tabindex='0']")) n.setAttribute("tabindex", "-1");
					back.setAttribute("tabindex", "0");
					back.focus();
				}
			}
			return this.box;
		}
	}

	// focused: a function that gives focus back to the label that has
	// it now, for after the pane is drawn again (moving the map out and
	// back in drops it).
	SectorMap.prototype.focused = function () {
		const a = this.box.contains(document.activeElement) ? document.activeElement : null;
		return () => { if (a && a.isConnected && document.activeElement !== a) a.focus(); };
	};

	SectorMap.lines = lines;
	window.TwSectorMap = SectorMap;
})();
