// The export filter picker under Save clip: when the clip's range or its
// filters change, it asks the server for a still of the clip's end with
// the filters and how long the GIF will run, and stops Save while the
// GIF would run too long (the server refuses it too).
(function () {
	"use strict";

	const form = document.getElementById("clip-form");
	if (!form || !form.dataset.length) return;
	const look = document.getElementById("clip-look");
	const length = document.getElementById("clip-length");
	const tooLong = document.getElementById("clip-toolong");
	const save = document.getElementById("clip-save");
	const FIELDS = ["start", "end", "speed", "timelapse", "cut", "screen", "crt"];

	let timer = null, asked = "";

	function query() {
		const data = new FormData(form), q = new URLSearchParams();
		FIELDS.forEach((k) => { if (data.get(k)) q.set(k, data.get(k)); });
		return q.toString();
	}

	async function refresh() {
		const q = query();
		if (q === asked) return;
		asked = q;
		if (look) look.src = form.dataset.look + "?" + q;
		try {
			const resp = await fetch(form.dataset.length + "?" + q, { credentials: "same-origin" });
			if (!resp.ok || q !== asked) return;
			const r = await resp.json();
			length.textContent = r.length;
			tooLong.hidden = !r.too_long;
			// replay.js enables Save once the replay is loaded.
			if (r.too_long) save.disabled = true;
			else if (!document.getElementById("clip-in").disabled) save.disabled = false;
		} catch (e) {
			// The preview is a guide: saving still checks.
		}
	}

	// Dragging a marker changes the range many times a second.
	function soon() {
		clearTimeout(timer);
		timer = setTimeout(refresh, 300);
	}

	form.addEventListener("change", soon);
	form.addEventListener("cliprange", soon);
})();
