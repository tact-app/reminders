package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

type settings struct {
	Vault     string `json:"vault"`
	Folder    string `json:"folder"`
	Timezone  string `json:"timezone"`
	Listen    string `json:"listen"`
	Templates bool   `json:"-"`
}

func settingsFor(args []string, stderr io.Writer) (settings, error) {
	var opts settings
	home, err := os.UserHomeDir()
	if err != nil {
		return opts, err
	}
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		data = filepath.Join(home, ".local", "share")
	}
	configDir := os.Getenv("XDG_CONFIG_HOME")
	if configDir == "" {
		configDir = filepath.Join(home, ".config")
	}
	opts = settings{Vault: filepath.Join(data, "tact-reminders", "vault"), Folder: "Reminders", Timezone: zoneName()}
	name := filepath.Join(configDir, "tact-reminders", "service.json")
	f, err := os.Open(name)
	if err == nil {
		defer func() { _ = f.Close() }()
		dec := json.NewDecoder(f)
		dec.DisallowUnknownFields()
		// A null top-level value would otherwise silently select the default vault.
		loaded := &opts
		if err = dec.Decode(&loaded); err != nil {
			return opts, fmt.Errorf("%s: %w", name, err)
		}
		if loaded == nil || dec.Decode(new(any)) != io.EOF {
			return opts, fmt.Errorf("%s: expected one settings object", name)
		}
		if !filepath.IsAbs(opts.Vault) {
			return opts, fmt.Errorf("%s: vault must be an absolute path", name)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return opts, err
	}
	fset := flag.NewFlagSet("reminders", flag.ContinueOnError)
	fset.SetOutput(stderr)
	fset.StringVar(&opts.Vault, "vault", opts.Vault, "path to the Obsidian vault")
	fset.StringVar(&opts.Folder, "folder", opts.Folder, "note folder relative to the vault")
	fset.StringVar(&opts.Timezone, "timezone", opts.Timezone, "IANA timezone for calendar dates")
	fset.StringVar(&opts.Listen, "listen", opts.Listen, "literal loopback IP:port (default IPv4 and IPv6 loopback on 17843)")
	fset.BoolVar(&opts.Templates, "init-templates", false, "install the bundled Reminder templates into this vault on startup")
	if err = fset.Parse(args); err != nil {
		return opts, err
	}
	if fset.NArg() != 0 {
		return opts, fmt.Errorf("unexpected argument %q; see reminders --help", fset.Arg(0))
	}
	return opts, nil
}
