// Tooltips for the helper's items: an item's "more" (the View's longer
// explanation) shown by the pointer and by keyboard focus, which a
// title attribute isn't, drawn in the skin of what it explains
// (assist.css, skin-*.css). Screen readers get the same text through
// aria-describedby.
(function () {
	"use strict";
	let tip = null, store = null, timer = 0, at = null;
	const ids = new Map(); // text -> id of its describing node

	function skinOf(node) {
		const s = node.closest("[class*='skin-']");
		const m = s && /\bskin-[a-z0-9]+\b/.exec(s.className);
		return m ? m[0] : "";
	}

	function describe(text) {
		if (!store) {
			store = document.createElement("div");
			store.hidden = true;
			document.body.append(store);
		}
		if (!ids.has(text)) {
			const d = document.createElement("span");
			d.id = "tw-tip-" + ids.size;
			d.textContent = text;
			store.append(d);
			ids.set(text, d.id);
		}
		return ids.get(text);
	}

	function show(node) {
		clearTimeout(timer);
		if (!node.isConnected || !node._twTip) return;
		if (!tip) {
			tip = document.createElement("div");
			tip.setAttribute("role", "tooltip");
			document.body.append(tip);
		}
		at = node;
		tip.className = "tw-tip " + skinOf(node);
		tip.textContent = node._twTip;
		tip.hidden = false;
		// Under the item, or over it at the window's foot; inside the
		// window's width. Set as variables: the CSP allows no style
		// attributes in the page.
		const r = node.getBoundingClientRect();
		const w = tip.offsetWidth, h = tip.offsetHeight;
		let x = Math.max(4, Math.min(r.left, innerWidth - w - 8));
		let y = r.bottom + 6 + h > innerHeight ? r.top - h - 6 : r.bottom + 6;
		// A menu's item explains itself beside the menu, not over the
		// items under it.
		if (node.closest("[role=menu]") && r.right + 8 + w < innerWidth) {
			x = node.closest("[role=menu]").getBoundingClientRect().right + 6;
			y = Math.min(r.top, innerHeight - h - 4);
		}
		tip.style.setProperty("--tip-x", Math.round(x) + "px");
		tip.style.setProperty("--tip-y", Math.round(Math.max(4, y)) + "px");
	}

	function hide(node) {
		clearTimeout(timer);
		if (tip && (!node || node === at)) { tip.hidden = true; at = null; }
	}

	// attach gives node the tooltip text (with its old title under it,
	// which it replaces); empty text takes it away. Safe to call on
	// every render.
	function attach(node, text) {
		const old = node.getAttribute("title");
		if (old) node.removeAttribute("title");
		const full = text ? text + (old ? "\n" + old : "") : "";
		if (!full) {
			if (old) node.title = old;
			if (node._twTip) { node._twTip = ""; node.removeAttribute("aria-describedby"); }
			return;
		}
		node._twTip = full;
		node.setAttribute("aria-describedby", describe(full));
		if (node._twTipOn) { if (node === at) show(node); return; }
		node._twTipOn = true;
		node.addEventListener("pointerenter", () => { clearTimeout(timer); timer = setTimeout(() => show(node), 350); });
		node.addEventListener("pointerleave", () => hide(node));
		node.addEventListener("focus", () => show(node));
		node.addEventListener("blur", () => hide(node));
		node.addEventListener("click", () => hide(node));
	}

	addEventListener("scroll", () => hide(), true);
	window.TwTip = { attach, hide };
})();
