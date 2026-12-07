// twmp's only script. Pages work without it; it asks before destructive
// admin actions, keeps the new-game form filled in across presets and
// copies share links. Kept as a file (not inline) so the CSP can
// forbid inline scripts entirely.
document.addEventListener("submit", function (e) {
	var msg = e.target.getAttribute("data-confirm");
	if (msg && !window.confirm(msg)) {
		e.preventDefault();
	}
});

// Picking a preset reloads the new-game form with its settings. Carry
// what was already filled in along with it, so it isn't lost.
document.addEventListener("click", function (e) {
	var a = e.target.closest && e.target.closest("a.preset");
	var f = document.getElementById("newgame");
	if (!a || !f) {
		return;
	}
	var u = new URL(a.href);
	var name = f.elements.name.value.trim();
	if (name) {
		u.searchParams.set("name", name);
	}
	var desc = f.elements.description.value.trim();
	if (desc) {
		u.searchParams.set("description", desc);
	}
	u.searchParams.set("visibility", f.elements.visibility.value);
	["turn_mode", "bank_days", "grant_hours"].forEach(function (k) {
		if (f.elements[k]) {
			u.searchParams.set(k, f.elements[k].value);
		}
	});
	f.querySelectorAll("input[name=mod]:checked").forEach(function (m) {
		u.searchParams.append("mod", m.value);
	});
	u.searchParams.set("fixes", "1");
	f.querySelectorAll("input[name=fix]:checked").forEach(function (m) {
		u.searchParams.append("fix", m.value);
	});
	if (f.elements.allow_helpers) {
		u.searchParams.set("allow_helpers", f.elements.allow_helpers.checked ? "1" : "0");
	}
	if (f.elements.allow_assist) {
		u.searchParams.set("allow_assist", f.elements.allow_assist.checked ? "1" : "0");
	}
	if (f.elements.port_trades) {
		u.searchParams.set("port_trades", f.elements.port_trades.checked ? "1" : "0");
	}
	a.href = u.toString();
});

// Copy buttons ([data-copy]) copy the text field next to them, such as a
// clip's share link. Selecting it first means a failed copy still leaves
// the link ready for Ctrl+C.
document.addEventListener("click", function (e) {
	var b = e.target.closest && e.target.closest("button[data-copy]");
	if (!b) {
		return;
	}
	var input = b.parentElement.querySelector("input");
	input.select();
	if (navigator.clipboard) {
		navigator.clipboard.writeText(input.value).then(function () {
			b.textContent = "Copied";
		}, function () {});
	}
});
