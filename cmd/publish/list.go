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

var (
	listLimit  int
	listAll    bool
	listRemote bool
	listSearch string
)

// NewListCmd creates the "publish list" subcommand.
func NewListCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List published articles",
		Long: `Fetches and displays published articles.

By default, reads from the local database.
Use --remote to fetch from the WeChat backend.`,
		Args: cobra.NoArgs,
		RunE: runList,
	}

	cmd.Flags().IntVarP(&listLimit, "limit", "n", 20, "Number of articles to show")
	cmd.Flags().BoolVarP(&listAll, "all", "a", false, "Show all published articles")
	cmd.Flags().BoolVar(&listRemote, "remote", false, "Fetch articles from the WeChat backend")
	cmd.Flags().StringVar(&listSearch, "search", "", "Search local articles by title, digest, or URL")

	return cmd
}

func runList(cmd *cobra.Command, args []string) error {
	if listRemote {
		if listSearch != "" {
			return fmt.Errorf("--search is only supported for local database queries")
		}
		return listFromAPI()
	}
	return listFromDatabase(cmd.OutOrStdout())
}

func listFromAPI() error {
	session, err := auth.Load()
	if err != nil {
		return fmt.Errorf("not logged in — run 'weoa-cli auth login' first")
	}

	c, err := client.New(session)
	if err != nil {
		return fmt.Errorf("create client: %w", err)
	}

	svc := publish.NewService(c)

	if listAll {
		return listAllFromAPI(svc)
	}

	result, err := svc.List(0, listLimit)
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

func listFromDatabase(out io.Writer) error {
	store, err := storage.New()
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer store.Close()

	limit := listLimit
	if listAll {
		limit = 0
	}

	var articles []publish.Article
	if listSearch != "" {
		articles, err = store.SearchActiveArticles(listSearch, limit)
	} else {
		articles, err = store.ListActiveArticles(limit)
	}
	if err != nil {
		return fmt.Errorf("query database: %w", err)
	}

	if len(articles) == 0 {
		if listSearch != "" {
			fmt.Fprintf(out, "No matching articles for %q.\n", listSearch)
		} else {
			fmt.Fprintln(out, "No local articles. If you have not synced yet, run 'weoa-cli publish sync'.")
		}
		return nil
	}

	printTable(out, articles)
	if listSearch != "" {
		total, countErr := store.SearchActiveArticleCount(listSearch)
		if countErr != nil {
			return fmt.Errorf("count search results: %w", countErr)
		}
		if !listAll && limit > 0 && len(articles) < total {
			fmt.Fprintf(out, "\nShowing %d of %d matched articles for %q\n", len(articles), total, listSearch)
		} else {
			fmt.Fprintf(out, "\nMatched %d articles for %q\n", total, listSearch)
		}
		return nil
	}
	total, _ := store.ActiveArticleCount()
	if !listAll && limit > 0 && len(articles) < total {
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
