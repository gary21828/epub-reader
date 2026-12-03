package epub

import "testing"

func TestHTMLToText(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"paragraphs", "<p>Hello</p><p>World</p>", "Hello\n\nWorld"},
		{"inline", "<p>Hello <b>world</b></p>", "Hello world"},
		{"linebreak", "<p>Hello<br/>World</p>", "Hello\n\nWorld"},
		{"list", "<ul><li>One</li><li>Two</li></ul>", "One\n\nTwo"},
		{"entities", "<p>A &amp; B</p>", "A & B"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := htmlToText(tc.in); got != tc.want {
				t.Fatalf("htmlToText(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
