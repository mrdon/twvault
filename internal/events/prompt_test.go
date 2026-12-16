package events

import "testing"

func TestClassifyPrompt(t *testing.T) {
	// Prompt lines from real 1.03d sessions, and 3.x's CIM prompt.
	for line, want := range map[string]string{
		"Command [TL=01:59:44] (?=Help)? ":   PromptCommand,
		"Computer command (?=Help) ?":        PromptComputer,
		"[Pause]":                            PromptPause,
		"Use (N)ew Name or (B)BS Name [B] ?": PromptMenu,
		"Enter your choice [T] ?":            PromptMenu,
		"Do you wish to (L)eave or (T)ake Colonists? [T] (Q to leave)": PromptMenu,
		"Should they be (D)efensive, (O)ffensive or Charge a (T)oll ?": PromptMenu,
		"What Alias do you want to use?":                               PromptText,
		"What do you want to name your ship? (30 letters)":             PromptText,
		"Enter message [160 chars]":                                    PromptText,
		"Which Trader ? (Full or Partial Name) -":                      PromptText,
		"Zed is what you want? (Y/N)":                                  PromptYesNo,
		"Zipper is what you want?":                                     PromptYesNo,
		"Do you mean TESTER?":                                          PromptYesNo,
		"Confirmed? (Y/N)?":                                            PromptYesNo,
		"Land on which planet <Q to abort> ?":                          PromptNumber,
		"Which sector do you want to avoid? [0 clears all voids]":      PromptNumber,
		"Which ship are you interested in (?=List) ?":                  PromptNumber,
		"Still interested ?":                                           PromptYesNo,
		"Want to buy it?":                                              PromptYesNo,
		"What sector do you want to warp this planet to? (Q to Abort)": PromptNumber,
		"All Systems Ready, shall we engage?":                          PromptYesNo,
		"Qcannon Control Type :":                                       PromptMenu,
		"What level do you want (0-100) ?":                             PromptNumber,
		"Transfer To or From the Planetary Shield System (T/F) [T]?":   PromptMenu,
		"Trade with Krell Raider's Merchant Cruiser?":                  PromptYesNo,
		"Do you wish to end your turn now and remain here?":            PromptYesNo,
		"Do you want to allow teammates to trade ships with you?":      PromptYesNo,
		"What do you want to name this ship? (30 chars)":               PromptText,
		"What sector do you wish to examine? [569]":                    PromptNumber,
		"Sysop: Is this a message FROM Tester?":                        PromptYesNo,
		"Enter your general announcement now [160 chars]":              PromptText,
		"Display Menu?": PromptYesNo,
		"I can let you have one for 30,000 credits, interested?":                PromptYesNo,
		"To which Sector [2] ?":                                                 PromptNumber,
		"What sector is the port in? [83]":                                      PromptNumber,
		"How many fighters do you want defending this sector?":                  PromptNumber,
		"How many holds of Fuel Ore do you want to buy [20]?":                   PromptPortHaggle,
		"Your offer [37] ?":                                                     PromptPortHaggle,
		"How many groups of Colonists do you want to take ([11] empty holds) ?": PromptNumber,
		"Engage the Autopilot? (Y/N/Single step/Express) [Y]":                   PromptYesNo,
		"Display Planet?":                                                       PromptYesNo,
		"<DANGER> Are you sure you want to do this?":                            PromptYesNo,
		"<Hardware Emporium> So what are you looking for (?) ?":                 PromptStardock,
		"<FedPolice> So, how can I help you Citizen? (?) ?":                     PromptStardock,
		"<Galactic Bank> So, how can I help you Citizen? (?) ?":                 PromptStardock,
		"<Tavern> So what do you want to do (?) ?":                              PromptStardock,
		"What is the destination sector?":                                       PromptNumber,
		"Option? (A,D,I,R,P,?):?":                                               PromptMenu,
		"Do you want to pay it?":                                                PromptYesNo,
		"How many credits do you want to try to embezzle ? (0 to quit)":         PromptNumber,
		"Stop in this sector (Y,N,E,I,R,S,D,P,?) (?=Help) [N] ?":                PromptMenu,
		"Which item do you wish to buy? (A,B,C,Q,?)":                            PromptMenu,
		"Which would you like? (H/D/Quit)":                                      PromptMenu,
		"Planetary Attack Command [Q]":                                          PromptMenu,
		"Please enter a destination for this probe :":                           PromptNumber,
		"How much reward do you want to offer? (You have 180,000)":              PromptNumber,
		`against?" (Enter Rank #)`:                                              PromptNumber,
		"[---------------------------------------]":                             PromptText,
		":": PromptCIM,
		// 1.03d's CIM, entered at the computer prompt: the ":" lands on
		// the prompt's line.
		"Computer command (?=Help) ? :": PromptCIM,
		"Returning to a Door.sys BBS":   PromptUnknown,
	} {
		if got := ClassifyPrompt(line); got != want {
			t.Errorf("ClassifyPrompt(%q) = %s, want %s", line, got, want)
		}
	}
}
