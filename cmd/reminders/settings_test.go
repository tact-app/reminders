package main

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestNoArgumentServiceConfiguration(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_DATA_HOME", "")
	defaults, err := settingsFor(nil, io.Discard)
	if err != nil || defaults.Vault != filepath.Join(home, ".local", "share", "tact-reminders", "vault") {
		t.Fatal(defaults, err)
	}
	dir := filepath.Join(home, ".config", "tact-reminders")
	if err = os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(dir, "service.json")
	if err = os.WriteFile(name, []byte(`{"vault":"/example/vault","folder":"3. Areas/Tact/Reminders","timezone":"Europe/Moscow","listen":"127.0.0.1:18743"}`), 0600); err != nil {
		t.Fatal(err)
	}
	actual, err := settingsFor(nil, io.Discard)
	if err != nil || actual.Vault != "/example/vault" || actual.Folder != "3. Areas/Tact/Reminders" || actual.Timezone != "Europe/Moscow" || actual.Listen != "127.0.0.1:18743" {
		t.Fatal(actual, err)
	}
	actual, err = settingsFor([]string{"--vault", "./demo", "--timezone", "UTC"}, io.Discard)
	if err != nil || actual.Vault != "./demo" || actual.Timezone != "UTC" || actual.Folder == defaults.Folder {
		t.Fatal(actual, err)
	}
	for _, bad := range []string{`{"vault":"relative"}`, `null`, `{}{}`, `{"vaul":"oops"}`} {
		if err = os.WriteFile(name, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err = settingsFor(nil, io.Discard); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
}
