// A scene's timeline (bridge-scene.js plays it): the document's beats
// turned into blocks with start and end times, and the questions the
// renderer asks of a moment: where is the ship, how many turns are
// spent, which block is playing, where is the camera. Every answer is
// a pure function of t, so a scene can be scrubbed, looped and
// captured frame by frame, and the step list can't drift from the
// picture.
(function () {
	"use strict";

	const clamp = (x, a = 0, b = 1) => Math.max(a, Math.min(b, x));
	const ease = (x) => (x < 0.5 ? 4 * x * x * x : 1 - Math.pow(-2 * x + 2, 3) / 2);
	const lerp = (a, b, k) => a + (b - a) * k;
	const seg = (t, a, b) => (b <= a ? (t >= b ? 1 : 0) : clamp((t - a) / (b - a)));

	// Seconds each block takes: calm, never rushed, and a long route
	// flown faster a hop so the whole scene stays under half a minute.
	const INTRO = 1.8, HOLD = 1.8, FLY = 4.8;
	const LEN = { avoid: 2.6, trade: 2.2, buy: 2.2, scan: 1.9, explore: 2.4, risk: 2.0, act: 1.8, loop: 2.6, end: 2.6 };
	// Past the explored map (a beat's "guess") the search plays brisker:
	// a dozen placeholder hops still read as searching, not as a slog.
	const GUESS = { scan: 0.8, explore: 0.9, trade: 1.6, find: 2.6 };
	const CAM = 0.9; // seconds the camera takes to reframe

	// compile turns the beats into blocks: {kind, i, beat, t0, t1,
	// at (the ship's sector when it starts), to (when it ends), turns0,
	// turns1}. lay is the layout (bridge-scene-layout.js).
	function compile(doc, lay) {
		const beats = doc.beats || [];
		const blocks = [{ kind: "intro", i: -1, t0: 0, t1: INTRO, at: lay.here, to: lay.here, turns0: 0, turns1: 0 }];
		let t = INTRO, cur = lay.here, turns = 0;
		const moveTurns = (b) => Number(b.turns) || Math.max(0, (b.path || []).length - 1);
		beats.forEach((b, i) => {
			const blk = { kind: b.t, i, beat: b, t0: t, at: cur, turns0: turns };
			if (b.t === "move") {
				const path = (b.path || []).filter((s) => lay.pos.has(s));
				if (path.length && path[0] !== cur && lay.pos.has(cur)) path.unshift(cur);
				const hops = Math.max(0, path.length - 1);
				blk.path = path;
				blk.per = hops ? clamp(FLY / hops, 0.5, b.guess ? 0.6 : 1.0) : 0;
				t += 0.25 + hops * blk.per;
				cur = path.length ? path[path.length - 1] : cur;
				turns += moveTurns(b);
			} else if (b.t === "loop") {
				const from = Math.max(0, b.from | 0), to = Math.min(i - 1, b.to | 0);
				let span = 0;
				for (let k = from; k <= to; k++) if (beats[k] && beats[k].t === "move") span += moveTurns(beats[k]);
				const start = blocks.find((x) => x.i === from);
				blk.home = start ? start.at : cur;
				blk.times = Math.max(1, b.times | 0);
				blk.span = blocks.filter((x) => x.i >= from && x.i <= to).flatMap((x) => x.path || [x.at, x.beat && x.beat.at]).filter((s) => lay.pos.has(s));
				t += LEN.loop;
				turns += span * (blk.times - 1);
			} else {
				t += (b.guess && GUESS[b.t]) || LEN[b.t] || 1.6;
				if (b.t === "end" && Number(b.turns) > 0) turns = Number(b.turns);
			}
			blk.t1 = t;
			blk.to = cur;
			blk.turns1 = turns;
			blocks.push(blk);
		});
		return { blocks, rest: t, duration: t + HOLD, turns };
	}

	// blockAt is the block playing at t (the last one in the hold).
	function blockAt(tl, t) {
		const bs = tl.blocks;
		for (let i = 0; i < bs.length; i++) if (t < bs[i].t1) return i;
		return bs.length - 1;
	}

	const heading = (a, b) => (Math.atan2(b[1] - a[1], b[0] - a[0]) * 180) / Math.PI;

	// shipAt is the ship at t: {pt, ang, moving (0..1, for the star
	// streaks), sector, hop, hops, trail (the world points flown so
	// far, a list of polylines)}.
	function shipAt(tl, lay, t) {
		const P = (s) => lay.pos.get(s);
		let ang = -20, pt = P(lay.here), sector = lay.here, moving = 0, hop = 0, hops = 0, flying = false;
		const trail = [];
		for (const b of tl.blocks) {
			if (b.kind !== "move" || !b.path || b.path.length < 2) {
				if (t < b.t0) break;
				continue;
			}
			if (t < b.t0) break;
			const n = b.path.length - 1, k = clamp((t - b.t0 - 0.25) / b.per, 0, n);
			const i = Math.min(n - 1, Math.floor(k)), f = ease(k - i);
			const a = P(b.path[i]), c = P(b.path[i + 1]);
			const line = b.path.slice(0, i + 1).map(P);
			line.guess = !!(b.beat && b.beat.guess);
			if (k >= n) { line.push(c); pt = c; sector = b.path[n]; ang = heading(a, c); }
			else {
				pt = [lerp(a[0], c[0], f), lerp(a[1], c[1], f)];
				line.push(pt);
				ang = heading(a, c);
				moving = Math.sin(Math.PI * (k - i));
				sector = f > 0.5 ? b.path[i + 1] : b.path[i];
				hop = i + 1; hops = n; flying = t < b.t1 && k < n;
			}
			trail.push(line);
		}
		return { pt, ang, moving, sector, hop, hops, flying, trail };
	}

	// turnsAt counts up as the ship flies (and jumps by the loop's
	// rounds, and to the end's own total), never down.
	function turnsAt(tl, t) {
		const b = tl.blocks[blockAt(tl, t)];
		const k = b.kind === "move" ? seg(t, b.t0 + 0.25, b.t1) : b.kind === "loop" ? ease(seg(t, b.t0 + 0.6, b.t1 - 0.4)) : seg(t, b.t0, b.t0 + 1);
		return Math.round(lerp(b.turns0, b.turns1, k));
	}

	// stepsAt reads the plan's words against t: the step whose beat is
	// playing is live, and a step is done when all its beats are.
	function stepsAt(doc, tl, t) {
		const cur = tl.blocks[blockAt(tl, t)];
		const ended = new Set(tl.blocks.filter((b) => b.i >= 0 && t >= b.t1).map((b) => b.i));
		const steps = doc.steps || [];
		let live = -1;
		const done = steps.map((s, k) => {
			const bs = s.beats || [];
			if (live < 0 && bs.includes(cur.i) && !ended.has(cur.i)) live = k;
			return bs.length > 0 && bs.every((i) => ended.has(i));
		});
		return { live, done };
	}

	// Camera: what each block wants framed, eased from the last block's
	// framing over CAM seconds. A camera is {x, y, s}: the world point
	// at the screen's centre and the pixels a world unit takes.
	function framing(tl, lay, b, t, ship) {
		const P = (s) => lay.pos.get(s);
		if (b.kind === "intro" || b.kind === "end") return null; // the overview
		if (b.kind === "move" && b.path && b.path.length > 1) {
			if (b.path.length <= 5) return b.path.map(P);
			// A long route: a window round the ship, a hop behind and two ahead.
			const n = b.path.length - 1;
			const u = clamp((t - b.t0 - 0.25) / b.per, 0, n);
			const pts = [];
			for (let d = -1; d <= 2; d += 0.5) {
				const k = clamp(u + d, 0, n), i = Math.min(n - 1, Math.floor(k)), f = k - i;
				const a = P(b.path[i]), c = P(b.path[i + 1]);
				pts.push([lerp(a[0], c[0], f), lerp(a[1], c[1], f)]);
			}
			return pts;
		}
		const bt = b.beat || {};
		if (b.kind === "avoid") return [b.at, bt.at, ...(bt.instead || [])].filter((s) => lay.pos.has(s)).map(P);
		if (b.kind === "loop") return [...new Set([b.at, b.home, ...b.span])].map(P);
		if (bt.at && lay.pos.has(bt.at)) {
			const a = P(bt.at), here = ship.pt;
			return Math.hypot(a[0] - here[0], a[1] - here[1]) < 2.6 * window.TwBridgeSceneLayout.SPACING ? [a, here] : [a];
		}
		return [ship.pt];
	}

	// fit is the camera that shows pts (or the whole map) in a W x H
	// screen, inside the margins the overlays need; never closer than
	// a zoom that keeps two neighbours on screen.
	function fit(lay, pts, W, H, over, most) {
		const SP = window.TwBridgeSceneLayout.SPACING;
		const b = window.TwBridgeSceneLayout.bboxOf(pts || [...lay.pos.values()]);
		const pad = pts ? SP * 0.9 : SP * 0.45;
		const bw = Math.max(b.x1 - b.x0 + pad * 2, SP * 2.4), bh = Math.max(b.y1 - b.y0 + pad * 2, SP * 1.6);
		const M = { l: 22, r: 22, t: 60, b: 52 }; // room for the readouts and the summary
		let s = Math.min((W - M.l - M.r) / bw, (H - M.t - M.b) / bh);
		if (over) s = clamp(s, over.s * 0.92, over.s * (most || 2.3));
		const cx = (b.x0 + b.x1) / 2, cy = (b.y0 + b.y1) / 2;
		// The screen centre sits a little low of the middle: the title is on top.
		return { x: cx, y: cy - (M.t - M.b) / 2 / s, s };
	}

	function mixCam(a, b, k) {
		return { x: lerp(a.x, b.x, k), y: lerp(a.y, b.y, k), s: Math.exp(lerp(Math.log(a.s), Math.log(b.s), k)) };
	}

	// camAt walks the blocks up to t, carrying the camera along.
	function camAt(tl, lay, t, W, H) {
		const over = fit(lay, null, W, H, null);
		let cam = over;
		const cur = blockAt(tl, t);
		for (let i = 0; i <= cur; i++) {
			const b = tl.blocks[i];
			const at = i < cur ? b.t1 : t;
			const pts = framing(tl, lay, b, at, shipAt(tl, lay, at));
			const want = pts ? fit(lay, pts, W, H, over) : over;
			cam = mixCam(cam, want, ease(seg(at, b.t0, b.t0 + CAM)));
		}
		return cam;
	}

	window.TwBridgeSceneTime = { compile, blockAt, shipAt, turnsAt, stepsAt, camAt, fit, mixCam, clamp, ease, lerp, seg };
})();
