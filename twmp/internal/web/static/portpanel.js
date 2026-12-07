// The port panel beside the terminal: what the player knows of the port
// in the ship's sector, and how old it is. The built-in helper's View
// carries it as `port` (twmp/internal/assist/port.go, from the player's
// own events only); play.js hands each View's port here, and this file
// only draws it. Hidden while the helper layout is Off (twmp.css).
(function () {
	"use strict";

	function el(tag, cls, text) {
		const e = document.createElement(tag);
		if (cls) e.className = cls;
		if (text !== undefined) e.textContent = text;
		return e;
	}

	class PortPanel {
		constructor(root, area) {
			this.root = root;
			this.area = area;
			this.title = root.querySelector(".ptitle");
			this.body = root.querySelector(".portbody");
			this.shown = false;
		}

		// show draws a View's port; none (null or absent) is a sector
		// without one.
		show(port) {
			if (!this.shown) {
				// The column is there from the first View on, port or not,
				// so moving never resizes the terminal.
				this.shown = true;
				this.root.hidden = false;
				this.area.classList.add("withport");
				requestAnimationFrame(() => window.dispatchEvent(new Event("resize"))); // play.js refits the terminal
			}
			this.root.classList.toggle("empty", !port);
			if (!port) {
				this.title.textContent = "No port";
				this.body.replaceChildren();
				return;
			}
			this.title.textContent = port.name || "Port";
			const out = [el("p", "portclass", "Class " + port.class + (port.kind ? " · " + port.kind : ""))];
			if (port.trades) out.push(el("p", "porttrades", port.trades));
			const products = Array.isArray(port.products) ? port.products : [];
			if (products.length) {
				const dl = el("dl", "facts portgoods");
				for (const p of products) dl.append(el("dt", "", p.product), el("dd", "", PortPanel.line(p)));
				out.push(dl);
			}
			if (port.seen) out.push(el("p", "portseen", port.seen));
			this.body.replaceChildren(...out);
		}
	}

	// line is a product's state in words: "Buying 1,230 · 84%".
	PortPanel.line = (p) => p.status + " " + Number(p.amount).toLocaleString() + " · " + p.percent + "%";

	window.TwPortPanel = PortPanel;
})();
