// stats.js: the end-of-game stats page (stats.html). The server sends
// the game's stats as JSON (victory.Stats): one large chart of the stat
// chosen from a list, and the territory map, each sector tinted by whose fighters held it
// at each day's census, with a day slider and Play.
(function () {
	"use strict";
	const $ = (id) => document.getElementById(id);
	const src = $("stats-data");
	if (!src) return;
	const S = JSON.parse(src.textContent);
	const TR = S.traders || [];
	const q = new URLSearchParams(location.search);
	const span = (cls, text) => {
		const e = document.createElement("span");
		if (cls) e.className = cls;
		if (text !== undefined) e.textContent = text;
		return e;
	};

	const legend = $("s-legend");
	for (const t of TR) {
		const s = span("", t.name + (t.rival ? " (rival)" : ""));
		s.style.setProperty("--c", t.color);
		legend.appendChild(s);
	}

	// One large chart, the stat chosen from the list (as Civ V's
	// demographics), kept in the URL (?stat=) so it can be linked.
	const money = (v) => (Math.abs(v) >= 1e6 ? (v / 1e6).toFixed(2) + "M" : v.toLocaleString());
	const charts = S.charts || [];
	const pick = $("s-stat");
	function draw(key) {
		const c = charts.find((x) => x.key === key) || charts[0];
		if (!c) return;
		pick.value = c.key;
		$("s-hint").textContent = c.hint;
		const box = $("s-chart");
		box.replaceChildren();
		const flat = c.values.flat();
		window.TwChart(box, {
			title: c.title, width: 1100, height: 460, xMax: S.days, endDay: S.end_day, endLabel: S.end_label,
			series: TR.map((t, i) => ({ name: t.name, color: t.color, values: c.values[i] || [] })),
			step: c.step, fmt: c.money ? money : undefined,
			yMin: c.step ? 0 : undefined, yMax: c.step ? Math.max(1, ...flat) + 1 : undefined,
			yTick: c.step ? (v) => (Number.isInteger(v) ? String(v) : "") : undefined,
		});
	}
	function setParam(k, v) {
		const u = new URL(location.href);
		if (v) u.searchParams.set(k, v); else u.searchParams.delete(k);
		history.replaceState(null, "", u);
	}
	pick.addEventListener("change", () => { draw(pick.value); setParam("stat", pick.value); });
	draw(q.get("stat"));

	// ---- territory over time
	const M = S.map;
	const slider = $("m-day");
	if (M && M.xy) {
		const NS = "http://www.w3.org/2000/svg";
		const svg = document.createElementNS(NS, "svg");
		svg.setAttribute("viewBox", `0 0 ${M.w} ${M.h}`);
		const at = (s) => M.xy[s - 1];
		for (const [a, b] of M.warps) {
			const l = document.createElementNS(NS, "line");
			const [x1, y1] = at(a), [x2, y2] = at(b);
			l.setAttribute("class", "warp");
			l.setAttribute("x1", x1); l.setAttribute("y1", y1); l.setAttribute("x2", x2); l.setAttribute("y2", y2);
			svg.appendChild(l);
		}
		const dots = M.xy.map(([x, y], i) => {
			const c = document.createElementNS(NS, "circle");
			c.setAttribute("class", "sec");
			c.setAttribute("cx", x); c.setAttribute("cy", y); c.setAttribute("r", 3.2);
			const t = document.createElementNS(NS, "title");
			t.textContent = "Sector " + (i + 1);
			c.appendChild(t);
			svg.appendChild(c);
			return c;
		});
		$("m-box").appendChild(svg);
		const key = $("m-key");
		function show(day) {
			day = Math.max(1, Math.min(S.last, day));
			slider.value = day;
			$("m-dayname").textContent = "Day " + day;
			const own = S.owners[day - 1] || [];
			const count = TR.map(() => 0);
			// The fill goes through the CSSOM: the class's fill would beat an attribute.
			dots.forEach((d) => { d.setAttribute("r", 3.2); d.style.fill = ""; });
			for (let i = 0; i + 1 < own.length; i += 2) {
				const d = dots[own[i] - 1], t = TR[own[i + 1]];
				if (!d || !t) continue;
				d.setAttribute("r", 5);
				d.style.fill = t.color;
				count[own[i + 1]]++;
			}
			key.replaceChildren();
			TR.forEach((t, k) => {
				const s = span("", t.name);
				s.style.setProperty("--c", t.color);
				const b = document.createElement("b");
				b.textContent = count[k];
				s.appendChild(b);
				key.appendChild(s);
			});
			const none = span("", "Nobody");
			const b = document.createElement("b");
			b.textContent = M.xy.length - count.reduce((a, n) => a + n, 0);
			none.appendChild(b);
			key.appendChild(none);
		}
		slider.addEventListener("input", () => { show(Number(slider.value)); setParam("day", slider.value); });
		let timer = null;
		$("m-play").addEventListener("click", () => {
			clearInterval(timer);
			let d = 1;
			show(d);
			timer = setInterval(() => { if (++d > S.last) { clearInterval(timer); timer = null; return; } show(d); }, 330);
		});
		show(S.last);
		if (q.get("day")) show(Number(q.get("day")));
	} else {
		$("m-box").textContent = "The map couldn't be read from the game's save.";
	}

	// the two views
	const tabs = document.querySelectorAll(".statsnav [data-show]");
	tabs.forEach((b) => b.addEventListener("click", () => {
		tabs.forEach((x) => x.setAttribute("aria-selected", String(x === b)));
		$("s-graphs").hidden = b.dataset.show !== "graphs";
		$("s-map").hidden = b.dataset.show !== "map";
		setParam("view", b.dataset.show === "map" ? "map" : "");
	}));
	if (q.get("view") === "map") document.querySelector('[data-show="map"]').click();
	window.statsReady = true;
})();
