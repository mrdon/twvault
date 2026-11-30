// Storage backends for MemFS (memfs.js).
//
// MemFS keeps the whole tree in memory and does every operation
// synchronously, as Go's syscall layer expects. A backend makes that tree
// durable: load() supplies the initial contents (awaited once, before the
// Go program starts), and the hooks below are called synchronously right
// after each change, so a backend can mirror the tree into OPFS or
// IndexedDB (batching or debouncing writes as it likes; changed() fires on
// every write, sync() on fsync/close).
//
// The StorageBackend interface:
//
//	async load()            -> [{path, kind: "file"|"dir", mode?, mtimeMs?, data?: Uint8Array}]
//	changed(path, node)     file created, written, truncated or re-stamped;
//	                        node.data.subarray(0, node.size) is its contents
//	sync(path, node)        the program fsync'd or closed the file: a good
//	                        moment to persist it
//	mkdir(path)             directory created
//	removed(path)           file or (empty) directory removed
//	renamed(from, to)       file or directory (with its subtree) moved
//	async flush()           persist anything pending (e.g. on pagehide)
//
// Paths are absolute and normalised ("/tw/1.03d/TWDATA.DAT").
"use strict";

// MemoryBackend keeps nothing: every page load starts from an empty disk.
class MemoryBackend {
	async load() { return []; }
	changed(path, node) {}
	sync(path, node) {}
	mkdir(path) {}
	removed(path) {}
	renamed(from, to) {}
	async flush() {}
}

globalThis.MemoryBackend = MemoryBackend;
