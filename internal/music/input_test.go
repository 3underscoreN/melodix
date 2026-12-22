package music

import (
	"errors"
	"testing"
)

func TestParseInput(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		in      string
		want    Input
		wantErr error
	}{
		{
			name: "title with words",
			in:   "3 doors down",
			want: Input{Kind: InputQuery, Query: "3 doors down"},
		},
		{
			name: "numeric query",
			in:   "42",
			want: Input{Kind: InputQuery, Query: "42"},
		},
		{
			name: "two urls",
			in:   "https://a.com/foo https://b.com/bar",
			want: Input{Kind: InputURLs, URLs: []string{"https://a.com/foo", "https://b.com/bar"}},
		},
		{
			name: "one url inside text",
			in:   "check this https://a.com",
			want: Input{Kind: InputURLs, URLs: []string{"https://a.com"}},
		},
		{
			name: "bilibili share text",
			in: "【i石乐tv….】 https://www.bilibili.com/video/BV1RDsA6wEE6/" +
				"?share_source=copy_web&vd_source=0e26c629c3583423249d0867bf098cb5",
			want: Input{Kind: InputURLs, URLs: []string{
				"https://www.bilibili.com/video/BV1RDsA6wEE6/" +
					"?share_source=copy_web&vd_source=0e26c629c3583423249d0867bf098cb5",
			}},
		},
		{
			name: "b23 link with trailing punctuation",
			in:   "【title】 https://b23.tv/4EF5qKM。",
			want: Input{Kind: InputURLs, URLs: []string{"https://b23.tv/4EF5qKM"}},
		},
		{
			name: "single url only",
			in:   "https://youtu.be/abc",
			want: Input{Kind: InputURLs, URLs: []string{"https://youtu.be/abc"}},
		},
		{
			name:    "empty",
			in:      "   ",
			wantErr: errors.New(""),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := ParseInput(tc.in)
			if tc.wantErr != nil {
				if err == nil {
					t.Fatalf("want error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseInput: %v", err)
			}
			if got.Kind != tc.want.Kind {
				t.Errorf("Kind: got %v want %v", got.Kind, tc.want.Kind)
			}
			if len(got.URLs) != len(tc.want.URLs) {
				t.Fatalf("URLs: got %v want %v", got.URLs, tc.want.URLs)
			}
			for i := range tc.want.URLs {
				if got.URLs[i] != tc.want.URLs[i] {
					t.Errorf("URLs[%d]: got %q want %q", i, got.URLs[i], tc.want.URLs[i])
				}
			}
			if got.Query != tc.want.Query {
				t.Errorf("Query: got %q want %q", got.Query, tc.want.Query)
			}
		})
	}
}

func TestParseInputTooManyURLs(t *testing.T) {
	t.Parallel()
	var urls string
	for i := 0; i < maxBatchItems+1; i++ {
		if i > 0 {
			urls += " "
		}
		urls += "https://example.com/item"
	}
	_, err := ParseInput(urls)
	if !errors.Is(err, ErrTooManyItems) {
		t.Fatalf("want ErrTooManyItems, got %v", err)
	}
}
