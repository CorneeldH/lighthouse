package questionright

import "testing"

func TestParseSettingsDefaultsToAsk(t *testing.T) {
	s, err := ParseSettings([]byte("[project]\nname = \"x\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []Kind{KindTechnical, KindInteraction, KindModel} {
		if got := s.Effective(k); got != RightAsk {
			t.Errorf("Effective(%s) = %s, want ask", k, got)
		}
	}
}

func TestParseSettingsSelf(t *testing.T) {
	s, err := ParseSettings([]byte("[question_rights]\ntechnical = \"self\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Effective(KindTechnical); got != RightSelf {
		t.Errorf("technical = %s, want self", got)
	}
	if got := s.Effective(KindModel); got != RightAsk {
		t.Errorf("model = %s, want ask", got)
	}
}

func TestParseSettingsBadValueFallsBackToAskKeepsOthers(t *testing.T) {
	s, err := ParseSettings([]byte("[question_rights]\ntechnical = \"maybe\"\nmodel = \"self\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if s.Errs[KindTechnical] == nil {
		t.Error("want an error for technical")
	}
	if got := s.Effective(KindTechnical); got != RightAsk {
		t.Errorf("technical = %s, want ask", got)
	}
	if got := s.Effective(KindModel); got != RightSelf {
		t.Errorf("model = %s, want self", got)
	}
}

func TestParseSettingsUnknownKindIsErr(t *testing.T) {
	s, err := ParseSettings([]byte("[question_rights]\nbogus = \"self\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if s.Errs["bogus"] == nil {
		t.Error("want an error for unknown kind bogus")
	}
	if len(s.Rights) != 0 {
		t.Errorf("Rights = %v, want empty", s.Rights)
	}
}
