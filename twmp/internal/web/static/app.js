// twmp's only script. Pages work without it; it asks before destructive
// admin actions, keeps the new-game form filled in across presets, adds
// and removes computer rivals without reloading, and copies share links. Kept as a file (not inline) so the CSP can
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
	["turn_mode", "bank_days", "grant_hours", "day_ends"].forEach(function (k) {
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
	f.querySelectorAll("input[name=backport]:checked").forEach(function (m) {
		u.searchParams.append("backport", m.value);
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
	if (f.elements.allow_forward) {
		u.searchParams.set("allow_forward", f.elements.allow_forward.checked ? "1" : "0");
	}
	if (f.elements.rival_cloaks) {
		u.searchParams.set("rival_cloaks", f.elements.rival_cloaks.checked ? "1" : "0");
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

// A made-up name for a new rival (the server's, in data-names) that no
// row has yet; the creator can type over it.
function freshRivalName(rows) {
	var used = {};
	rows.querySelectorAll("input[name=rival_name]").forEach(function (i) {
		used[i.value.trim().toLowerCase()] = true;
	});
	var names = (rows.getAttribute("data-names") || "").split("|");
	for (var i = 0; i < names.length; i++) {
		if (names[i] && !used[names[i].toLowerCase()]) {
			return names[i];
		}
	}
	return "";
}

// Computer rivals on the new-game form: "Add a rival" copies an empty
// row from #rivaltemplate, named, and "Remove" drops its row, in the page.
// Without script both post the form back (games_rivals.go). The rows
// are read in order, so a Remove needs no index here.
document.addEventListener("click", function (e) {
	var b = e.target.closest && e.target.closest("button[name=add_rival], button[name=remove_rival]");
	var rows = document.getElementById("rivalrows");
	var tpl = document.getElementById("rivaltemplate");
	if (!b || !rows || !tpl) {
		return;
	}
	e.preventDefault();
	var add = document.querySelector("button[name=add_rival]");
	var max = parseInt(rows.getAttribute("data-max"), 10);
	if (b.name === "remove_rival") {
		b.closest(".rivalrow").remove();
	} else if (rows.children.length < max) {
		rows.appendChild(tpl.content.cloneNode(true));
		var input = rows.lastElementChild.querySelector("input[name=rival_name]");
		input.value = freshRivalName(rows);
		input.select();
	}
	if (add) {
		add.hidden = rows.children.length >= max;
	}
});

// While a game's Big Bang runs, poll its progress to move the bar and
// say what it's doing, and reload once it's done, rather than
// refreshing the whole page every few seconds (the <noscript> refresh
// does that without script).
(function () {
	var el = document.querySelector("[data-bang]");
	if (!el) {
		return;
	}
	var url = el.getAttribute("data-bang");
	var bar = el.querySelector("progress");
	var detail = el.querySelector("[data-bang-detail]");
	var poll = function () {
		fetch(url, {credentials: "same-origin", cache: "no-store"}).then(function (r) {
			return r.ok ? r.json() : null;
		}).then(function (j) {
			if (j && j.status !== "new" && j.status !== "banging") {
				window.location.reload();
				return;
			}
			if (j) {
				bar.max = j.steps;
				bar.value = j.step;
				detail.textContent = j.detail;
			}
			setTimeout(poll, 1500);
		}, function () {
			setTimeout(poll, 5000);
		});
	};
	setTimeout(poll, 1500);
})();

// A background job's log (internal/forwards; game.html's "joblog"):
// each activity a line with its own bar. drawJobLog redraws list from
// the job's JSON lines; the play page uses it too (play.js).
function drawJobLog(list, lines) {
	list.replaceChildren.apply(list, (lines || []).map(function (l) {
		var li = document.createElement("li");
		li.className = l.state;
		var text = document.createElement("span");
		text.textContent = l.text;
		var bar = document.createElement("div");
		bar.className = "fbar" + (l.state === "active" ? " running" : "");
		var p = document.createElement("progress");
		var max = l.max || 0;
		p.max = max > 0 ? max : 1;
		p.value = max > 0 ? Math.min(l.value || 0, max) : (l.state === "active" ? 0 : 1);
		bar.appendChild(p);
		li.append(text, bar);
		return li;
	}));
}
window.drawJobLog = drawJobLog;

// A job's progress on the game page: poll its JSON, redraw the log,
// and reload once it ends to show how (the head's noscript refresh
// does that without script).
(function () {
	var el = document.querySelector("[data-forward]");
	if (!el) {
		return;
	}
	var url = el.getAttribute("data-forward");
	var list = el.querySelector("[data-forward-log]");
	var poll = function () {
		fetch(url, {credentials: "same-origin", cache: "no-store"}).then(function (r) {
			return r.ok ? r.json() : null;
		}).then(function (j) {
			if (j && j.state !== "running") {
				window.location.reload();
				return;
			}
			if (j) {
				drawJobLog(list, j.lines);
			}
			setTimeout(poll, 1000);
		}, function () {
			setTimeout(poll, 5000);
		});
	};
	setTimeout(poll, 1000);
})();

// The game page while a call holds the game (often the player's own,
// still saving after they hung up): reload once it's free, so Play and
// Fast forward come back without clicking around, and once the call's
// session ends, so the page says it's saving.
(function () {
	var el = document.querySelector("[data-busy]");
	if (!el) {
		return;
	}
	var url = el.getAttribute("data-busy");
	var saving = el.hasAttribute("data-saving");
	var poll = function () {
		fetch(url, {credentials: "same-origin", cache: "no-store"}).then(function (r) {
			return r.ok ? r.json() : null;
		}).then(function (j) {
			if (j && (!j.on_now || !!j.saving !== saving)) {
				window.location.reload();
				return;
			}
			setTimeout(poll, 2000);
		}, function () {
			setTimeout(poll, 5000);
		});
	};
	setTimeout(poll, 2000);
})();

// A game's ending plays by itself the first time a member opens the
// game page after its result (games_ending.go marks it seen once
// played); after that, "See the ending" plays it again.
(function () {
	var a = document.getElementById("see-ending");
	if (a && a.getAttribute("data-auto")) {
		location.assign(a.href);
	}
})();

// The header's Features menu: a click anywhere else closes it.
document.addEventListener("click", function (e) {
	document.querySelectorAll("details.navmenu[open]").forEach(function (d) {
		if (!d.contains(e.target)) d.removeAttribute("open");
	});
});
