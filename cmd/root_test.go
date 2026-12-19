package cmd

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestNewRootCmdDoesNotTouchHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	for _, root := range []*cobra.Command{NewRootCmd(), NewRootCmd()} {
		whoami, _, err := root.Find([]string{"whoami"})
		if err != nil || whoami.Parent() != root {
			t.Fatalf("expected whoami on its own root: %v", err)
		}
	}
	if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
		t.Fatalf("unexpected home contents after construction: %v, err = %v", entries, err)
	}
}

func TestRootFlagIsolation(t *testing.T) {
	for _, tc := range []struct {
		path, flag, value, defaultValue string
	}{
		{"auth login", "qr", "true", "false"},
		{"publish list", "all", "true", "false"},
		{"publish list", "remote", "true", "false"},
		{"publish list", "limit", "3", "20"},
		{"publish list", "search", "kernel", ""},
		{"publish export json", "limit", "5", "0"},
		{"publish export md", "search", "kernel", ""},
	} {
		t.Run(tc.path+"/"+tc.flag, func(t *testing.T) {
			// Build both first so registering defaults cannot mask shared flag storage.
			a, b := NewRootCmd(), NewRootCmd()
			path := strings.Fields(tc.path)
			run := func(root *cobra.Command, argv []string, want string, changed bool) {
				t.Helper()
				leaf, _, err := root.Find(path)
				if err != nil {
					t.Fatal(err)
				}
				leaf.RunE = func(*cobra.Command, []string) error { return nil }
				root.SetArgs(argv)
				cmd, err := root.ExecuteC()
				if err != nil || cmd != leaf {
					t.Fatalf("execute %v: %v", argv, err)
				}
				f := cmd.Flags().Lookup(tc.flag)
				if f == nil || f.Value.String() != want || f.Changed != changed {
					t.Fatalf("%v: flag %q = %+v, want %q (changed=%v)", argv, tc.flag, f, want, changed)
				}
			}
			run(a, append(path, "--"+tc.flag+"="+tc.value), tc.value, true)
			run(b, path, tc.defaultValue, false)
		})
	}
}

func TestLeafCommandsRejectUnexpectedArgs(t *testing.T) {
	tests := []struct {
		name      string
		argv      []string
		flag      string
		flagValue string
	}{
		{name: "whoami", argv: []string{"whoami"}},
		{name: "auth login", argv: []string{"auth", "login", "--qr"}, flag: "qr", flagValue: "true"},
		{name: "auth logout", argv: []string{"auth", "logout"}},
		{name: "auth status", argv: []string{"auth", "status"}},
		{name: "publish list", argv: []string{"publish", "list", "--search", "kernel"}, flag: "search", flagValue: "kernel"},
		{name: "publish sync", argv: []string{"publish", "sync"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rootCmd := NewRootCmd()
			leaf, _, err := rootCmd.Find(tt.argv)
			if err != nil || leaf == nil || leaf.RunE == nil {
				t.Fatalf("find runnable leaf for %v: %v", tt.argv, err)
			}
			calls := 0
			leaf.RunE = func(command *cobra.Command, args []string) error {
				calls++
				if len(args) != 0 {
					t.Errorf("handler received unexpected positionals: %v", args)
				}
				if tt.flag != "" && command.Flags().Lookup(tt.flag).Value.String() != tt.flagValue {
					t.Errorf("flag %q was not parsed as %q", tt.flag, tt.flagValue)
				}
				return nil
			}

			rootCmd.SetArgs(tt.argv)
			if err := rootCmd.Execute(); err != nil || calls != 1 {
				t.Fatalf("valid invocation: handler calls = %d, error = %v", calls, err)
			}

			rootCmd.SetArgs(append(slices.Clone(tt.argv), "unexpected"))
			err = rootCmd.Execute()
			if err == nil || !strings.Contains(err.Error(), `unknown command "unexpected" for`) {
				t.Errorf("want Cobra's positional-argument error, got %v", err)
			}
			if calls != 1 {
				t.Errorf("invalid invocation reached the handler: calls = %d, want 1", calls)
			}
		})
	}
}
