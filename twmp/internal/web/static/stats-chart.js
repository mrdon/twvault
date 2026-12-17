// stats-chart.js: a small SVG line chart for the stats page, to the
// dataviz rules: 2px lines, a recessive grid, one y axis, names at the
// line ends, a crosshair tooltip on hover. No inline style attributes
// (the CSP): positions and colours go through the CSSOM or SVG
// presentation attributes, and names only ever go in as text.
(function () {
	"use strict";
	const NS = "http://www.w3.org/2000/svg";
	const el = (tag, attrs, parent) => {
		const e = document.createElementNS(NS, tag);
		for (const [k, v] of Object.entries(attrs || {})) e.setAttribute(k, v);
		if (parent) parent.appendChild(e);
		return e;
	};
	const html = (tag, cls, text) => {
		const e = document.createElement(tag);
		if (cls) e.className = cls;
		if (text !== undefined) e.textContent = text;
		return e;
	};

	// nice ticks for min..max.
	function ticks(min, max, n = 4) {
		const span = max - min || 1;
		const step0 = span / n, mag = Math.pow(10, Math.floor(Math.log10(step0)));
		const step = [1, 2, 2.5, 5, 10].map((m) => m * mag).find((s) => s >= step0);
		const out = [];
		for (let v = Math.ceil(min / step) * step; v <= max + 1e-9; v += step) out.push(Math.round(v * 1000) / 1000);
		return out;
	}
	const short = (v) => {
		const a = Math.abs(v);
		if (a >= 1e6) return (v / 1e6).toFixed(a >= 1e7 ? 0 : 1).replace(/\.0$/, "") + "M";
		if (a >= 1e3) return (v / 1e3).toFixed(a >= 1e4 ? 0 : 1).replace(/\.0$/, "") + "k";
		return String(v);
	};

	// TwChart draws a chart into box.
	//   series: [{name, color, values (one a day from day 1)}]
	//   xMax: the axis's last day; endDay: the day the game was decided
	//   (a rule there, the days after shaded), endLabel its note
	//   yMin, yMax (else from the data), fmt (labels and tooltip),
	//   step (counts, drawn as steps), yTick
	//   refs: [{y, label}] dashed reference lines
	//   events: [{series (its index), day, label, text}] marked on the
	//   line, the label beside, text in the mark's tooltip
	window.TwChart = function (box, o) {
		const W = o.width || 560, H = o.height || 240;
		const m = { l: 46, r: 110, t: 12, b: 28 };
		const pw = W - m.l - m.r, ph = H - m.t - m.b;
		const all = o.series.flatMap((s) => s.values);
		let yMin = o.yMin !== undefined ? o.yMin : Math.min(0, ...all);
		let yMax = o.yMax !== undefined ? o.yMax : Math.max(...all) * 1.08 || 1;
		const tk = ticks(yMin, yMax);
		yMin = Math.min(yMin, tk[0]);
		yMax = Math.max(yMax, tk[tk.length - 1]);
		const days = Math.max(o.xMax || 2, 2);
		const X = (d) => m.l + ((d - 1) / (days - 1)) * pw;
		const Y = (v) => m.t + ph - ((v - yMin) / (yMax - yMin || 1)) * ph;
		const fmt = o.fmt || ((v) => v.toLocaleString());
		const svg = el("svg", { viewBox: `0 0 ${W} ${H}`, class: "chart", role: "img", "aria-label": o.title || "" }, box);
		for (const v of tk) {
			el("line", { x1: m.l, x2: m.l + pw, y1: Y(v), y2: Y(v), class: v === 0 ? "c-zero" : "c-grid" }, svg);
			el("text", { x: m.l - 8, y: Y(v) + 4, class: "c-tick", "text-anchor": "end" }, svg).textContent = o.yTick ? o.yTick(v) : short(v);
		}
		const every = days <= 10 ? 1 : days <= 30 ? 5 : days <= 60 ? 10 : 20;
		const xt = [1];
		for (let d = every; d <= days; d += every) if (d > 1) xt.push(d);
		for (const d of xt) el("text", { x: X(d), y: H - 8, class: "c-tick", "text-anchor": "middle" }, svg).textContent = "Day " + d;
		if (o.endDay) {
			if (o.endDay < days) el("rect", { x: X(o.endDay), y: m.t, width: X(days) - X(o.endDay), height: ph, class: "c-after" }, svg);
			el("line", { x1: X(o.endDay), x2: X(o.endDay), y1: m.t, y2: m.t + ph, class: "c-end" }, svg);
			el("text", { x: X(o.endDay) - 4, y: m.t + ph - 8, class: "c-note", "text-anchor": "end" }, svg).textContent = o.endLabel || "";
		}
		for (const r of o.refs || []) {
			el("line", { x1: m.l, x2: m.l + pw, y1: Y(r.y), y2: Y(r.y), class: "c-ref" }, svg);
			el("text", { x: m.l + 4, y: Y(r.y) - 5, class: "c-note" }, svg).textContent = r.label;
		}
		const pathOf = (vals) => vals.map((v, i) => {
			if (!o.step || i === 0) return (i ? "L" : "M") + X(i + 1).toFixed(1) + " " + Y(v).toFixed(1);
			return "H" + X(i + 1).toFixed(1) + " V" + Y(v).toFixed(1);
		}).join(" ");
		const ends = [];
		for (const s of o.series) {
			const last = s.values.length;
			if (!last) continue;
			el("path", { d: pathOf(s.values), class: "c-line", stroke: s.color }, svg);
			el("circle", { cx: X(last), cy: Y(s.values[last - 1]), r: 4, fill: s.color, class: "c-endpt" }, svg);
			ends.push({ s, y: Y(s.values[last - 1]), x: X(last) });
		}
		// end labels, pushed apart so they never overlap
		ends.sort((a, b) => a.y - b.y);
		for (let i = 1; i < ends.length; i++) if (ends[i].y - ends[i - 1].y < 15) ends[i].y = ends[i - 1].y + 15;
		for (const e of ends) {
			const v = e.s.values[e.s.values.length - 1];
			el("text", { x: e.x + 8, y: e.y + 4, class: "c-label" }, svg).textContent = e.s.name + " " + (o.fmt ? o.fmt(v) : short(v));
		}
		// events: a ring on the line, its label beside it (above, or
		// below at the plot's top or when another label is near), its
		// bulletin as a tooltip
		const placed = [];
		for (const ev of o.events || []) {
			const s = o.series[ev.series];
			if (!s || ev.day < 1 || ev.day > s.values.length) continue;
			const cx = X(ev.day), cy = Y(s.values[ev.day - 1]);
			const g = el("g", { class: "c-ev" }, svg);
			el("circle", { cx, cy, r: 5, class: "c-event", stroke: s.color }, g);
			el("title", {}, g).textContent = ev.text;
			let ly = cy - 10;
			if (ly < m.t + 14 || placed.some((p) => Math.abs(p.y - ly) < 14 && Math.abs(p.x - cx) < 220)) ly = cy + 18;
			placed.push({ x: cx, y: ly });
			el("text", { x: cx - 8, y: ly, class: "c-note", "text-anchor": "end" }, g).textContent = ev.label;
		}
		// hover: a crosshair and every trader's value that day
		const cross = el("line", { y1: m.t, y2: m.t + ph, class: "c-cross", visibility: "hidden" }, svg);
		const tip = html("div", "c-tip");
		tip.hidden = true;
		box.appendChild(tip);
		const hit = el("rect", { x: m.l, y: m.t, width: pw, height: ph, class: "c-hit" }, svg);
		svg.querySelectorAll(".c-ev").forEach((g) => svg.appendChild(g)); // their tooltips over the hover's
		hit.addEventListener("pointermove", (e) => {
			const r = svg.getBoundingClientRect();
			const px = ((e.clientX - r.left) / r.width) * W;
			const d = Math.max(1, Math.min(days, Math.round(1 + ((px - m.l) / pw) * (days - 1))));
			cross.setAttribute("x1", X(d));
			cross.setAttribute("x2", X(d));
			cross.setAttribute("visibility", "visible");
			tip.replaceChildren(html("div", "c-tday", "Day " + d));
			const rows = o.series.filter((s) => d <= s.values.length);
			if (!rows.length) tip.appendChild(document.createTextNode("Not played yet"));
			rows.forEach((s, i) => {
				if (i) tip.appendChild(html("br"));
				const sw = html("span", "sw");
				sw.style.background = s.color;
				tip.append(sw, s.name + " ", html("b", "", fmt(s.values[d - 1])));
			});
			tip.hidden = false;
			const bx = box.getBoundingClientRect();
			tip.style.left = Math.min(e.clientX - bx.left + 14, bx.width - 190) + "px";
			tip.style.top = (e.clientY - bx.top + 10) + "px";
		});
		hit.addEventListener("pointerleave", () => { tip.hidden = true; cross.setAttribute("visibility", "hidden"); });
		return svg;
	};
})();
