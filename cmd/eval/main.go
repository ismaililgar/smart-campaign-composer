// Command eval measures how the language model reads 25 briefs and writes a
// report. With a key it costs money, so it asks to be told twice.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/claude"
	"campaign-composer/internal/db"
	"campaign-composer/internal/eval"
	"campaign-composer/internal/mockllm"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Getenv, os.Stdout); err != nil {
		log.Fatal(err)
	}
}

const (
	runLimit   = 2.0  // dollars for one run
	totalLimit = 5.0  // for all runs in the directory of the results
	trial      = 0.08 // spent on 2026-12-29 before there was an eval
)

// A name that may be in a file name and a report.
var modelName = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)

func run(ctx context.Context, getenv func(string) string, out io.Writer) error {
	dir := getenv("EVAL_RESULTS")
	key := strings.TrimSpace(getenv("ANTHROPIC_API_KEY"))
	about := eval.About{Mock: key == "" || getenv("EVAL_MOCK") != "", Start: time.Now().In(time.FixedZone("TRT", 3*60*60))}
	cases, selector, suffix := eval.Cases, eval.NewSelector, ""
	switch list := getenv("EVAL_BRIEFS"); list {
	case "":
	case "unseen":
		cases, selector, suffix, about.List = eval.Unseen, eval.NewUnseenSelector, "-unseen", list
	default:
		return errors.New(`EVAL_BRIEFS is empty or "unseen"`)
	}
	meter := &eval.Meter{Client: mockllm.New(), Model: "mock", Limit: runLimit}
	name, flags := "mock"+suffix, os.O_TRUNC
	if !about.Mock {
		model := strings.TrimSpace(getenv("ANTHROPIC_MODEL"))
		if model == "" {
			model = claude.DefaultModel
		}
		// No error here shows a value: it may be the key.
		if strings.ContainsFunc(key, unicode.IsControl) {
			return errors.New("ANTHROPIC_API_KEY has a control character inside")
		}
		price, ok := eval.Prices[model]
		if !ok || !modelName.MatchString(model) {
			return errors.New("ANTHROPIC_MODEL: the price of this model is not known, see eval.Prices")
		}
		earlier, err := eval.Spent(dir)
		if err != nil {
			return fmt.Errorf("what was spent before is not known: %w", err)
		}
		about.Earlier = earlier + trial
		left := totalLimit - about.Earlier
		if left <= 0 {
			return fmt.Errorf("$%.2f of $%.2f are spent", about.Earlier, totalLimit)
		}
		meter.Limit = min(runLimit, left)
		// Reckoned with Sonnet: 25 briefs with 3 requests each.
		part := float64(len(cases)) / 25 * price.Output / eval.Prices[claude.DefaultModel].Output
		fmt.Fprintf(out, "%d briefs with %s: about $%.2f to $%.2f, reckoned with 3 requests for each brief. "+
			"The run stops before $%.2f. Spent so far: $%.2f of $%.2f.\n", len(cases), model, 0.75*part, 1.1*part, meter.Limit, about.Earlier, totalLimit)
		if getenv("EVAL_SPEND") != "yes" {
			fmt.Fprintln(out, "Nothing was sent. To run it: make eval SPEND=yes. With the mock: make eval MOCK=1.")
			return nil
		}
		meter.Client = claude.New(claude.Config{Key: key, Model: model, BaseURL: getenv("LLM_BASE_URL")})
		meter.Model, meter.Price = model, price
		name, flags = about.Start.Format("2006-01-02T150405")+"-"+model+suffix, os.O_EXCL
	}

	pool, err := pgxpool.New(ctx, getenv("EVAL_DATABASE_URL"))
	if err != nil {
		return errors.New("EVAL_DATABASE_URL cannot be read")
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		return err
	}
	people, err := selector(ctx, pool)
	if err != nil {
		return err
	}
	answers, err := os.OpenFile(filepath.Join(dir, name+".jsonl"), os.O_CREATE|os.O_WRONLY|flags, 0o644)
	if err != nil {
		return err
	}
	defer answers.Close()
	meter.Out = answers
	outcomes, runErr := eval.Run(ctx, meter, people.Names, cases)

	report := eval.Report(about, meter, outcomes)
	if err := os.WriteFile(filepath.Join(dir, name+".md"), []byte(report), 0o644); err != nil {
		return errors.Join(runErr, err)
	}
	summary, _, _ := strings.Cut(report, "\n## ")
	fmt.Fprintf(out, "%s\nThe whole report: eval/results/%s.md\n", summary, name)
	if runErr != nil {
		return fmt.Errorf("the run ended early: %w", runErr)
	}
	return meter.Stopped
}
