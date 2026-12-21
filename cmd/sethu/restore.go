package main

import (
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/Eganathan/sethu/internal/backup"
	"github.com/Eganathan/sethu/internal/config"
)

// restore --file BACKUP [--dir FOLDER]: put a downloaded or Telegram backup
// back. Sethu must be stopped.
func restoreCmd(args []string) error {
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	file := fs.String("file", "", "the backup, .tar.gz or .tar.gz.enc")
	dir := fs.String("dir", ".", "the folder Sethu keeps its data in, such as /opt/sethu")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *file == "" {
		return fmt.Errorf("usage: sethu restore --file BACKUP [--dir /opt/sethu]  (encrypted: set SETHU_BACKUP_PASSPHRASE)")
	}
	// The folder's own config says what the database is called and where
	// Sethu listens.
	cfg := config.Default()
	if path := filepath.Join(*dir, "config.json"); exists(path) {
		var err error
		if cfg, err = config.Load(path); err != nil {
			return err
		}
	}
	if conn, err := net.DialTimeout("tcp", cfg.Addr, time.Second); err == nil {
		conn.Close()
		return fmt.Errorf("something is listening on %s: stop Sethu first (systemctl stop sethu)", cfg.Addr)
	}
	data, err := os.ReadFile(*file)
	if err != nil {
		return err
	}
	aside, err := backup.Restore(data, os.Getenv("SETHU_BACKUP_PASSPHRASE"), *dir, filepath.Base(cfg.DBPath))
	if err != nil {
		if aside != "" {
			return fmt.Errorf("%w (the earlier files are in %s)", err, aside)
		}
		return err
	}
	fmt.Printf("Restored into %s.\nWhat was there before is in %s.\nStart Sethu again: systemctl start sethu\n", *dir, aside)
	fmt.Println("The owner key is the one from when the backup was made.")
	return nil
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
