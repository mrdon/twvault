// The game's ending on the play page: once the work after a call ends
// and the game has a result this member hasn't seen (play.js asks the
// call's job: forwardJSON.ending), the ending plays in the call's own
// terminal, in whatever layout and skin it is in. It is drawn for
// 80x25, so play.js keeps 25 rows while it is on (TwPlayEnding.on),
// with no scrollback and no cursor. Esc skips to the final screen; any
// key or a click answers its prompts. Once it's over the page's "how
// the call ended" panel comes back, and the game page's podium opens.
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
		// The last prompt is "Press any key for the podium": answered, it
		// goes to the game page, where the podium is (the result has
		// just been recorded, so it shows) and the owner chooses.
		const done = () => {
			unkeys();
			o.setStatus("Game over");
			o.end.hidden = false;
			const game = o.url.replace(/\/ending\.json(\?.*)?$/, "");
			if (game !== o.url) location.assign(game + "#podium");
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
