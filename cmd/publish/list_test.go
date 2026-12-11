package publish

import (
	"bytes"
	"strings"
	"testing"

	internalpublish "github.com/mudongliang/weoa-cli/internal/publish"
	"github.com/mudongliang/weoa-cli/internal/storage"
)

func TestListLocalEmptyOutput(t *testing.T) {
	for _, tc := range []struct {
		name     string
		args     []string
		seed     bool
		want     string
		dontWant string
	}{
		{
			name:     "empty cache",
			args:     []string{},
			want:     "No local articles. If you have not synced yet, run 'weoa-cli publish sync'.",
			dontWant: "No matching articles",
		},
		{
			name:     "populated cache without a match",
			args:     []string{"--search", "missing"},
			seed:     true,
			want:     `No matching articles for "missing".`,
			dontWant: "weoa-cli publish sync",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			if tc.seed {
				store, err := storage.New()
				if err != nil {
					t.Fatal(err)
				}
				_, insertErr := store.InsertArticle(internalpublish.Article{
					AppMsgID: 1, Title: "Existing article", URL: "https://example.com/article",
				})
				closeErr := store.Close()
				if insertErr != nil {
					t.Fatal(insertErr)
				}
				if closeErr != nil {
					t.Fatal(closeErr)
				}
			}

			cmd := NewListCmd()
			var output bytes.Buffer
			cmd.SetOut(&output)
			cmd.SetArgs(tc.args)
			if err := cmd.Execute(); err != nil {
				t.Fatal(err)
			}
			got := output.String()
			if !strings.Contains(got, tc.want) || strings.Contains(got, tc.dontWant) {
				t.Fatalf("output = %q, want %q and no %q", got, tc.want, tc.dontWant)
			}
		})
	}
}

func TestFilterDeletedArticles(t *testing.T) {
	articles := []internalpublish.Article{
		{AppMsgID: 1, URL: "primary-url", Title: "Active"},
		{AppMsgID: 2, URL: "deleted-url", Title: "Deleted", IsDeleted: true},
		{AppMsgID: 1, URL: "primary-url", Title: "Exact duplicate"},
		{AppMsgID: 1, URL: "secondary-url", Title: "Same ID, different URL"},
		{AppMsgID: 3, URL: "third-url", Title: "Active 2"},
	}

	filtered := filterDeletedArticles(articles)
	if len(filtered) != 3 {
		t.Fatalf("len(filtered) = %d, want 3", len(filtered))
	}
	if filtered[0].URL != "primary-url" || filtered[1].URL != "secondary-url" || filtered[2].URL != "third-url" {
		t.Fatalf("filtered URLs = [%q, %q, %q]", filtered[0].URL, filtered[1].URL, filtered[2].URL)
	}
}

func TestFormatPublishDate(t *testing.T) {
	if got := formatPublishDate(0); got != "-" {
		t.Fatalf("formatPublishDate(0) = %q, want -", got)
	}
	if got := formatPublishDate(1691672129); got != "2023-08-10" {
		t.Fatalf("formatPublishDate(1691672129) = %q, want 2023-08-10", got)
	}
}

func TestFormatRemoteListSummary(t *testing.T) {
	got := formatRemoteListSummary(386, 17, 369)
	want := "\nDone. Detected 386 published records, 17 deleted, 369 articles listed.\n"
	if got != want {
		t.Fatalf("summary = %q, want %q", got, want)
	}
}
