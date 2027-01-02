package server

import "testing"

func TestEnvLinkIcons(t *testing.T) {
	for _, c := range []struct {
		value, want string
		wantErr     bool
	}{
		{value: ""},
		{value: "false"},
		{value: "0"},
		{value: "true", want: publicIconsURL},
		{value: " https://icons.example.com/ ", want: "https://icons.example.com"},
		{value: "http://icons.internal:8080/base", want: "http://icons.internal:8080/base"},
		{value: "yes", wantErr: true},
		{value: "icons.example.com", wantErr: true},
		{value: "javascript:alert(1)", wantErr: true},
		{value: "https://user:pass@icons.example.com", wantErr: true},
		{value: "https://icons.example.com?x=1", wantErr: true},
	} {
		t.Setenv("CANVAS_LINK_ICONS", c.value)
		got, err := envLinkIcons()
		if got != c.want || (err != nil) != c.wantErr {
			t.Errorf("CANVAS_LINK_ICONS=%q: got %q, %v", c.value, got, err)
		}
	}
}
