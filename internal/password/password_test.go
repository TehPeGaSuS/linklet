package password

import "testing"

func TestPassword(t *testing.T) {
	h := Hash("correct horse")
	if !Matches(h, "correct horse") || Matches(h, "correct horsf") || Matches(h, "") {
		t.Fatal("wrong result for ", h)
	}
	if h == Hash("correct horse") {
		t.Fatal("no salt")
	}
	for _, bad := range []string{"", "x", "$argon2id$v=19$m=1,t=0,p=0$AAAA$AAAA", "$argon2id$v=19$m=64,t=1,p=1$AAAA$"} {
		if Matches(bad, "") {
			t.Errorf("%q matched", bad)
		}
	}
	if Check("short") == nil || Check("long enough") != nil {
		t.Error("length check")
	}
}
