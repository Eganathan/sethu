// Sethu: one lean binary — webhooks in, cron jobs, declared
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
	"path/filepath"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // time zones work on a server without its own list

	"github.com/Eganathan/sethu/internal/auth"
	"github.com/Eganathan/sethu/internal/backup"
	"github.com/Eganathan/sethu/internal/config"
	"github.com/Eganathan/sethu/internal/definitions"
	"github.com/Eganathan/sethu/internal/platform"
	"github.com/Eganathan/sethu/internal/projects"
	"github.com/Eganathan/sethu/internal/store"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "version" {
		fmt.Println(platform.Version)
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "keys" {
		if err := keysCmd(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "owner" {
		if err := ownerCmd(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "backup" {
		if err := backupCmd(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "restore" {
		if err := restoreCmd(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	cfgPath := flag.String("config", os.Getenv("SETHU_CONFIG"), "path to config JSON file")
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

	dir := filepath.Dir(cfg.DBPath)
	prj, err := projects.Open(filepath.Join(dir, "projects.json"))
	if err != nil {
		slog.Error("projects", "err", err)
		os.Exit(1)
	}
	defs, err := definitions.Open(dir, cfg)
	if err == nil {
		err = adopt(prj, defs)
	}
	if err != nil {
		slog.Error("definitions", "err", err)
		os.Exit(1)
	}
	if err := ensureOwner(st, filepath.Join(dir, platform.OwnerKeyFile)); err != nil {
		slog.Error("owner key", "err", err)
		os.Exit(1)
	}
	p := platform.New(cfg, st, prj, defs)
	if base := os.Getenv("SETHU_TELEGRAM_API"); base != "" {
		p.TelegramAPI = base // for testing against a stand-in
	}
	if base := os.Getenv("SETHU_GITHUB_API"); base != "" {
		p.GitHubAPI = base // the same
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	workersDone := make(chan struct{})
	go func() { p.Run(ctx); close(workersDone) }()

	srv := &http.Server{Addr: cfg.Addr, Handler: p.Handler(),
		ReadHeaderTimeout: 5 * time.Second}
	serverDone := make(chan struct{})
	go func() {
		defer close(serverDone)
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
	// ListenAndServe returns as soon as shutdown starts: wait for in-flight
	// requests and events before closing the database.
	<-serverDone
	<-workersDone
	p.Flush()
}

// ensureOwner makes the first owner key. It goes to a private file, never to
// the log, so it does not end up in the system journal.
func ensureOwner(st *store.Store, path string) error {
	n, err := st.LiveKeys(auth.OwnerName, "")
	if err != nil || n > 0 {
		return err
	}
	plain, err := auth.RotateOwner(st)
	if err != nil {
		return err
	}
	_ = os.Remove(path)
	if err := os.WriteFile(path, []byte(plain+"\n"), 0o600); err != nil {
		return err
	}
	slog.Info("first start: open Sethu in a browser and sign in with the key in this file", "file", path)
	return nil
}

// adopt lists every project that a webhook or job names.
func adopt(prj *projects.Store, defs *definitions.Store) error {
	for _, e := range defs.Webhooks() {
		if err := prj.Adopt(e.Project); err != nil {
			return err
		}
	}
	for _, j := range defs.Jobs() {
		if err := prj.Adopt(j.Project); err != nil {
			return err
		}
	}
	return nil
}

// owner reset [--db path]: replace a lost owner key from the server console.
func ownerCmd(args []string) error {
	if len(args) == 0 || args[0] != "reset" {
		return fmt.Errorf("usage: sethu owner reset [--db PATH]")
	}
	fs := flag.NewFlagSet("owner reset", flag.ContinueOnError)
	dbPath := fs.String("db", "sethu.db", "database path")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	st, err := store.Open(*dbPath)
	if err != nil {
		return err
	}
	defer st.Close()
	plain, err := auth.RotateOwner(st)
	if err == nil {
		err = auth.EndTwoFactor(st, "") // the way back in when Telegram cannot be reached
	}
	if err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(filepath.Dir(*dbPath), platform.OwnerKeyFile))
	fmt.Printf("New owner key, shown once. Older ones no longer work:\n%s\n", plain)
	return nil
}

// backup decrypt: open a backup that arrived by Telegram. The passphrase
// comes from SETHU_BACKUP_PASSPHRASE, so it stays out of the shell history.
func backupCmd(args []string) error {
	usage := fmt.Errorf("usage: SETHU_BACKUP_PASSPHRASE=... sethu backup decrypt --in FILE.enc --out FILE.tar.gz")
	if len(args) == 0 || args[0] != "decrypt" {
		return usage
	}
	fs := flag.NewFlagSet("backup decrypt", flag.ContinueOnError)
	in := fs.String("in", "", "encrypted file")
	out := fs.String("out", "", "where to write the archive")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	pass := os.Getenv("SETHU_BACKUP_PASSPHRASE")
	if *in == "" || *out == "" || pass == "" {
		return usage
	}
	data, err := os.ReadFile(*in)
	if err != nil {
		return err
	}
	plain, err := backup.Decrypt(data, pass)
	if err != nil {
		return err
	}
	return os.WriteFile(*out, plain, 0o600)
}

// keys create --db path --name ci --project tools --scopes events.read,jobs.run
// Prints the key once; only its hash is stored.
func keysCmd(args []string) error {
	if len(args) == 0 || args[0] != "create" {
		return fmt.Errorf("usage: sethu keys create --name NAME --project PROJECT --scopes a,b [--db PATH]")
	}
	fs := flag.NewFlagSet("keys create", flag.ContinueOnError)
	dbPath := fs.String("db", "sethu.db", "database path")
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
