// Bridge's debug trail: when the server logs at debug level (make
// serve-debug), what the layout hears and does goes into the server's log
// beside the classifier's verdicts, so one log tells the whole story.
// Otherwise it costs one request on mount and nothing after.
(function () {
	"use strict";

	const FLUSH_MS = 1000;
	const MAX_BATCH = 200;
	// KEEP events stay in the page whatever the server's level, so spoken
	// feedback can carry what led up to it.
	const KEEP = 150;
	const recent = [];
	let on = false;
	let queue = [];
	let timer = null;

	function csrf() {
		const picks = document.getElementById("helper-picks");
		return (picks && picks.dataset.csrf) || "";
	}

	function flush() {
		timer = null;
		if (!queue.length) return;
		const batch = queue.splice(0, MAX_BATCH);
		fetch("/account/bridge/log", {
			method: "POST", credentials: "same-origin", keepalive: true,
			headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf() },
			body: JSON.stringify(batch),
		}).catch(() => {});
		if (queue.length) timer = setTimeout(flush, FLUSH_MS);
	}

	// log records one event; data is anything JSON can carry.
	function log(kind, data) {
		recent.push({ at: Math.round(performance.now()), kind, data });
		if (recent.length > KEEP) recent.splice(0, recent.length - KEEP);
		if (!on) return;
		console.debug("bridge:", kind, data === undefined ? "" : data);
		queue.push({ at: Math.round(performance.now()), kind, data });
		if (!timer) timer = setTimeout(flush, FLUSH_MS);
	}

	// init asks the server once whether it wants the trail.
	function init() {
		fetch("/account/bridge/debug", { credentials: "same-origin" })
			.then((r) => (r.ok ? r.json() : {}))
			.then((d) => {
				on = !!(d && d.debug);
				if (on) log("debug", { ua: navigator.userAgent });
			})
			.catch(() => {});
	}

	window.addEventListener("pagehide", flush);
	window.TwBridgeDebug = { init, log, recent: () => recent.slice(), get on() { return on; } };
})();
