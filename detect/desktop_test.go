package detect

import "testing"

func TestDesktopName(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"plain", "[Desktop Entry]\nName=Editor\nExec=ed\n", "Editor"},
		{"localized ignored", "[Desktop Entry]\nName[fr]=Editeur\nName=Editor\n", "Editor"},
		{"only localized", "[Desktop Entry]\nName[fr]=Editeur\n", ""},
		{"other group", "[Desktop Action x]\nName=New Window\n[Desktop Entry]\nName=Editor\n", "Editor"},
		{"other group only", "[Desktop Action x]\nName=New Window\n", ""},
		{"none", "[Desktop Entry]\nExec=ed\n", ""},
		{"spaces", "[Desktop Entry]\nName = Editor \n", "Editor"},
		{"crlf", "[Desktop Entry]\r\nName=Editor\r\n", "Editor"},
	}
	for _, c := range cases {
		if got := desktopName([]byte(c.in)); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
