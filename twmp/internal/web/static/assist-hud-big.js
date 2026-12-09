// The "hud" layout's large dialog: what is too much for the report
// strip under the terminal or the side panel opens over the play area.
// That is a question in the player's own words (an Ask with long: what
// Claude should write or answer), a script's source (Report.code, with
// buttons for the items it names: a draft's Run, Save...), or the
// model's answer (Report.markdown, rendered by assist-md.js).
(function () {
	"use strict";
	const { el, asksOf, sectionsOf, usable, reportCells, reportLinks } = window.TwHelperKit;

	// isLong: an item asks for the player's own words.
	const isLong = (it) => asksOf(it).some((a) => a.long);

	class HudBig {
		constructor(layout) {
			this.L = layout;
			this.h = layout.h;
			this.veil = el("div", "hud-veil");
			this.node = el("div", "assist-hud hud-dialog hud-big");
			this.node.setAttribute("role", "dialog");
			this.node.setAttribute("aria-modal", "true");
			this.veil.hidden = this.node.hidden = true;
			this.sig = "";
			const dismiss = () => { if (this.h.asking) this.h.cancel(); else this.h.closeReport(); };
			this.node.addEventListener("keydown", (e) => {
				if (e.key === "Escape") { e.preventDefault(); dismiss(); }
			});
			this.veil.addEventListener("click", dismiss);
		}

		mount() { document.body.append(this.veil, this.node); }
		unmount() {
			this.veil.remove();
			this.node.remove();
			this.node.replaceChildren();
			this.veil.hidden = this.node.hidden = true;
			this.sig = "";
		}

		// of is what opens large in View v, or null.
		of(v) {
			const h = this.h;
			if (h.asking) return isLong(h.asking.item) ? { ask: h.asking.item } : null;
			const r = v && v.report && h.reportOpen ? v.report : null;
			return r && (r.code || r.markdown) ? { report: r } : null;
		}

		// render draws the dialog when what it shows changes (Views come
		// several times a second, and the typing must stay); it returns
		// whether the dialog is open.
		render(v) {
			const big = this.of(v);
			const acts = big && big.report ? this.items(big.report, v) : [];
			const sig = !big ? "" : big.ask ? "ask:" + big.ask.id + "/" + big.ask.key :
				JSON.stringify(big.report) + acts.map((it) => it.id + usable(v, it)).join();
			if (sig === this.sig) return !!big;
			const was = this.sig;
			this.sig = sig;
			this.veil.hidden = this.node.hidden = !big;
			if (!big) {
				this.node.replaceChildren();
				if (was && !this.h.asking) this.h.focusTerm();
				return false;
			}
			const head = el("div", "hud-dtitle", big.ask ? big.ask.label : big.report.title || "Report");
			head.id = "hud-big-title";
			this.node.setAttribute("aria-labelledby", head.id);
			const body = el("div", "hud-dbody");
			if (big.ask) {
				if (big.ask.more) body.append(el("p", "hud-bigmore", big.ask.more));
				body.append(this.L.ask(big.ask));
				this.node.replaceChildren(head, body);
				this.L.focusAsk();
				return true;
			}
			const r = big.report;
			if (r.markdown) {
				const md = el("div", "hud-md");
				md.append(window.TwMarkdown.render(r.rows));
				body.append(md);
			} else {
				body.append(el("pre", "hud-code", reportCells(r).map((c) => c.join("  ")).join("\n")));
			}
			const links = reportLinks(r, "hud-rlinks");
			if (links) body.append(links);
			const foot = el("div", "hud-dfoot");
			for (const it of acts) {
				const b = el("button", "hud-btn", it.label);
				b.type = "button";
				b.disabled = !usable(v, it);
				b.addEventListener("click", () => this.h.choose(it));
				foot.append(b);
			}
			const close = el("button", "hud-btn hud-default", "Close");
			close.type = "button";
			close.addEventListener("click", () => this.h.closeReport());
			foot.append(close);
			this.node.replaceChildren(head, body, foot);
			close.focus();
			return true;
		}

		// items are the View's items a report names, those it still offers.
		items(r, v) {
			const ids = Array.isArray(r.items) ? r.items : [];
			const all = sectionsOf(v).flatMap((s) => s.items || []);
			return ids.map((id) => all.find((it) => it.id === id)).filter(Boolean);
		}
	}

	HudBig.isLong = isLong;
	window.TwHudBig = HudBig;
})();
