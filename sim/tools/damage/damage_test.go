package damage

import "testing"

func TestSupportedClasses(t *testing.T) {
	for _, cls := range []string{"WARLOCK", "PRIEST", "MAGE", "DRUID", "SHAMAN", "PALADIN", "WARRIOR", "ROGUE", "HUNTER"} {
		if !Supported(cls) {
			t.Errorf("expected %s to be supported for damage", cls)
		}
	}
	if Supported("UNKNOWN") {
		t.Error("expected UNKNOWN class not to be supported")
	}
}
