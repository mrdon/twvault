// The game runs here, off the page's main thread: the emulator is a tight
// CPU loop that only yields while the game waits for input, so the page
// stays responsive however busy it is. (OPFS's synchronous file handles,
// which a persistent storage backend will want, are also worker-only.)
//
// Messages in:  {type: "init", assets, debug, regKeys} {type: "start", id, name, newUniverse, nextDay, helper, mods}
//               {type: "input", data: Uint8Array} {type: "hangup"}
// Messages out: {type: "ready", versions} {type: "output", data: string}
//               {type: "status", text} {type: "exit", error} {type: "fatal", error}
"use strict";

let started = false;

self.onmessage = (e) => {
	const m = e.data;
	switch (m.type) {
	case "init":
		init(m).catch((err) => postMessage({ type: "fatal", error: String(err && err.stack || err) }));
		break;
	case "start": {
		const err = self.tw.start(m.id, m.name, {
			output: (data) => postMessage({ type: "output", data }),
			status: (text) => postMessage({ type: "status", text }),
			exit: (error) => postMessage({ type: "exit", error }),
		}, { newUniverse: !!m.newUniverse, nextDay: !!m.nextDay, helper: m.helper || "", mods: m.mods || [] });
		if (err) postMessage({ type: "exit", error: err });
		break;
	}
	case "input":
		self.tw.input(m.data);
		break;
	case "hangup":
		self.tw.hangup();
		break;
	}
};

async function init({ assets, debug, regKeys }) {
	if (started) return;
	started = true;
	importScripts(assets["wasm_exec.js"], assets["fsbackend.js"], assets["memfs.js"]);
	const fs = new MemFS(new MemoryBackend());
	await fs.load();
	installMemFS(fs);
	self.twConfig = { archiveBase: "/archives/", seedBase: "/seeds/", debug: !!debug, regKeys: regKeys || {} };
	self.twReady = () => postMessage({ type: "ready", versions: self.tw.versions() });
	const go = new Go();
	const { instance } = await WebAssembly.instantiateStreaming(fetch(assets["tw.wasm"]), go.importObject);
	go.run(instance).then(() => postMessage({ type: "fatal", error: "the game engine stopped" }));
}
