package fixes

// The hardware prompts' "(Max N)", at Sol (class 0) and the StarDock's
// Hardware Emporium and parts shop, and the "You can buy" column of
// the commerce report both show, are MinInt(Trunc(credits / price),
// room left). Trunc gives a LongInt in DX:AX, but only AX is pushed,
// so from 32,768 of an item (about 6 million credits of shields at
// Sol) the Max is the count's low 16 bits: wrong, often negative.
// Buying never used it: the typed count is checked against the credits
// as a Real.
//
// The fix gives MinInt (resident unit 0x5E2) a second entry, MinSat,
// that first clamps DX:AX to 32,767, and points each of these MinInt
// calls at it. The calls' segment words (their fixups) stay; only the
// offsets change. Between the Trunc and the call, each site computes
// the room left without touching DX, except the ones indexed by ship
// class: "mov ax,45; mul word [shiptype]" sets DX to 0. There it
// becomes "mov al,45; mul byte [shiptype]; nop", the same product
// (class numbers are under 256), which leaves DX alone.
const (
	ovrParts  = 0x37C23 // StarDock: parts shop, Hardware Emporium
	ovrSol    = 0x3FD46 // Sol's hardware (class 0 port)
	ovrReport = 0x4B752 // the commerce report (also ovrBusted's segment)

	exeMinInt = exeParse + 0x1EBB
)

// maxBuyPatches is the fix: MinInt's rewrite, then each call site.
func maxBuyPatches() []patch {
	ps := []patch{
		// MinInt(a, b) keeps its prologue and StackCheck call (the
		// call's segment word at +9 is an EXE relocation); its body,
		// TP's temp-variable version, is cut to "ax := a; if not (a <
		// b) then ax := b", same result. MinSat follows in the room
		// left at +0x1A:
		//
		//	push bp; mov bp,sp; mov ax,[bp+8]
		//	or dx,dx; jnz big; or ax,ax; jns ok
		//	big: mov ax,7FFFh
		//	ok: jmp MinInt's compare
		//
		// The counts are never negative (credits and prices aren't),
		// so a set DX or AX's top bit means too many to show.
		bytesAt("TW2002.EXE", exeMinInt+0xB,
			hexb("83ec02 8b4608 3b4606 7d08 8b4608 8946fe eb06 8b4606 8946fe 8b46fe 89ec 5d ca0400"),
			hexb("8b4608 3b4606 7c03 8b4606 5d ca0400"+
				"55 89e5 8b4608 0bd2 7504 0bc0 7903 b8ff7f ebe1")),
	}
	// Sites by the offset of the "push ax" after the Trunc.
	class := []struct{ ovr, at int }{
		{ovrParts, 0x6A4}, {ovrParts, 0x93E}, // fighters, shields
		{ovrParts, 0x334A}, {ovrParts, 0x3730}, // Genesis torpedoes, mines
		{ovrParts, 0x4CD8}, {ovrParts, 0x6583}, // beacons, photon missiles
		{ovrSol, 0x35C3}, {ovrSol, 0x385D}, // fighters, shields
		{ovrReport, 0xB36}, {ovrReport, 0xBD0}, // fighters, shields
	}
	for _, s := range class {
		off := s.ovr + s.at
		ps = append(ps,
			bytesAt("TW2002.OVR", off+1, hexb("b82d00 f726a532"), hexb("b02d f626a532 90")),
			bytesAt("TW2002.OVR", off+0x13, hexb("9abb1e"), hexb("9ad51e")))
	}
	// Room left as a constant minus the count aboard ("mov ax,5; sub
	// ax,[n]"): atomic detonators, Corbomite, cloaks, probes, mine
	// disruptors.
	for _, at := range []int{0x511D, 0x55A3, 0x5AA3, 0x5E9A, 0x6A95} {
		ps = append(ps, bytesAt("TW2002.OVR", ovrParts+at+9, hexb("9abb1e"), hexb("9ad51e")))
	}
	return ps
}
