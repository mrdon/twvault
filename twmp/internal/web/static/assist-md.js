// A small Markdown renderer for the model's answers (Report.markdown):
// headings, bullet and numbered lists, paragraphs, **bold**, *italics*
// and `code`. It builds DOM nodes with textContent only, never HTML,
// so nothing in an answer can run or style the page. plain() strips the
// same marks for a front end that shows plain text (the classic box).
(function () {
	"use strict";

	function el(tag, cls, text) {
		const e = document.createElement(tag);
		if (cls) e.className = cls;
		if (text !== undefined) e.textContent = text;
		return e;
	}

	// INLINE finds the next inline mark: `code`, **bold**, *italics*
	// or _italics_.
	const INLINE = /`([^`]+)`|\*\*([^*]+)\*\*|\*([^*\s][^*]*)\*|\b_([^_]+)_\b/;

	// inline appends a line's text to parent, marks as elements.
	function inline(parent, text) {
		let rest = String(text);
		for (let m = INLINE.exec(rest); m; m = INLINE.exec(rest)) {
			if (m.index) parent.append(rest.slice(0, m.index));
			if (m[1] !== undefined) parent.append(el("code", "", m[1]));
			else if (m[2] !== undefined) parent.append(el("strong", "", m[2]));
			else parent.append(el("em", "", m[3] !== undefined ? m[3] : m[4]));
			rest = rest.slice(m.index + m[0].length);
		}
		if (rest) parent.append(rest);
		return parent;
	}

	// render turns the answer's lines (a Report's rows, each perhaps
	// several lines) into a fragment.
	function render(rows) {
		const out = document.createDocumentFragment();
		const lines = (Array.isArray(rows) ? rows : []).flatMap((r) => String(r).split("\n"));
		let list = null; // the open <ul> or <ol>
		let para = null; // the open <p>
		const close = () => { list = null; para = null; };
		for (const raw of lines) {
			const line = raw.trimEnd();
			let m;
			if (!line.trim()) { close(); continue; }
			if ((m = /^\s*(#{1,6})\s+(.*)$/.exec(line))) {
				close();
				out.append(inline(el("div", "md-h md-h" + m[1].length), m[2]));
			} else if ((m = /^\s*[-*+]\s+(.*)$/.exec(line)) || (m = /^\s*\d+[.)]\s+(.*)$/.exec(line))) {
				const tag = /^\s*\d/.test(line) ? "ol" : "ul";
				if (!list || list.tagName.toLowerCase() !== tag) {
					list = el(tag, "md-list");
					out.append(list);
				}
				para = null;
				list.append(inline(el("li"), m[1]));
			} else if (para) {
				para.append(" ");
				inline(para, line.trim());
			} else {
				list = null;
				para = inline(el("p", "md-p"), line.trim());
				out.append(para);
			}
		}
		return out;
	}

	// plain is one line with its marks taken off.
	function plain(line) {
		return String(line)
			.replace(/^\s*#{1,6}\s+/, "")
			.replace(/^(\s*)[-*+]\s+/, "$1• ")
			.replace(/`([^`]+)`/g, "$1")
			.replace(/\*\*([^*]+)\*\*/g, "$1")
			.replace(/\*([^*\s][^*]*)\*/g, "$1")
			.replace(/\b_([^_]+)_\b/g, "$1");
	}

	window.TwMarkdown = { render, plain };
})();
