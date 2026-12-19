package publish

import (
	"fmt"
	"io"
	"os"
	"time"

	"github.com/mudongliang/weoa-cli/internal/auth"
	"github.com/mudongliang/weoa-cli/internal/client"
	"github.com/mudongliang/weoa-cli/internal/publish"
	"github.com/mudongliang/weoa-cli/internal/storage"
	"github.com/spf13/cobra"
)

type listOptions struct {
	limit  int
	all    bool
	remote bool
	search string
}

// NewListCmd creates the "publish list" subcommand.
func NewListCmd() *cobra.Command {
	var opts listOptions
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List published articles",
		Long: `Fetches and displays published articles.

By default, reads from the local database.
Use --remote to fetch from the WeChat backend.`,
		Args: cobra.NoArgs,
		RunE: opts.runList,
	}

	cmd.Flags().IntVarP(&opts.limit, "limit", "n", 20, "Number of articles to show")
	cmd.Flags().BoolVarP(&opts.all, "all", "a", false, "Show all published articles")
	cmd.Flags().BoolVar(&opts.remote, "remote", false, "Fetch articles from the WeChat backend")
	cmd.Flags().StringVar(&opts.search, "search", "", "Search local articles by title, digest, or URL")

	return cmd
}

func (opts *listOptions) runList(cmd *cobra.Command, args []string) error {
	if opts.remote {
		if opts.search != "" {
			return fmt.Errorf("--search is only supported for local database queries")
		}
		return opts.listFromAPI()
	}
	return opts.listFromDatabase(cmd.OutOrStdout())
}

func (opts *listOptions) listFromAPI() error {
	session, err := auth.Load()
	if err != nil {
		return fmt.Errorf("not logged in — run 'weoa-cli auth login' first")
	}

	c, err := client.New(session)
	if err != nil {
		return fmt.Errorf("create client: %w", err)
	}

	svc := publish.NewService(c)

	if opts.all {
		return listAllFromAPI(svc)
	}

	result, err := svc.List(0, opts.limit)
	if err != nil {
		return fmt.Errorf("list articles: %w", err)
	}
	articles := filterDeletedArticles(result.Articles)

	printTable(os.Stdout, articles)
	fmt.Print(formatRemoteListSummary(len(result.Articles), countDeletedArticles(result.Articles), len(articles)))
	return nil
}

func listAllFromAPI(svc *publish.Service) error {
	fmt.Fprintf(os.Stderr, "Fetching all articles...")
	articles, err := svc.ListAll(nil)
	if err != nil {
		return fmt.Errorf("fetch all articles: %w", err)
	}
	detectedCount := len(articles)
	deletedCount := countDeletedArticles(articles)
	articles = filterDeletedArticles(articles)
	fmt.Fprintf(os.Stderr, " done.\n\n")

	printTable(os.Stdout, articles)
	fmt.Print(formatRemoteListSummary(detectedCount, deletedCount, len(articles)))
	return nil
}

func (opts *listOptions) listFromDatabase(out io.Writer) error {
	store, err := storage.New()
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer store.Close()

	limit := opts.limit
	if opts.all {
		limit = 0
	}

	var articles []publish.Article
	if opts.search != "" {
		articles, err = store.SearchActiveArticles(opts.search, limit)
	} else {
		articles, err = store.ListActiveArticles(limit)
	}
	if err != nil {
		return fmt.Errorf("query database: %w", err)
	}

	if len(articles) == 0 {
		if opts.search != "" {
			fmt.Fprintf(out, "No matching articles for %q.\n", opts.search)
		} else {
			fmt.Fprintln(out, "No local articles. If you have not synced yet, run 'weoa-cli publish sync'.")
		}
		return nil
	}

	printTable(out, articles)
	if opts.search != "" {
		total, countErr := store.SearchActiveArticleCount(opts.search)
		if countErr != nil {
			return fmt.Errorf("count search results: %w", countErr)
		}
		if !opts.all && limit > 0 && len(articles) < total {
			fmt.Fprintf(out, "\nShowing %d of %d matched articles for %q\n", len(articles), total, opts.search)
		} else {
			fmt.Fprintf(out, "\nMatched %d articles for %q\n", total, opts.search)
		}
		return nil
	}
	total, _ := store.ActiveArticleCount()
	if !opts.all && limit > 0 && len(articles) < total {
		fmt.Fprintf(out, "\nShowing %d of %d articles (use --all for full list)\n", len(articles), total)
	} else {
		fmt.Fprintf(out, "\nTotal: %d articles\n", len(articles))
	}
	return nil
}

func filterDeletedArticles(articles []publish.Article) []publish.Article {
	active := articles[:0]
	seen := make(map[articleIdentity]bool)
	for _, a := range articles {
		identity := identityOf(a)
		if a.IsDeleted || seen[identity] {
			continue
		}
		seen[identity] = true
		active = append(active, a)
	}
	return active
}

func printTable(out io.Writer, articles []publish.Article) {
	fmt.Fprintf(out, "%-12s  %s\n", "TIME", "TITLE")
	fmt.Fprintln(out, "──────────────────────────────────────────────────")

	for _, a := range articles {
		t := formatPublishDate(a.PublishTime)
		status := ""
		if a.IsDeleted {
			status = " [DELETED]"
		}
		fmt.Fprintf(out, "%-12s  %s%s\n", t, a.Title, status)
		if a.URL != "" {
			fmt.Fprintf(out, "%-12s  %s\n", "", a.URL)
		}
	}
}

func formatPublishDate(publishTime int64) string {
	if publishTime <= 0 {
		return "-"
	}
	return time.Unix(publishTime, 0).Format("2006-01-02")
}

func formatRemoteListSummary(detectedCount, deletedCount, shownCount int) string {
	return fmt.Sprintf("\nDone. Detected %d published records, %d deleted, %d articles listed.\n",
		detectedCount, deletedCount, shownCount)
}
