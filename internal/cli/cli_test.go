package cli

import "testing"

func TestParseRejectsConflictingOverrides(t *testing.T) {
	if _, err := Parse([]string{"-dry-run", "-execute"}); err == nil {
		t.Fatal("expected dry-run and execute to conflict")
	}
	if _, err := Parse([]string{"extra-argument"}); err == nil {
		t.Fatal("expected positional arguments to be rejected")
	}
}

func TestParseTracksExplicitFlags(t *testing.T) {
	options, err := Parse([]string{"-config", "custom.yaml"})
	if err != nil {
		t.Fatal(err)
	}
	if options.Config != "custom.yaml" || !options.Requested("config") {
		t.Fatalf("unexpected options: %+v", options)
	}
	if options.Requested("once") {
		t.Fatal("once was not provided")
	}
}

func TestDryRunOverride(t *testing.T) {
	if value := DryRunOverride(Options{}); value != nil {
		t.Fatal("expected nil override")
	}
	preview := DryRunOverride(Options{DryRun: true})
	if preview == nil || !*preview {
		t.Fatal("expected preview override")
	}
	execute := DryRunOverride(Options{Execute: true})
	if execute == nil || *execute {
		t.Fatal("expected execute override")
	}
}

func TestDesktopVariantOpensWindowWithoutFlags(t *testing.T) {
	called := false
	code := Main(nil, VariantDesktop, func(Options) error {
		called = true
		return nil
	})
	if code != 0 || !called {
		t.Fatalf("expected the window to open, code=%d called=%t", code, called)
	}
}

func TestDesktopVariantKeepsWindowForConfigOnly(t *testing.T) {
	called := false
	code := Main([]string{"-config", "custom.yaml"}, VariantDesktop, func(Options) error {
		called = true
		return nil
	})
	if code != 0 || !called {
		t.Fatalf("config alone should keep the window open, code=%d called=%t", code, called)
	}
}

func TestDesktopVariantNeverOpensWindowForHeadlessFlags(t *testing.T) {
	for _, args := range [][]string{
		{"-config", "missing.yaml", "-once"},
		{"-config", "missing.yaml", "-dry-run"},
		{"-config", "missing.yaml", "-execute"},
		{"-headless", "-config", "missing.yaml"},
	} {
		called := false
		code := Main(args, VariantDesktop, func(Options) error {
			called = true
			return nil
		})
		if called {
			t.Fatalf("%v must not open a window", args)
		}
		if code != 2 {
			t.Fatalf("%v should fail with a config error, code=%d", args, code)
		}
	}
}
