// Fix-ups for what the speech recognizer writes, applied to interim and
// final text before the Bridge voice (bridge-voice.js) matches or passes
// it on: a word said once but written twice is collapsed, and a few
// common mishearings of game words are put right. Keep the table short:
// every entry can also rewrite something the player really said.
(function () {
	"use strict";

	// [pattern, replacement], matched on whole words, case ignored.
	const MISHEARD = [
		[/\bfed ?com\b/gi, "FedComm"],
		[/\bfed ?space\b/gi, "FedSpace"],
		[/\bstar ?(?:talk|doc|dock|dust)\b/gi, "StarDock"],
		[/\bstardust\b/gi, "StarDock"],
		[/\bexplode\b/gi, "explore"],
		[/\bsellell\b/gi, "sell all"],
		[/\bether ?probe\b/gi, "etherprobe"],
	];

	// collapse drops a word repeated straight after itself ("holds holds"
	// is "holds"; "cancel cancel" is "cancel", still a stop).
	function collapse(text) {
		const out = [];
		let prev = "";
		for (const w of String(text || "").split(/\s+/).filter(Boolean)) {
			const key = w.toLowerCase().replace(/[^\p{L}\p{N}]+/gu, "");
			if (key && key === prev && key.length > 1) continue;
			out.push(w);
			prev = key;
		}
		return out.join(" ");
	}

	function fix(text) {
		let t = collapse(text);
		for (const [re, to] of MISHEARD) t = t.replace(re, to);
		return t;
	}

	window.TwBridgeFixup = { fix, collapse, MISHEARD };
})();
