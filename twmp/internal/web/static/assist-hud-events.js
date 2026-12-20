// One line of text for a game event (docs/events.md), for the hud's
// Events and Messages tabs (assist-hud-log.js). The server sends only
// the types it lists (web/play_events.go); this returns null for the
// rest, and for a sector already shown. important marks what goes in
// Messages too: mail, what happened to the player, and who else is in
// their sector.
(function () {
	"use strict";
	const n = (x) => Number(x).toLocaleString();
	const PRODUCT = { fuel_ore: "fuel ore", organics: "organics", equipment: "equipment" };
	const flat = (s) => String(s || "").replace(/[\u2500-\u259F]/g, "").split("\n").map((l) => l.trim()).filter(Boolean).join(" ");

	class EventText {
		constructor() { this.sector = 0; this.company = ""; }

		// lines are the {text, important} for e: none to leave it out.
		lines(e) {
			if (e.type === "sector") return this.sectorLines(e);
			const l = this.line(e);
			return l ? [l] : [];
		}

		// sectorLines: the sector the ship arrived in (a display: warps
		// alone are not where it is), and who else is there when that
		// changed.
		sectorLines(e) {
			if (!e.sector || !e.cluster) return [];
			const out = [];
			if (e.sector !== this.sector) {
				this.sector = e.sector;
				const p = e.port ? " \u00B7 " + e.port.name + ", class " + e.port.class : "";
				out.push({ text: "Sector " + e.sector + p });
			}
			const who = (e.traders || []).map((t) => t.name + (t.ship_type ? " (" + t.ship_type + ")" : "") + (t.fighters ? ", " + n(t.fighters) + " fighters" : ""));
			const f = e.fighters && e.fighters.owner !== "yours" ? n(e.fighters.count) + " " + (e.fighters.mode ? e.fighters.mode + " " : "") + "fighters of " + e.fighters.owner : "";
			if (f) who.push(f);
			const company = who.length ? "Sector " + e.sector + ": " + who.join("; ") : "";
			if (company !== this.company) {
				this.company = company;
				if (company) out.push({ text: company, important: true });
			}
			return out;
		}

		line(e) {
			switch (e.type) {
			case "msg": return { text: (e.from ? e.from + ": " : "") + flat(e.body), important: true };
			case "notice": return { text: flat(e.text) || e.kind, important: true };
			case "news": return { text: "News: " + flat(e.text) };
			case "trade": {
				const what = PRODUCT[e.product] || e.product, at = e.port ? " at " + e.port : "";
				if (e.step === "failed") return { text: "No deal on " + what + at + (e.text ? ": " + flat(e.text) : "") };
				const verb = e.side === "sell" ? "Sold " : "Bought ";
				return { text: verb + n(e.quantity) + " " + what + " for " + n(e.price) + " cr" + at };
			}
			case "buy":
				return { text: "Bought " + n(e.count) + " " + String(e.item).replace(/_/g, " ") + (e.price ? " for " + n(e.price) + " cr" : "") };
			case "deploy":
				return { text: "Left " + n(e.count) + " " + e.item + (e.mode ? " (" + e.mode + ")" : "") + (e.sector ? " in sector " + e.sector : "") };
			case "combat": {
				const who = e.who || e.port || e.planet || "fighters";
				const out = [e.lost !== undefined && "lost " + n(e.lost), e.killed !== undefined && "destroyed " + n(e.killed)].filter(Boolean);
				return { text: "Attacked " + who + (out.length ? ": " + out.join(", ") : ""), important: true };
			}
			case "encounter": {
				const who = e.who ? e.who + "'s " : "";
				const f = e.fighters !== undefined ? n(e.fighters) + " " : "";
				return { text: "Stopped by " + who + f + (e.mode ? e.mode + " " : "") + "fighters" + (e.sector ? " in sector " + e.sector : "") + (e.toll ? ", toll " + n(e.toll) + " cr" : ""), important: true };
			}
			case "course": return { text: "Course " + e.from + " \u2192 " + e.to + ", " + ((e.path || []).length - 1) + " hops" };
			case "bank":
				if (e.action === "balance") return { text: "Bank balance " + n(e.balance) + " cr" };
				return { text: (e.action === "deposit" ? "Deposited " : "Withdrew ") + n(e.amount) + " cr" };
			}
			return null;
		}
	}

	// keep takes an event's JSON from the socket (play.js): kept in
	// window.twEvents for a log made after it came (the helper starts on
	// its first view), and told to one already there as "tw-event".
	EventText.keep = (json) => {
		let e;
		try { e = JSON.parse(json); } catch { return; }
		const kept = (window.twEvents ||= []);
		kept.push(e);
		if (kept.length > 500) kept.splice(0, kept.length - 500);
		dispatchEvent(new CustomEvent("tw-event", { detail: e }));
	};

	window.TwEventText = EventText;
})();
