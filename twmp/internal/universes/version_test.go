package universes

import "testing"

// The registered path needs TW_1X_KEY (set it to test it); registering
// here would change every other test in the binary.
func TestGameVersion(t *testing.T) {
	v, err := GameVersion(Version)
	if err != nil {
		t.Fatal(err)
	}
	want := Version
	if Registered() {
		want += "-reg"
	}
	if v.ID != want {
		t.Errorf("GameVersion = %s, want %s", v.ID, want)
	}
}
