// finish.js: the race, day by day, on the game page once a game is over
// (_finish.html; victory.Race as JSON). One chart, drawn by
// stats-chart.js, of each trader's percent of the way toward a win at
// each day's census: the best of the wins ("Toward any win") or one
// win's, picked by tab, with the Daily Log's 75% warning line and its
// bulletins marked; with Time on, a Score tab of each trader's score. The podium and the moments are server-rendered.
(function () {
	"use strict";
	const $ = (id) => document.getElementById(id);
	const src = $("race-data");
	if (!src || !window.TwChart) return;
	const R = JSON.parse(src.textContent);
	const TR = R.traders || [];
	const views = R.views || [];
	if (!views.length || !R.last) {
		$("race").hidden = true;
		return;
	}

	const legend = $("r-legend");
	for (const t of TR) {
		const s = document.createElement("span");
		s.textContent = t.name + (t.rival ? " (rival)" : "");
		s.style.setProperty("--c", t.color);
		legend.appendChild(s);
	}

	const pick = $("r-pick");
	function draw(key) {
		const v = views.find((x) => x.key === key) || views[0];
		pick.querySelectorAll("button").forEach((b) => b.setAttribute("aria-selected", String(b.dataset.view === v.key)));
		const box = $("r-chart");
		box.replaceChildren();
		if (v.raw) {
			// The score: points, not a share of a target.
			window.TwChart(box, {
				title: "Score, by day", width: 1000, height: 340,
				xMax: R.days, endDay: R.end_day, endLabel: R.end_label,
				series: TR.map((t, i) => ({ name: t.name, color: t.color, values: v.values[i] || [] })),
				yMin: 0, fmt: (y) => y.toLocaleString(),
			});
			return;
		}
		window.TwChart(box, {
			title: "Progress toward a win, by day: " + v.title, width: 1000, height: 340,
			xMax: R.days, endDay: R.end_day, endLabel: R.end_label,
			series: TR.map((t, i) => ({ name: t.name, color: t.color, values: v.values[i] || [] })),
			yMin: 0, yMax: 100, yTick: (y) => y + "%", fmt: (y) => y + "%",
			refs: [{ y: 75, label: "75%: the Daily Log warns everyone" }],
			events: (R.events || []).filter((e) => v.key === "best" || e.win === v.key)
				.map((e) => ({ series: e.t, day: e.day, label: e.label, text: e.text })),
		});
	}
	for (const v of views) {
		const b = document.createElement("button");
		b.type = "button";
		b.setAttribute("role", "tab");
		b.dataset.view = v.key;
		b.textContent = v.title;
		b.addEventListener("click", () => draw(v.key));
		pick.appendChild(b);
	}
	pick.hidden = views.length < 2;
	draw(views[0].key);
	window.raceReady = true;
})();
