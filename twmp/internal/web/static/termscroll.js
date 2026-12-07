// Scrollback for an xterm.js terminal (play.js, replay.js): reading back
// with the wheel or trackpad, or Shift+PageUp/PageDown, which xterm.js
// does by itself (those keys never reach a game). While the reader is
// scrolled back, new output leaves the view where it is (xterm.js
// follows only from the bottom) and a cue over the screen's foot says
// there is more; clicking it goes down. No scrollbar: xterm.js's
// overlays the 80th column and a real one would cost the fit its width,
// so termscroll.css hides it and the cue stands in for it.
(function () {
	"use strict";

	// TwTermScroll adds the cue to box (the terminal's element) and keeps
	// it shown while term is scrolled back. text is the cue's words.
	window.TwTermScroll = function (term, box, text) {
		const more = document.createElement("button");
		more.type = "button";
		more.className = "term-more";
		more.textContent = "▼ " + text;
		more.hidden = true;
		more.addEventListener("click", () => { term.scrollToBottom(); term.focus(); });
		box.append(more);
		// pinned: the reader is at the foot, so a resize (a skin, the
		// window, the font) keeps them there; xterm.js, keeping the
		// viewport's scroll in pixels, may leave the view a few lines up.
		// Only the reader's own scrolling (just now) unpins it.
		let pinned = true, userAt = -1e9;
		const atFoot = () => { const b = term.buffer.active; return b.viewportY >= b.baseY; };
		const update = () => { more.hidden = atFoot(); };
		const reread = () => { userAt = performance.now(); requestAnimationFrame(() => { pinned = atFoot(); update(); }); };
		term.onScroll(() => {
			if (pinned && !atFoot() && performance.now() - userAt > 400) term.scrollToBottom();
			update();
		});
		term.onWriteParsed(() => { if (atFoot()) pinned = true; update(); });
		term.onData(() => { pinned = true; });
		term.onResize(() => { if (pinned) term.scrollToBottom(); update(); });
		box.addEventListener("keydown", (e) => { if (e.shiftKey && /^Page/.test(e.key)) reread(); }, true);
		box.addEventListener("touchmove", reread, { passive: true });
		more.addEventListener("click", () => { pinned = true; });
		const vp = box.querySelector(".xterm-viewport");
		if (vp) vp.addEventListener("scroll", () => {
			if (pinned && !atFoot() && performance.now() - userAt > 400) term.scrollToBottom();
			update();
		}, { passive: true });
		// The wheel over the screen is the screen's: at the top or foot
		// of what it keeps it would scroll the page instead, moving the
		// screen out from under the pointer.
		box.addEventListener("wheel", (e) => {
			const b = term.buffer.active;
			if ((e.deltaY < 0 && b.viewportY <= 0) || (e.deltaY > 0 && b.viewportY >= b.baseY)) e.preventDefault();
			reread();
		}, { passive: false });
		// page reads back (n < 0) or on a page, for keys the page takes.
		return { update, page: (n) => { term.scrollPages(n); reread(); } };
	};
})();
