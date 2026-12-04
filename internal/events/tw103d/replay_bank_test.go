package tw103d

import "testing"

// The Galactic Bank, replayed on a session at the StarDock: a deposit,
// the balance, "all" each way (a deposit of all the credits aboard,
// under the account's 100,000 limit), and a withdrawal the account
// cannot cover.
func TestReplayBank(t *testing.T) {
	for _, c := range []struct {
		start int64
		args  string
		ok    bool
	}{
		{8, `{"deposit":1000}`, true},
		{16, `{}`, true},
		{23, `{"deposit":"all"}`, true},
		{31, `{"withdraw":"all"}`, true},
		{39, `{"withdraw":5000}`, false},
	} {
		d := replay(t, "103d_bank_action.jsonl", c.start, "bank", c.args)
		if d.OK != c.ok {
			t.Errorf("bank %s: %+v", c.args, d)
		}
	}
}

// "all" deposits no more than the account has room for.
func TestBankAllCapped(t *testing.T) {
	b := &bank{op: "d", n: most, balance: 40000}
	if k := b.count("How many credits do you want to deposit? (900,000)"); k != "60000\r" {
		t.Errorf("deposit all = %q", k)
	}
}
