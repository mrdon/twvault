// The game's ending on the play page: once the work after a call ends
// and the game has a result this member hasn't seen (play.js asks the
// call's job: forwardJSON.ending), the ending plays in the call's own
// terminal, in whatever layout and skin it is in. It is drawn for
// 80x25, so play.js keeps 25 rows while it is on (TwPlayEnding.on),
// with no scrollback and no cursor. Esc skips to the final screen; any
// key or a click answers its prompts. The page's "how the call ended"
// panel comes back once it's over.
(function () {
	"use strict";

	function playEnding(o) {
		if (playEnding.on) return;
		playEnding.on = true;
		const term = o.term;
		term.options.scrollback = 0;
		term.options.cursorBlink = false;
		o.refit();
		const player = window.TwChunks.Player(term);
		const unkeys = window.TwChunks.keys(player, o.root);
		const done = () => {
			unkeys();
			o.setStatus("Game over");
			o.end.hidden = false;
		};
		player.onWait = (on) => o.setStatus(on ? "Press any key (Esc skips)" : "The ending");
		player.onEnd = done;
		window.TwChunks.fetchMovie(o.url).then((m) => {
			o.end.hidden = true;
			o.root.scrollIntoView({ block: "nearest" });
			o.setStatus("The ending");
			player.load(m);
			player.play();
		}, () => { playEnding.on = false; unkeys(); o.refit(); });
	}
	playEnding.on = false;
	window.TwPlayEnding = playEnding;
})();
