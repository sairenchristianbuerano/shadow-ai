package endpoint

import "testing"

func TestReadOwnerAddress(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"subsection ignored", map[string]string{"home/dana/.gitconfig": "[user]\n\temail = Dana@Corp.Test\n[user \"x\"]\n\temail = other@corp.test\n"}, "dana@corp.test"},
		{"not an address", map[string]string{"home/dana/.gitconfig": "[user]\n\temail = not-an-address\n"}, ""},
		{"xdg file", map[string]string{"home/dana/.config/git/config": "[user]\n\temail = \"dana@corp.test\" # work\n"}, "dana@corp.test"},
		{"none", map[string]string{"home/dana/": ""}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			env, root := testEnv(t, "linux")
			writeTree(t, root, c.files)
			s := newTestScanner(t, env)
			s.fs.Account("dana", env.Current.Path)
			got, looked := readOwnerAddress(s, env.Current)
			if got != c.want {
				t.Errorf("got %q want %q", got, c.want)
			}
			if !looked {
				t.Error("a missing file still counts as looked")
			}
		})
	}
}
