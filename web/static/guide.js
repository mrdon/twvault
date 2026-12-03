// The play page's field guide: the selected helper's commands, the game's
// keys and the version's latest release notes, from the JSON cmd/twsite
// writes (guide/v/<version>.json, guide/h/<helper>.json). Everything shown
// is quoted from history/.
//
// The guide must never take keyboard focus from the terminal: clicks on
// its buttons and links don't focus them (see keepFocus), and only the
// filter box takes focus, when the player clicks into it.
"use strict";

window.twGuide = (() => {
	const $ = (id) => document.getElementById(id);
	const els = { guide: $("guide"), stage: $("stage"), body: $("gbody"), foot: $("gfoot"), hide: $("hideguide"),
		show: $("showguide"), helperTab: $("tab-helper"), now: $("now"), nowTitle: $("now-title"), nowLinks: $("now-links") };
	const store = {
		get(k) { try { return localStorage.getItem("tw." + k); } catch { return null; } },
		set(k, v) { try { localStorage.setItem("tw." + k, v); } catch { /* ignore */ } },
	};
	const cache = {};
	let version = null, helper = "", vdata = null, hdata = null, gdata = null, filter = "";
	let tab = store.get("guideTab") || "keys";
	let seq = 0; // drops a slow fetch's result once the selection has moved on

	function el(tag, attrs, ...kids) {
		const e = document.createElement(tag);
		for (const [k, v] of Object.entries(attrs || {})) {
			if (k === "class") e.className = v;
			else if (k === "text") e.textContent = v;
			else e.setAttribute(k, v);
		}
		for (const kid of kids) if (kid != null) e.append(kid);
		return e;
	}
	// Links open a new tab: following one here would end the game.
	const link = (href, text, cls) => el("a", { href, target: "_blank", rel: "noopener", class: cls || "", text });
	// Quoted text keeps its lines when the source had them (column lists).
	const quote = (text) => text.trim().includes("\n") ? el("pre", { class: "q", text: text.trim() }) : document.createTextNode(text);

	async function load(url) {
		if (!(url in cache)) {
			cache[url] = fetch(url).then((r) => r.ok ? r.json() : null).catch(() => null);
		}
		return cache[url];
	}

	// update is called by app.js whenever the version or helper changes.
	async function update(v, h) {
		const my = ++seq;
		version = v;
		helper = h || "";
		const [vd, hd] = await Promise.all([
			// A registered copy ("1.03d-reg") shares its version's history.
			v ? load(`/guide/v/${encodeURIComponent(v.id.replace(/-reg$/, ""))}.json`) : null,
			helper ? load(`/guide/h/${encodeURIComponent(helper)}.json`) : null,
		]);
		// The History tab covers the whole game, shared by its versions.
		const gd = vd && vd.history ? await load(vd.history) : null;
		if (my !== seq) return;
		vdata = vd;
		hdata = hd;
		gdata = gd;
		render();
	}

	function setTab(t) {
		tab = t;
		store.set("guideTab", t);
		render();
	}

	function render() {
		els.helperTab.hidden = !hdata;
		if (hdata) els.helperTab.textContent = hdata.short;
		const t = tab === "helper" && !hdata ? "keys" : tab;
		for (const b of els.guide.querySelectorAll(".tabs button")) b.setAttribute("aria-selected", b.dataset.tab === t);
		els.body.textContent = "";
		els.foot.textContent = "";
		if (t === "helper") renderHelper();
		else if (t === "keys") renderKeys();
		else if (t === "history") renderHistory();
		else renderNotes();
		renderNow();
	}

	// The first sentence, as history/README.md allows a description to be
	// trimmed; a click shows the rest.
	function firstSentence(s) {
		const m = /^[\s\S]*?[.!?](?=\s|$)/.exec(s);
		return m && m[0].length < s.trim().length ? m[0] : null;
	}

	function renderHelper() {
		const box = el("input", { class: "filter", type: "search", placeholder: "Filter commands, e.g. trade, explore, /t", "aria-label": "Filter commands" });
		box.value = filter;
		box.addEventListener("input", () => { filter = box.value; drawCmds(); });
		// Enter or Escape hands the keyboard back to the game.
		box.addEventListener("keydown", (e) => { if (e.key === "Escape" || e.key === "Enter") window.twTerm && window.twTerm.focus(); });
		els.body.append(box);
		if (hdata.usage) {
			const u = el("div", { class: "usage" });
			for (const n of hdata.usage) u.append(el("p", {}, quote(n.text)));
			els.body.append(u);
		}
		const list = el("div");
		els.body.append(list);
		function drawCmds() {
			list.textContent = "";
			const q = filter.trim().toLowerCase();
			for (const g of hdata.groups) {
				const rows = g.cmds.filter((c) => !q || c.k.toLowerCase().includes(q) || c.t.toLowerCase().includes(q));
				if (!rows.length) continue;
				if (g.name) list.append(el("div", { class: "grp", text: g.name }));
				for (const c of rows) {
					const short = firstSentence(c.t);
					const t = el("span", { class: "t" + (short ? "" : " open") }, short ? short + " …" : quote(c.t));
					if (short) t.addEventListener("click", () => { t.textContent = ""; t.append(quote(c.t)); t.className = "t open"; });
					list.append(el("div", { class: "cmd" }, el("span", { class: "k", text: c.k }),
						el("span", {}, t, c.reg ? el("span", { class: "tag reg", title: "The source marks this for registered copies", text: "reg" }) : null)));
				}
			}
			if (!list.firstChild) list.append(el("p", { class: "dim", text: "No commands match." }));
		}
		drawCmds();
		els.foot.append(link(hdata.page, `Full ${hdata.name} reference`), link("/helpers/", "All helpers", "dim"));
	}

	function renderKeys() {
		if (!vdata || !vdata.keys || !vdata.keys.length) {
			els.body.append(el("p", { class: "dim", text: "No key reference has been collected for this version yet." }));
			return;
		}
		els.body.append(el("p", { class: "dim", text: "From the game's own menu file. Type the key at the game's prompt." }));
		// The main menu first, the rest as the file orders them.
		const groups = [...vdata.keys].sort((a, b) => (b.name === "TWMENU") - (a.name === "TWMENU"));
		for (const g of groups) {
			els.body.append(el("div", { class: "grp", text: g.name }));
			for (const c of g.cmds) {
				els.body.append(el("div", { class: "cmd" }, el("span", { class: "k m", text: c.k }), el("span", { text: c.t })));
			}
		}
		els.foot.append(link(vdata.page, "Version page"));
	}

	function renderNotes() {
		if (!vdata) {
			els.body.append(el("p", { class: "dim", text: "No release notes have been collected for this version yet." }));
			return;
		}
		const r = vdata.latest;
		if (r) {
			els.body.append(el("p", { class: "relh" }, el("b", { text: r.version }), r.date ? el("span", { class: "dim", text: " " + r.date }) : null));
			const ul = el("ul");
			for (const it of r.items) ul.append(el("li", {}, quote(it)));
			els.body.append(ul);
		} else {
			for (const b of vdata.blurbs || []) els.body.append(el("pre", { class: "q", text: b.text.trim() }));
		}
		els.foot.append(link(vdata.page, vdata.releases > 1 ? `All ${vdata.releases} releases` : "Version page"));
	}

	// renderHistory is the game's story: its written history (summarized
	// from the sources listed under it), then the versions here, each with
	// its own description as its docs give it.
	function renderHistory() {
		if (!gdata) {
			els.body.append(el("p", { class: "dim", text: "No history has been collected for this game yet." }));
			return;
		}
		if (gdata.about) {
			for (const para of gdata.about.split(/\n\s*\n/)) els.body.append(el("p", { class: "about", text: para.replace(/\s+/g, " ").trim() }));
			if (gdata.sources && gdata.sources.length) {
				const p = el("p", { class: "dim srcs" }, "Summarized from ");
				gdata.sources.forEach((s, i) => p.append(i ? ", " : "", link(s.url, s.title || s.url)));
				els.body.append(p);
			}
		} else {
			els.body.append(el("p", { class: "dim", text: "No written history for this game yet." }));
		}
		els.body.append(el("div", { class: "grp", text: "Versions here" }));
		for (const hv of gdata.versions) {
			const cur = version && hv.id === version.id.replace(/-reg$/, "");
			const meta = [hv.year, hv.author].filter(Boolean).join(" · ");
			const head = el("span", {}, hv.page ? link(hv.page, hv.title) : el("span", { text: hv.title }),
				meta ? el("span", { class: "dim", text: " · " + meta }) : null, cur ? el("span", { class: "tag", text: "playing" }) : null);
			els.body.append(hv.blurb
				? el("details", { class: "hver" }, el("summary", {}, head), el("pre", { class: "q", text: hv.blurb.trim() }))
				: el("p", { class: "hver" }, head));
		}
	}

	function renderNow() {
		els.now.hidden = !version;
		if (!version) return;
		els.nowTitle.textContent = version.title + " ";
		const meta = [version.year, version.author].filter(Boolean).join(" · ");
		if (meta) els.nowTitle.append(el("span", { class: "dim", text: "· " + meta }));
		els.nowLinks.textContent = "";
		if (vdata) els.nowLinks.append(link(vdata.page, "Release notes"));
		if (hdata) els.nowLinks.append(link(hdata.page, hdata.name + " commands"));
	}

	function setOpen(open) {
		els.guide.hidden = !open;
		els.stage.classList.toggle("noguide", !open);
		els.show.hidden = open;
		store.set("guideOpen", open ? "1" : "0");
	}

	// keepFocus stops a click on the guide's buttons, links and command
	// text from moving focus off the terminal; the click still acts.
	function keepFocus(e) {
		if (e.target.closest("button, a, .t, summary")) e.preventDefault();
	}

	for (const b of els.guide.querySelectorAll(".tabs button")) b.addEventListener("click", () => setTab(b.dataset.tab));
	els.guide.addEventListener("mousedown", keepFocus);
	els.show.addEventListener("mousedown", keepFocus);
	els.hide.addEventListener("click", () => setOpen(false));
	els.show.addEventListener("click", () => setOpen(true));
	setOpen(store.get("guideOpen") !== "0");
	render();

	return { update };
})();
