// NoCodeREST Lite: one lean binary — webhooks in, cron jobs, declared
// tables (phase 3), and every event and outcome recorded. Runs anywhere:
// a tiny NAT VPS, a better VPS, or a home PC. TLS is terminated in front;
// this speaks plain HTTP on the internal port (default 127.0.0.1:3000).
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Eganathan/NoCodeRest-lite/internal/auth"
	"github.com/Eganathan/NoCodeRest-lite/internal/config"
	"github.com/Eganathan/NoCodeRest-lite/internal/platform"
	"github.com/Eganathan/NoCodeRest-lite/internal/store"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "keys" {
		if err := keysCmd(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	cfgPath := flag.String("config", os.Getenv("NRL_CONFIG"), "path to config JSON file")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		slog.Error("config", "err", err)
		os.Exit(1)
	}
	st, err := store.Open(cfg.DBPath)
	if err != nil {
		slog.Error("store", "err", err)
		os.Exit(1)
	}
	defer st.Close()

	p := platform.New(cfg, st)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go p.Run(ctx)

	srv := &http.Server{Addr: cfg.Addr, Handler: p.Handler(),
		ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx) // graceful: finish in-flight requests
	}()
	slog.Info("listening", "addr", cfg.Addr, "db", cfg.DBPath)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("serve", "err", err)
		os.Exit(1)
	}
}

// keys create --db path --name ci --project tools --scopes events.read,jobs.run
// Prints the key once; only its hash is stored (REST spec R-34).
func keysCmd(args []string) error {
	if len(args) == 0 || args[0] != "create" {
		return fmt.Errorf("usage: nocoderest-lite keys create --name NAME --project PROJECT --scopes a,b [--db PATH]")
	}
	fs := flag.NewFlagSet("keys create", flag.ContinueOnError)
	dbPath := fs.String("db", "nocoderest-lite.db", "database path")
	name := fs.String("name", "", "key name")
	project := fs.String("project", "", "project")
	scopes := fs.String("scopes", "", "comma-separated scopes")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if *name == "" || *project == "" || *scopes == "" {
		return fmt.Errorf("--name, --project and --scopes are required")
	}
	st, err := store.Open(*dbPath)
	if err != nil {
		return err
	}
	defer st.Close()
	plain, hash := auth.NewAPIKey()
	err = st.CreateKey(store.APIKey{Name: *name, Project: *project,
		Scopes: strings.Join(strings.Split(*scopes, ","), ","), KeyHash: hash})
	if err != nil {
		return err
	}
	fmt.Printf("Key for %s (%s), shown once:\n%s\n", *name, *project, plain)
	return nil
}
