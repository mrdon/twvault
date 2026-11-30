package dos

import "github.com/mrdon/twvault/internal/cpu"

// DOS memory control blocks live in guest memory just like real DOS, so
// programs that walk the chain see something sensible.
//
//	+0 'M' or 'Z'   +1 owner PSP (0 = free)   +3 size in paragraphs   +8 name

func (m *Machine) initMemory() {
	m.writeMCB(firstMCBSeg, 'Z', 0, memTopSeg-firstMCBSeg-1)
}

func (m *Machine) writeMCB(seg uint16, kind byte, owner, size uint16) {
	c := m.CPU
	c.Write8(seg, 0, kind)
	c.Write16(seg, 1, owner)
	c.Write16(seg, 3, size)
}

type mcb struct {
	seg, owner, size uint16
	last             bool
}

func (m *Machine) readMCB(seg uint16) (mcb, bool) {
	c := m.CPU
	k := c.Read8(seg, 0)
	if k != 'M' && k != 'Z' {
		return mcb{}, false
	}
	return mcb{seg: seg, owner: c.Read16(seg, 1), size: c.Read16(seg, 3), last: k == 'Z'}, true
}

func (m *Machine) mcbs() []mcb {
	var out []mcb
	seg := uint16(firstMCBSeg)
	for i := 0; i < 4096; i++ {
		b, ok := m.readMCB(seg)
		if !ok {
			break
		}
		out = append(out, b)
		if b.last {
			break
		}
		seg += b.size + 1
	}
	return out
}

// coalesce merges adjacent free blocks.
func (m *Machine) coalesce() {
	for {
		bs := m.mcbs()
		merged := false
		for i := 0; i+1 < len(bs); i++ {
			if bs[i].owner == 0 && bs[i+1].owner == 0 {
				kind := byte('M')
				if bs[i+1].last {
					kind = 'Z'
				}
				m.writeMCB(bs[i].seg, kind, 0, bs[i].size+bs[i+1].size+1)
				merged = true
				break
			}
		}
		if !merged {
			return
		}
	}
}

// split shrinks block b to size paragraphs, freeing the remainder.
func (m *Machine) split(b mcb, size uint16) {
	if b.size <= size+1 {
		return
	}
	kind := byte('M')
	restKind := byte('M')
	if b.last {
		restKind = 'Z'
	}
	m.writeMCB(b.seg, kind, b.owner, size)
	m.writeMCB(b.seg+size+1, restKind, 0, b.size-size-1)
}

// allocate returns the data segment of a new block, or the largest free
// block size on failure.
func (m *Machine) allocate(paras, owner uint16) (seg uint16, largest uint16, ok bool) {
	for _, b := range m.mcbs() {
		if b.owner != 0 {
			continue
		}
		if b.size >= paras {
			m.split(b, paras)
			m.CPU.Write16(b.seg, 1, owner)
			return b.seg + 1, 0, true
		}
		if b.size > largest {
			largest = b.size
		}
	}
	return 0, largest, false
}

func (m *Machine) free(seg uint16) bool {
	b, ok := m.readMCB(seg - 1)
	if !ok {
		return false
	}
	m.CPU.Write16(b.seg, 1, 0)
	m.coalesce()
	return true
}

// resize grows or shrinks a block in place. On failure it returns the
// maximum size the block could have.
func (m *Machine) resize(seg, paras uint16) (uint16, bool) {
	b, ok := m.readMCB(seg - 1)
	if !ok {
		return 0, false
	}
	if paras <= b.size {
		m.split(b, paras)
		m.coalesce()
		return 0, true
	}
	// absorb following free blocks
	max := b.size
	if !b.last {
		if next, ok := m.readMCB(b.seg + b.size + 1); ok && next.owner == 0 {
			max += next.size + 1
			if max >= paras {
				kind := byte('M')
				if next.last {
					kind = 'Z'
				}
				m.writeMCB(b.seg, kind, b.owner, max)
				nb, _ := m.readMCB(b.seg)
				m.split(nb, paras)
				return 0, true
			}
		}
	}
	return max, false
}

func (m *Machine) setMCBName(seg uint16, name string) {
	for i := 0; i < 8; i++ {
		var ch byte
		if i < len(name) {
			ch = name[i]
		}
		m.CPU.Mem[cpu.Linear(seg-1, uint16(8+i))] = ch
	}
}
