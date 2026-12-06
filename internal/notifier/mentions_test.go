package notifier

import (
	"slices"
	"testing"

	"github.com/google/uuid"
)

func TestParseMentions(t *testing.T) {
	a := uuid.MustParse("11111111-2222-3333-4444-555555555555")
	b := uuid.MustParse("aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee")

	tests := []struct {
		name string
		text string
		want []uuid.UUID
	}{
		{"none", "<p>hello</p>", nil},
		{"markdown", "hey [@Ann Lee](/profile/" + a.String() + ") look", []uuid.UUID{a}},
		{
			"tiptap html",
			`<p>hey <a target="_blank" rel="noopener noreferrer nofollow" href="/profile/` + a.String() + `">@Ann Lee</a> look</p>`,
			[]uuid.UUID{a},
		},
		{
			"mixed and deduped",
			`<a href="/profile/` + a.String() + `">@Ann</a> [@Bo](/profile/` + b.String() + `) <a class="x" href='/profile/` + a.String() + `'>@Ann</a>`,
			[]uuid.UUID{a, b},
		},
		{"other links ignored", `<a href="https://example.com/profile/` + a.String() + `">x</a>`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ParseMentions(tt.text); !slices.Equal(got, tt.want) {
				t.Errorf("ParseMentions() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDiffMentionsAcrossFormats(t *testing.T) {
	a := uuid.MustParse("11111111-2222-3333-4444-555555555555")
	b := uuid.MustParse("aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee")
	old := "[@Ann](/profile/" + a.String() + ")"
	updated := `<p><a href="/profile/` + a.String() + `">@Ann</a> <a href="/profile/` + b.String() + `">@Bo</a></p>`
	if got := DiffMentions(old, updated); !slices.Equal(got, []uuid.UUID{b}) {
		t.Errorf("DiffMentions() = %v, want [%v]", got, b)
	}
}
