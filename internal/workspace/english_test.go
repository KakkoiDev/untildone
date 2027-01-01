package workspace

import "testing"

// What a command of the model or a check says is read here, and on Linux cat and bash speak the language of the person.
func TestCommandsSpeakEnglishAndKeepTheLettersOfThePerson(t *testing.T) {
	const show = `echo "$LC_ALL|$LC_MESSAGES|$LANG|$LC_CTYPE|$LANGUAGE"`
	for _, c := range []struct {
		all, messages, lang, named string
		own                        bool
		want                       string
	}{
		{"", "", "de_DE.UTF-8", "", false, "|C|de_DE.UTF-8||"},
		{"ja_JP.UTF-8", "", "", "", false, "|C|ja_JP.UTF-8|ja_JP.UTF-8|"},
		{"", "fr_FR.UTF-8", "en_US.UTF-8", "", false, "|C|en_US.UTF-8||"},
		{"", "", "en_US.UTF-8", "", false, "||en_US.UTF-8||de"},
		{"", "", "de_DE.UTF-8", "say hello in the language of LANG", false, "||de_DE.UTF-8||de"},
		{"", "", "de_DE.UTF-8", "", true, "||de_DE.UTF-8||de"},
	} {
		for name, value := range map[string]string{"LC_ALL": c.all, "LC_MESSAGES": c.messages, "LANG": c.lang, "LC_CTYPE": "", "LANGUAGE": "de"} {
			t.Setenv(name, value)
		}
		s := newSpace(t, ":")
		s.Named, s.OwnWords = c.named, c.own
		if _, got := s.Run(show, 30, false); got != c.want {
			t.Errorf("%+v: %q", c, got)
		}
	}
}
