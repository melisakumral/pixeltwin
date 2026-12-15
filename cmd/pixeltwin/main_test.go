package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func runCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return code, out.String(), errb.String()
}

var (
	demoOnce sync.Once
	demoDir  string
)

// demo writes the demo set once for all tests of the package.
func demo(t *testing.T) string {
	t.Helper()
	demoOnce.Do(func() {
		d, err := os.MkdirTemp("", "pixeltwin-cli-")
		if err != nil {
			t.Fatal(err)
		}
		demoDir = filepath.Join(d, "set")
		if code, _, errs := runCLI(t, "demo", "-o", demoDir); code != 0 {
			t.Fatalf("demo: %s", errs)
		}
	})
	return demoDir
}

func TestMain(m *testing.M) {
	code := m.Run()
	if demoDir != "" {
		_ = os.RemoveAll(filepath.Dir(demoDir))
	}
	os.Exit(code)
}

func TestUsageAndVersion(t *testing.T) {
	code, out, _ := runCLI(t)
	for _, want := range []string{"index", "groups", "compare", "serve", "demo"} {
		if code != 0 || !strings.Contains(out, "pixeltwin "+want) {
			t.Errorf("usage lacks %s: %d %s", want, code, out)
		}
	}
	if code, out, _ := runCLI(t, "version"); code != 0 || !strings.HasPrefix(out, "pixeltwin ") {
		t.Errorf("version: %d %s", code, out)
	}
	if code, _, errs := runCLI(t, "bogus"); code != 2 || !strings.Contains(errs, "unknown command") {
		t.Errorf("unknown command: %d %s", code, errs)
	}
	if code, _, _ := runCLI(t, "groups", "-h"); code != 0 {
		t.Errorf("-h exit %d", code)
	}
}

func TestDemoRefusesNonEmpty(t *testing.T) {
	dir := demo(t)
	if code, _, errs := runCLI(t, "demo", "-o", dir); code != 1 || !strings.Contains(errs, "not empty") {
		t.Errorf("non-empty dir: %d %s", code, errs)
	}
}

func TestIndexThenGroups(t *testing.T) {
	dir := demo(t)
	idx := filepath.Join(t.TempDir(), "idx.json")
	code, out, errs := runCLI(t, "index", "-index", idx, "-progress", dir)
	if code != 0 || !strings.Contains(out, "images") || !strings.Contains(errs, "hashed 41/41") {
		t.Fatalf("index: %d\n%s\n%s", code, out, errs)
	}
	// Second run reuses the cache and can print JSON.
	code, out, _ = runCLI(t, "index", "-index", idx, "-format", "json", dir)
	var sum struct{ Images, Failed int }
	if code != 0 || json.Unmarshal([]byte(out), &sum) != nil || sum.Images != 41 {
		t.Fatalf("index json: %d %s", code, out)
	}
	code, out, _ = runCLI(t, "groups", "-index", idx)
	if code != 0 || !strings.Contains(out, "camera/aurora-veil.png") || !strings.Contains(out, "11 groups") {
		t.Errorf("groups from index: %d\n%s", code, out)
	}
	code, out, _ = runCLI(t, "groups", dir, "-format", "markdown", "-hash", "combined")
	if code != 0 || !strings.Contains(out, "## Twin groups") || !strings.Contains(out, "combined, threshold 40") {
		t.Errorf("groups markdown: %d\n%s", code, out)
	}
	code, out, _ = runCLI(t, "groups", "-format", "json", "-min-size", "6", dir)
	var doc struct {
		Groups []struct{ Members []struct{ Path string } }
	}
	if code != 0 || json.Unmarshal([]byte(out), &doc) != nil || len(doc.Groups) != 1 || len(doc.Groups[0].Members) != 6 {
		t.Errorf("groups json: %d %s", code, out)
	}
}

func TestCommandErrors(t *testing.T) {
	dir := demo(t)
	cases := [][]string{
		{"index"},
		{"index", dir, "-format", "xml"},
		{"groups"},
		{"groups", "-index", filepath.Join(t.TempDir(), "missing.json")},
		{"groups", dir, "-hash", "md5"},
		{"groups", dir, "-threshold", "99"},
		{"groups", "a", "b"},
		{"compare", "only-one.png"},
		{"compare", "missing-a.png", "missing-b.png"},
		{"serve"},
		{"serve", "-demo", dir},
		{"serve", filepath.Join(dir, "camera", "aurora-veil.png")},
		{"serve", "-addr", "0.0.0.0:0", dir},
	}
	for _, c := range cases {
		if code, _, _ := runCLI(t, c...); code != 1 {
			t.Errorf("%v: exit %d, want 1", c, code)
		}
	}
}

func TestCompare(t *testing.T) {
	dir := demo(t)
	a := filepath.Join(dir, "camera", "tidal-rings.png")
	b := filepath.Join(dir, "phone", "tidal-rings_q25.jpg")
	code, out, _ := runCLI(t, "compare", a, b)
	if code != 0 || !strings.Contains(out, "verdict:") || strings.Contains(out, "different pictures") {
		t.Errorf("twins: %d\n%s", code, out)
	}
	code, out, _ = runCLI(t, "compare", "-format", "json", a, filepath.Join(dir, "camera", "spiral-galaxy.png"))
	var c struct{ Twins bool }
	if code != 0 || json.Unmarshal([]byte(out), &c) != nil || c.Twins {
		t.Errorf("different: %d %s", code, out)
	}
}

func TestServe(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	addrc := make(chan string, 1)
	oldCtx, oldListen := serveCtx, serveListening
	serveCtx = func() (context.Context, context.CancelFunc) { return ctx, cancel }
	serveListening = func(a string) { addrc <- a }
	defer func() { serveCtx, serveListening = oldCtx, oldListen }()

	var out, errb bytes.Buffer
	done := make(chan int, 1)
	go func() {
		done <- run([]string{"serve", "-demo", "-addr", "127.0.0.1:0", "-token", "t0k", "-poll", "-1s"}, &out, &errb)
	}()
	var addr string
	select {
	case addr = <-addrc:
	case <-time.After(30 * time.Second):
		t.Fatal("server did not start")
	}
	deadline := time.Now().Add(20 * time.Second)
	for {
		resp, err := http.Get("http://" + addr + "/api/state?token=t0k")
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		var st struct {
			Demo   bool
			Result struct{ Stats struct{ Images int } }
		}
		if err := json.Unmarshal(body, &st); err != nil {
			t.Fatal(err)
		}
		if st.Demo && st.Result.Stats.Images == 41 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("state never filled: %s", body)
		}
		time.Sleep(50 * time.Millisecond)
	}
	cancel()
	if code := <-done; code != 0 {
		t.Errorf("serve exit %d: %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "?token=t0k#/overview") {
		t.Errorf("banner: %s", out.String())
	}
}
