// The "hud" layout's large dialog: what is too much for the report
// strip under the terminal or the side panel opens over the play area.
// That is a question in the player's own words (an Ask with long: what
// Claude should write or answer), a script's source (Report.code, with
// buttons for the items it names: a draft's Run, Save...), or the
// model's answer (Report.markdown, rendered by assist-md.js), or a
// script's conversation with Claude (Report.chat): a chat log, each
// script folded under its reply, and a box to ask for the next change.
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
			this.chat = null; // the chat shown, kept up while a change is sent
			const dismiss = () => {
				this.chat = null;
				if (this.h.asking) this.h.cancel(); else this.h.closeReport();
			};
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
			this.chat = null;
		}

		// of is what opens large in View v, or null. A chat stays up
		// between sending a change and the helper's answer (pending): it
		// shows Claude writing then.
		of(v) {
			const h = this.h;
			if (h.asking) return isLong(h.asking.item) ? { ask: h.asking.item } : null;
			const r = v && v.report && h.reportOpen ? v.report : null;
			if (r && r.chat) this.chat = r;
			else if (!(h.pending && this.chat)) this.chat = null;
			if (!r && this.chat) return { report: this.chat, sent: true };
			return r && (r.code || r.markdown) ? { report: r } : null;
		}

		// render draws the dialog when what it shows changes (Views come
		// several times a second, and the typing must stay); it returns
		// whether the dialog is open.
		render(v) {
			const big = this.of(v);
			const acts = big && big.report ? this.items(big.report, v) : [];
			const sig = !big ? "" : big.ask ? "ask:" + big.ask.id + "/" + big.ask.key :
				JSON.stringify(big.report) + !!big.sent + acts.map((it) => it.id + usable(v, it)).join();
			if (sig === this.sig) return !!big;
			const was = this.sig;
			this.sig = sig;
			this.veil.hidden = this.node.hidden = !big;
			// A chat keeps one large size while it grows (the log scrolls
			// inside), so the dialog doesn't jump with each message.
			this.node.classList.toggle("hud-chatting", !!(big && big.report && big.report.chat));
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
			if (r.chat) {
				this.chatLog(r, big.sent, acts, v, head, body);
				return true;
			}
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

		// chatLog draws Report.chat: the messages, the reply box (the
		// report's item that asks in the player's own words: Change) and
		// buttons for its other items. sent: a change is on its way, so
		// Claude is writing and nothing can be sent.
		chatLog(r, sent, acts, v, head, body) {
			const log = el("div", "hud-chat");
			const lines = sent ? [...r.chat, { from: "claude", pending: true }] : r.chat;
			for (const m of lines) {
				// A run line says how a run of the draft ended.
				const from = m.from === "you" || m.from === "run" ? m.from : "claude";
				const msg = el("div", "hud-chatmsg hud-from-" + from + (m.failed ? " hud-failed" : ""));
				msg.append(el("div", "hud-who", { you: "You", run: "Run", claude: "Claude" }[from]));
				if (m.pending) {
					// What Claude is doing (a tool it calls), by a spinner.
					const p = el("p", "hud-mtext hud-writing");
					p.append(el("span", "hud-spin"), document.createTextNode(m.text || "Writing…"));
					msg.append(p);
				}
				else if (m.text) msg.append(el("p", "hud-mtext", m.text));
				if (m.code) {
					const fold = el("details", "hud-fold");
					const n = m.code.replace(/\n$/, "").split("\n").length;
					fold.append(el("summary", "", `Script · ${n} line${n === 1 ? "" : "s"}`), el("pre", "hud-code", m.code));
					msg.append(fold);
				}
				log.append(msg);
			}
			body.append(log);
			const reply = acts.find(isLong);
			const foot = el("div", "hud-dfoot");
			let box = null;
			if (reply) {
				const f = el("form", "hud-compose");
				box = el("textarea", "hud-long");
				box.id = "hud-compose-box";
				box.rows = 2;
				const writing = sent || lines.some((m) => m.pending);
				box.placeholder = writing ? "Claude is writing…" : "Ask for a change…";
				// A label over the box: players took the bare box for part
				// of the log, not the place to type.
				const label = el("label", "hud-clabel", "Your message to Claude");
				label.htmlFor = box.id;
				const send = el("button", "hud-btn hud-default", reply.submit || "Send");
				send.type = "submit";
				box.disabled = send.disabled = sent || !usable(v, reply);
				// Enter sends, Shift+Enter breaks the line, as in the ask box.
				box.addEventListener("keydown", (e) => {
					if (e.key === "Enter" && !e.shiftKey) { e.preventDefault(); f.requestSubmit(); }
				});
				f.addEventListener("submit", (e) => {
					e.preventDefault();
					const text = box.value.trim();
					if (text) this.h.run(reply, [text]);
				});
				f.append(label, box, send);
				foot.append(f);
			}
			for (const it of acts) {
				if (it === reply) continue;
				const b = el("button", "hud-btn", it.label);
				b.type = "button";
				b.disabled = sent || !usable(v, it);
				b.addEventListener("click", () => this.h.choose(it));
				foot.append(b);
			}
			const close = el("button", "hud-btn", "Close");
			close.type = "button";
			close.addEventListener("click", () => { this.chat = null; this.h.closeReport(); });
			foot.append(close);
			this.node.replaceChildren(head, body, foot);
			// The latest message in view; again once the skin's font has
			// loaded, since it changes the lines' heights.
			const toEnd = () => { if (log.isConnected) log.scrollTop = log.scrollHeight; };
			toEnd();
			if (document.fonts) document.fonts.ready.then(toEnd);
			(box && !box.disabled ? box : close).focus();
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
