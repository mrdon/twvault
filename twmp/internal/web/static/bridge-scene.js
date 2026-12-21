// Bridge's viewscreen scenes (docs/bridge.md, "Scenes" and "Scene
// interfaces"): View.scene, a document of the world that matters and
// the plan's beats, played as an animation of the plan before the
// player says "engage", then followed live as the real ship flies it.
//
//   preview  renderAt(t) on a loop, with a hold at the end: the route
//            draws, the ship flies sector to sector, each beat leaves
//            its mark; onStep tells the comm panel which plan step is
//            playing, so the words light in step with the picture
//   live     the plan drawn at rest, and the ship where View.sector
//            says, flying the warp from the last sector to the new one;
//            beats reached are done; a run off the predicted path just
//            draws the new warp
//
// The pieces: bridge-scene-layout.js (where sectors go),
// bridge-scene-time.js (the timeline; every answer a pure function of
// t), bridge-scene-draw.js and bridge-scene-marks.js (the SVG).
// Reduced motion: the preview shows its end state, and the live ship
// jumps instead of flying.
(function () {
	"use strict";
	const NS = "http://www.w3.org/2000/svg";
	const Lay = () => window.TwBridgeSceneLayout;
	const T = () => window.TwBridgeSceneTime;
	const reduced = matchMedia("(prefers-reduced-motion: reduce)");
	const FLY_MS = 900; // a live jump, about a real warp's pace on screen

	class Scene {
		// opts: {onStep(live, done)}: live is the step playing (-1 for
		// none), done a boolean a step; called when either changes.
		constructor(opts) {
			this.opts = opts || {};
			this.node = document.createElement("div");
			this.node.className = "bsc";
			this.svg = document.createElementNS(NS, "svg");
			this.svg.setAttribute("class", "bsc-svg");
			this.svg.setAttribute("role", "img");
			this.node.append(this.svg);
			this.draw = new window.TwBridgeSceneDraw(this.svg);
			this.W = 0; this.H = 0;
			this.ro = new ResizeObserver(() => this.measure());
			this.ro.observe(this.node);
			this.raf = 0;
		}

		// show puts a document on screen in a mode (preview or live);
		// view is the latest View (live follows view.sector). Cheap to
		// call on every View: only a new document rebuilds.
		show(doc, mode, view) {
			if (!doc) return;
			const key = doc.id || JSON.stringify(doc);
			if (key !== this.key) this.load(doc, key);
			if (mode !== this.mode) {
				this.mode = mode;
				this.t0 = performance.now();
				if (mode === "live") this.startLive(view);
				this.stepKey = "";
			}
			if (mode === "live") this.follow(view);
			this.svg.setAttribute("aria-label", (doc.title || "Plan") + (mode === "live" ? ", under way" : ", preview"));
			this.kick();
		}

		load(doc, key) {
			this.key = key;
			this.doc = doc;
			this.lay = Lay().layout(doc);
			this.tl = T().compile(doc, this.lay);
			this.draw.build(doc, this.lay, this.tl);
			this.placed = "";
			this.t0 = performance.now();
			this.stepKey = "";
			this.mode = "";
		}

		// rebuild redraws after the live run added a sector or warp.
		rebuild() {
			this.tl = T().compile(this.doc, this.lay);
			this.draw.build(this.doc, this.lay, this.tl);
			this.placed = "";
		}

		hide() {
			cancelAnimationFrame(this.raf);
			this.raf = 0;
			this.mode = "";
		}

		measure() {
			const r = this.node.getBoundingClientRect();
			const W = Math.round(r.width), H = Math.round(r.height);
			if (W === this.W && H === this.H) return;
			this.W = W; this.H = H;
			this.svg.setAttribute("viewBox", "0 0 " + W + " " + H);
			this.placed = "";
			this.kick();
		}

		// kick starts the frame loop if it isn't running; it stops
		// itself when the scene leaves the page.
		kick() {
			if (this.raf || !this.doc) return;
			const tick = (now) => {
				this.raf = 0;
				if (!this.node.isConnected || !this.mode) return;
				this.frame(now);
				if (!reduced.matches) this.raf = requestAnimationFrame(tick);
			};
			this.raf = requestAnimationFrame(tick);
		}

		frame(now) {
			if (this.W < 40 || this.H < 40) return;
			if (this.mode === "live") { this.renderLive(now); return; }
			const d = this.tl.duration;
			this.renderAt(reduced.matches ? this.tl.rest : ((now - this.t0) / 1000) % d);
		}

		// ensurePlaced lays the labels out for the current size.
		ensurePlaced() {
			const k = this.W + "x" + this.H;
			if (this.placed === k) return;
			this.draw.place(this.W, this.H);
			this.placed = k;
		}

		// renderAt draws the preview at t seconds: a pure function of t.
		renderAt(t) {
			this.ensurePlaced();
			const tl = this.tl, lay = this.lay, tm = T();
			const ship = tm.shipAt(tl, lay, t);
			const cam = tm.camAt(tl, lay, t, this.W, this.H);
			const end = tl.blocks[tl.blocks.length - 1];
			const endK = end.kind === "end" ? tm.seg(t, end.t0 + 0.3, end.t0 + 0.9) : tm.seg(t, tl.rest, tl.rest + 0.5);
			const visited = ship.trail.flat().map((p) => this.sectorAt(p)).filter(Boolean);
			const blk = tl.blocks[tm.blockAt(tl, t)], bt = (blk && blk.beat) || {};
			// Past the explored map the preview says it is acting the search out.
			const tag = t < 1.2 ? "PLOTTING" : t >= tl.rest ? "AWAITING ORDERS" : !bt.guess ? "PLAN PREVIEW" :
				bt.t === "trade" || bt.t === "find" || bt.t === "loop" ? "ILLUSTRATIVE" : "SEARCHING \u00B7 ILLUSTRATIVE";
			this.draw.frame({ t, cam, ship, W: this.W, H: this.H, planFrac: tm.ease(tm.seg(t, 0.4, 1.7)), visited, block: tl.blocks[tm.blockAt(tl, t)],
				turns: tm.turnsAt(tl, t), total: tl.turns, tag, endK, live: false });
			const s = tm.stepsAt(this.doc, tl, t);
			this.emitSteps(s.live, s.done);
		}

		// sectorAt is the sector whose place p is, if any.
		sectorAt(p) {
			for (const [s, q] of this.lay.pos) if (q === p || (Math.abs(q[0] - p[0]) < 0.01 && Math.abs(q[1] - p[1]) < 0.01)) return s;
			return 0;
		}

		emitSteps(live, done) {
			const k = live + ":" + done.join(",");
			if (k === this.stepKey) return;
			this.stepKey = k;
			if (this.opts.onStep) this.opts.onStep(live, done);
		}

		// --- Live: follow the real ship. ---------------------------------

		startLive(view) {
			const s = this.sectorOf(view) || this.lay.here;
			// Engaged somewhere the plan didn't start: put it on the map.
			if (!this.lay.pos.has(s)) { Lay().addNode(this.lay, this.lay.here, s); this.rebuild(); }
			this.live = { at: s, from: s, since: 0, path: [s], next: 0, done: new Set(), cam: null };
		}

		sectorOf(v) { return v ? Number((v.ship && v.ship.sector) || v.sector) || 0 : 0; }

		// follow takes a View: a new sector is a jump from the last one.
		follow(view) {
			const L = this.live, s = this.sectorOf(view);
			if (!L || !s || s === L.at) return;
			let grew = false;
			if (!this.lay.pos.has(s)) { Lay().addNode(this.lay, L.at, s); grew = true; }
			else if (!this.lay.edges.some(([a, b]) => (a === L.at && b === s) || (a === s && b === L.at))) {
				this.lay.edges.push([L.at, s]);
				grew = true;
			}
			if (grew) this.rebuild();
			L.from = L.at; L.at = s; L.since = performance.now();
			L.path.push(s);
			this.reach(s);
		}

		// reach marks the beats done up to the first one at sector s, from
		// where the run had got to; a loop's later rounds find their
		// beats inside the loop again.
		reach(s) {
			const L = this.live, beats = this.doc.beats || [];
			const at = (b) => (b.t === "move" ? (b.path || [])[(b.path || []).length - 1] : b.at);
			let j = -1;
			for (let i = L.next; i < beats.length; i++) if (at(beats[i]) === s) { j = i; break; }
			if (j < 0) {
				const lp = beats.find((b) => b.t === "loop");
				if (lp) for (let i = lp.from | 0; i <= (lp.to | 0); i++) if (beats[i] && at(beats[i]) === s) { j = i; break; }
			}
			if (j < 0) return;
			for (let i = Math.min(L.next, j); i <= j; i++) L.done.add(i);
			L.next = j + 1;
		}

		renderLive(now) {
			this.ensurePlaced();
			const L = this.live, tm = T(), lay = this.lay;
			const P = (s) => lay.pos.get(s);
			const k = reduced.matches ? 1 : tm.ease(tm.clamp((now - L.since) / FLY_MS));
			const a = P(L.from), b = P(L.at);
			const pt = [tm.lerp(a[0], b[0], k), tm.lerp(a[1], b[1], k)];
			const ang = L.from === L.at ? -20 : (Math.atan2(b[1] - a[1], b[0] - a[0]) * 180) / Math.PI;
			const trail = [L.path.slice(0, -1).map(P).concat([pt])];
			const ship = { pt, ang, moving: k < 1 ? Math.sin(Math.PI * k) : 0, sector: L.at, hop: 0, hops: 0, flying: false, trail };
			// The camera keeps the ship and the next sector or two in frame,
			// easing toward that rather than cutting.
			// Live is watched for a long while, beside the terminal, where
			// the screen is small: the whole route and wherever the run has
			// been, framed as the labels were laid out, eased as it grows.
			const pts = [...lay.route, ...L.path].filter((x) => lay.pos.has(x)).map(P).concat([pt]);
			const want = tm.fit(lay, pts, this.W, this.H, tm.fit(lay, null, this.W, this.H, null), 1.3);
			L.cam = L.cam && !reduced.matches ? tm.mixCam(L.cam, want, 0.08) : want;
			// Past the timeline's end: every reason shown, every action done;
			// the clock still runs for the stars and the hazards' pulse.
			const t = this.tl.rest + (now - this.t0) / 1000;
			this.draw.frame({ t, cam: L.cam, ship, W: this.W, H: this.H, planFrac: 1, visited: L.path,
				turns: 0, total: 0, tag: "UNDER WAY", endK: 0, live: true });
			const steps = this.doc.steps || [];
			const done = steps.map((st) => (st.beats || []).length > 0 && st.beats.every((i) => L.done.has(i)));
			this.emitSteps(done.indexOf(false), done);
		}

	}

	window.TwBridgeScene = Scene;
})();
