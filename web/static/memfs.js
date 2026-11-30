// MemFS is an in-memory filesystem with the callback-style shape of
// Node's fs module, which is what Go's syscall package calls on js/wasm
// (see $(go env GOROOT)/src/syscall/fs_js.go). Installing it as
// globalThis.fs before the Go program starts lets the os package — and so
// the emulator and game installer — run unchanged in the browser.
//
// The tree lives in memory and every operation completes synchronously
// (the callback runs before the call returns, as Go's own fallback stub
// does). Persistence is delegated to a StorageBackend (fsbackend.js),
// which is told about every change and can populate the tree at startup.
"use strict";

(() => {
	const S_IFDIR = 0o040000;
	const S_IFREG = 0o100000;
	const S_IFCHR = 0o020000;

	// Node's Linux open(2) flag values; Go reads them from fs.constants.
	const constants = {
		O_RDONLY: 0, O_WRONLY: 1, O_RDWR: 2, O_CREAT: 0o100, O_EXCL: 0o200,
		O_TRUNC: 0o1000, O_APPEND: 0o2000, O_DIRECTORY: 0o200000,
	};

	function fsError(code, syscall, path) {
		const err = new Error(`${code}: ${syscall} ${path ?? ""}`);
		err.code = code;
		return err;
	}

	let nextIno = 1;

	function newNode(kind, mode, data) {
		const now = Date.now();
		const n = { kind, mode: mode & 0o7777, ino: nextIno++, atimeMs: now, mtimeMs: now, ctimeMs: now };
		if (kind === "dir") n.children = new Map();
		if (kind === "file") { n.data = data ?? new Uint8Array(0); n.size = n.data.length; }
		return n;
	}

	// Line-buffered writer to the browser console, for fds 1/2 and /dev/console.
	function consoleSink(log) {
		const dec = new TextDecoder("utf-8");
		let buf = "";
		return (bytes) => {
			buf += dec.decode(bytes, { stream: true });
			const nl = buf.lastIndexOf("\n");
			if (nl >= 0) { log(buf.slice(0, nl)); buf = buf.slice(nl + 1); }
		};
	}

	class MemFS {
		constructor(backend) {
			this.constants = constants;
			this.backend = backend;
			this.root = newNode("dir", 0o755);
			this.cwd = "/";
			this.fds = new Map();
			this.nextFd = 3;
			const out = consoleSink((s) => console.log(s));
			const err = consoleSink((s) => console.warn(s));
			this.stdio = { 1: out, 2: err };
			this.devices = new Map([["/dev/console", consoleSink((s) => console.debug(s))]]);
		}

		// load fills the tree from the backend before Go starts.
		async load() {
			const entries = await this.backend.load();
			for (const e of entries) {
				const { parent, name } = this._parent(e.path, true);
				const n = newNode(e.kind, e.mode ?? (e.kind === "dir" ? 0o755 : 0o644), e.data);
				if (e.mtimeMs) n.mtimeMs = e.mtimeMs;
				if (!parent.children.has(name)) parent.children.set(name, n);
			}
		}

		// ---- path helpers ----

		_split(p) {
			if (typeof p !== "string" || p === "") throw fsError("EINVAL", "path", p);
			const abs = p.startsWith("/") ? p : this.cwd.replace(/\/$/, "") + "/" + p;
			const parts = [];
			for (const seg of abs.split("/")) {
				if (seg === "" || seg === ".") continue;
				if (seg === "..") parts.pop(); else parts.push(seg);
			}
			return parts;
		}

		norm(p) { return "/" + this._split(p).join("/"); }

		_lookup(p, syscall) {
			let n = this.root;
			for (const seg of this._split(p)) {
				if (n.kind !== "dir") throw fsError("ENOTDIR", syscall, p);
				n = n.children.get(seg);
				if (!n) throw fsError("ENOENT", syscall, p);
			}
			return n;
		}

		// _parent returns the directory holding p and p's last element;
		// mkdirs creates missing parents (used when loading).
		_parent(p, mkdirs, syscall = "open") {
			const parts = this._split(p);
			if (parts.length === 0) throw fsError("EBUSY", syscall, p);
			const name = parts.pop();
			let n = this.root;
			for (const seg of parts) {
				let c = n.children.get(seg);
				if (!c && mkdirs) { c = newNode("dir", 0o755); n.children.set(seg, c); }
				if (!c) throw fsError("ENOENT", syscall, p);
				if (c.kind !== "dir") throw fsError("ENOTDIR", syscall, p);
				n = c;
			}
			return { parent: n, name };
		}

		_fd(fd, syscall) {
			const f = this.fds.get(fd);
			if (!f) throw fsError("EBADF", syscall, String(fd));
			return f;
		}

		_stat(n) {
			const type = n.kind === "dir" ? S_IFDIR : n.kind === "dev" ? S_IFCHR : S_IFREG;
			const size = n.kind === "file" ? n.size : 0;
			return {
				dev: 1, ino: n.ino, mode: type | n.mode, nlink: 1, uid: 0, gid: 0, rdev: 0,
				size, blksize: 4096, blocks: Math.ceil(size / 512),
				atimeMs: n.atimeMs, mtimeMs: n.mtimeMs, ctimeMs: n.ctimeMs,
				isDirectory() { return n.kind === "dir"; },
				isFile() { return n.kind === "file"; },
			};
		}

		_touch(n) { n.mtimeMs = n.ctimeMs = Date.now(); }

		// ---- file data ----

		_resize(n, size) {
			if (size > n.data.length) {
				const grown = new Uint8Array(Math.max(size, n.data.length * 2, 256));
				grown.set(n.data.subarray(0, n.size));
				n.data = grown;
			} else if (size < n.size) {
				n.data.fill(0, size, n.size);
			}
			n.size = size;
		}

		_changed(f) {
			this._touch(f.node);
			this.backend.changed(f.path, f.node);
		}

		// ---- the Node fs API (sync cores; callback wrappers below) ----

		openSync(path, flags, mode) {
			const p = this.norm(path);
			if (this.devices.has(p)) {
				const fd = this.nextFd++;
				this.fds.set(fd, { path: p, node: { kind: "dev", mode: 0o666, ino: 0 }, dev: this.devices.get(p), pos: 0, flags });
				return fd;
			}
			const acc = flags & 3;
			let n;
			try {
				n = this._lookup(p, "open");
				if ((flags & constants.O_CREAT) && (flags & constants.O_EXCL)) throw fsError("EEXIST", "open", path);
				if (n.kind === "dir" && acc !== constants.O_RDONLY) throw fsError("EISDIR", "open", path);
			} catch (e) {
				if (e.code !== "ENOENT" || !(flags & constants.O_CREAT)) throw e;
				const { parent, name } = this._parent(p, false);
				n = newNode("file", mode ?? 0o644);
				parent.children.set(name, n);
				this.backend.changed(p, n);
			}
			if ((flags & constants.O_DIRECTORY) && n.kind !== "dir") throw fsError("ENOTDIR", "open", path);
			const fd = this.nextFd++;
			const f = { path: p, node: n, pos: 0, flags };
			this.fds.set(fd, f);
			if ((flags & constants.O_TRUNC) && n.kind === "file" && acc !== constants.O_RDONLY && n.size > 0) {
				this._resize(n, 0);
				this._changed(f);
			}
			return fd;
		}

		closeSync(fd) {
			const f = this._fd(fd, "close");
			this.fds.delete(fd);
			if (f.node.kind === "file") this.backend.sync(f.path, f.node);
		}

		readSync(fd, buf, offset, length, position) {
			const f = this._fd(fd, "read");
			const n = f.node;
			if (n.kind === "dir") throw fsError("EISDIR", "read", f.path);
			if (n.kind === "dev") return 0;
			const at = position ?? f.pos;
			const count = Math.max(0, Math.min(length, n.size - at));
			buf.set(n.data.subarray(at, at + count), offset);
			if (position == null) f.pos += count;
			return count;
		}

		writeSync(fd, buf, offset = 0, length = buf.length, position = null) {
			const src = buf.subarray(offset, offset + length);
			if (this.stdio[fd]) { this.stdio[fd](src); return length; }
			const f = this._fd(fd, "write");
			if (f.dev) { f.dev(src); return length; }
			if ((f.flags & 3) === constants.O_RDONLY) throw fsError("EBADF", "write", f.path);
			const n = f.node;
			let at = position ?? f.pos;
			if (f.flags & constants.O_APPEND) at = n.size;
			if (at + length > n.size) this._resize(n, at + length);
			n.data.set(src, at);
			if (position == null) f.pos = at + length;
			this._changed(f);
			return length;
		}

		fstatSync(fd) {
			if (fd <= 2) return this._stat({ kind: "dev", mode: 0o666, ino: 0, atimeMs: 0, mtimeMs: 0, ctimeMs: 0 });
			return this._stat(this._fd(fd, "fstat").node);
		}

		statSync(path) {
			const p = this.norm(path);
			if (this.devices.has(p)) return this._stat({ kind: "dev", mode: 0o666, ino: 0, atimeMs: 0, mtimeMs: 0, ctimeMs: 0 });
			return this._stat(this._lookup(p, "stat"));
		}

		mkdirSync(path, mode) {
			const p = this.norm(path);
			const { parent, name } = this._parent(p, false, "mkdir");
			if (parent.children.has(name)) throw fsError("EEXIST", "mkdir", path);
			parent.children.set(name, newNode("dir", mode ?? 0o755));
			this._touch(parent);
			this.backend.mkdir(p);
		}

		readdirSync(path) {
			const n = this._lookup(path, "readdir");
			if (n.kind !== "dir") throw fsError("ENOTDIR", "readdir", path);
			return [...n.children.keys()];
		}

		unlinkSync(path) {
			const p = this.norm(path);
			const { parent, name } = this._parent(p, false, "unlink");
			const n = parent.children.get(name);
			if (!n) throw fsError("ENOENT", "unlink", path);
			if (n.kind === "dir") throw fsError("EISDIR", "unlink", path);
			parent.children.delete(name);
			this._touch(parent);
			this.backend.removed(p);
		}

		rmdirSync(path) {
			const p = this.norm(path);
			const { parent, name } = this._parent(p, false, "rmdir");
			const n = parent.children.get(name);
			if (!n) throw fsError("ENOENT", "rmdir", path);
			if (n.kind !== "dir") throw fsError("ENOTDIR", "rmdir", path);
			if (n.children.size > 0) throw fsError("ENOTEMPTY", "rmdir", path);
			parent.children.delete(name);
			this._touch(parent);
			this.backend.removed(p);
		}

		renameSync(from, to) {
			const pf = this.norm(from), pt = this.norm(to);
			const a = this._parent(pf, false, "rename");
			const n = a.parent.children.get(a.name);
			if (!n) throw fsError("ENOENT", "rename", from);
			if (pf === pt) return;
			if (n.kind === "dir" && (pt + "/").startsWith(pf + "/")) throw fsError("EINVAL", "rename", to);
			const b = this._parent(pt, false, "rename");
			const old = b.parent.children.get(b.name);
			if (old) {
				if (old.kind === "dir" && n.kind !== "dir") throw fsError("EISDIR", "rename", to);
				if (old.kind !== "dir" && n.kind === "dir") throw fsError("ENOTDIR", "rename", to);
				if (old.kind === "dir" && old.children.size > 0) throw fsError("ENOTEMPTY", "rename", to);
			}
			a.parent.children.delete(a.name);
			b.parent.children.set(b.name, n);
			for (const f of this.fds.values()) {
				if (f.path === pf) f.path = pt;
				else if (f.path.startsWith(pf + "/")) f.path = pt + f.path.slice(pf.length);
			}
			this._touch(a.parent);
			this._touch(b.parent);
			this.backend.renamed(pf, pt);
		}

		ftruncateSync(fd, len) {
			const f = this._fd(fd, "ftruncate");
			if (f.node.kind !== "file") throw fsError("EINVAL", "ftruncate", f.path);
			this._resize(f.node, len);
			this._changed(f);
		}

		truncateSync(path, len) {
			const fd = this.openSync(path, constants.O_WRONLY);
			try { this.ftruncateSync(fd, len); } finally { this.closeSync(fd); }
		}

		fsyncSync(fd) {
			if (fd <= 2) return;
			const f = this._fd(fd, "fsync");
			if (f.node.kind === "file") this.backend.sync(f.path, f.node);
		}

		utimesSync(path, atime, mtime) {
			const p = this.norm(path);
			const n = this._lookup(p, "utimes");
			n.atimeMs = atime * 1000;
			n.mtimeMs = mtime * 1000;
			this.backend.changed(p, n);
		}

		chmodSync(path, mode) {
			const p = this.norm(path);
			this._lookup(p, "chmod").mode = mode & 0o7777;
			this.backend.changed(p, this._lookup(p, "chmod"));
		}

		fchmodSync(fd, mode) {
			const f = this._fd(fd, "fchmod");
			f.node.mode = mode & 0o7777;
			this.backend.changed(f.path, f.node);
		}
	}

	// Callback wrappers in Node's signatures. Errors thrown by the sync
	// cores become the callback's first argument, which Go maps to an
	// errno by its code.
	const wrap = (sync) => function (...args) {
		const cb = args.pop();
		let res;
		try { res = sync.apply(this, args); } catch (e) { cb(e.code ? e : fsError("EIO", "", String(e))); return; }
		cb(null, res);
	};
	const enosys = (name) => function (...args) { args.pop()(fsError("ENOSYS", name)); };
	const noop = function (...args) { args.pop()(null); };

	Object.assign(MemFS.prototype, {
		open: wrap(MemFS.prototype.openSync),
		close: wrap(MemFS.prototype.closeSync),
		read: wrap(MemFS.prototype.readSync),
		write: wrap(MemFS.prototype.writeSync),
		fstat: wrap(MemFS.prototype.fstatSync),
		stat: wrap(MemFS.prototype.statSync),
		lstat: wrap(MemFS.prototype.statSync), // no symlinks
		mkdir: wrap(MemFS.prototype.mkdirSync),
		readdir: wrap(MemFS.prototype.readdirSync),
		unlink: wrap(MemFS.prototype.unlinkSync),
		rmdir: wrap(MemFS.prototype.rmdirSync),
		rename: wrap(MemFS.prototype.renameSync),
		ftruncate: wrap(MemFS.prototype.ftruncateSync),
		truncate: wrap(MemFS.prototype.truncateSync),
		fsync: wrap(MemFS.prototype.fsyncSync),
		utimes: wrap(MemFS.prototype.utimesSync),
		chmod: wrap(MemFS.prototype.chmodSync),
		fchmod: wrap(MemFS.prototype.fchmodSync),
		chown: noop, fchown: noop, lchown: noop,
		link: enosys("link"), symlink: enosys("symlink"), readlink: enosys("readlink"),
	});

	// installMemFS makes fs the filesystem Go sees, plus the process.cwd /
	// chdir that relative paths and os.Getwd need. Call it after loading
	// wasm_exec.js (which only stubs these when absent) and before go.run.
	function installMemFS(fs) {
		globalThis.fs = fs;
		const proc = globalThis.process;
		proc.cwd = () => fs.cwd;
		proc.chdir = (p) => {
			if (fs._lookup(p, "chdir").kind !== "dir") throw fsError("ENOTDIR", "chdir", p);
			fs.cwd = fs.norm(p);
		};
		globalThis.path.resolve = (...segs) => fs.norm(segs.join("/"));
	}

	globalThis.MemFS = MemFS;
	globalThis.installMemFS = installMemFS;
})();
