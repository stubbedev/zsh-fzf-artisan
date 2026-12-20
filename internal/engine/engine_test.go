package engine_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/engine"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

type fakePHP struct {
	mu    sync.Mutex
	list  []byte
	err   error
	calls []string
}

func (f *fakePHP) Run(_ context.Context, _ project.Project, args ...string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, strings.Join(args, " "))
	if f.err != nil {
		return nil, f.err
	}
	if args[0] == "_complete" {
		return []byte("--queue\n7\n8\n"), nil
	}
	return f.list, nil
}

func (f *fakePHP) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

type harness struct {
	engine  *engine.Engine
	php     *fakePHP
	spawned [][]string
	dir     string
	cache   cache.Dir
}

const (
	listFixture         = "testdata/list.json"
	listBuiltinsFixture = "testdata/list-builtins.json"
)

func newHarness(t *testing.T, phpErr error, native bool) *harness {
	t.Helper()
	return newHarnessWith(t, listFixture, phpErr, native)
}

func newHarnessWith(t *testing.T, listFile string, phpErr error, native bool) *harness {
	t.Helper()
	list, err := os.ReadFile(listFile)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := filepath.Abs("testdata/project")
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{php: &fakePHP{list: list, err: phpErr}, dir: dir, cache: cache.Dir(t.TempDir())}
	h.engine = engine.New(engine.Config{
		Cache:   h.cache,
		Version: "test",
		PHP:     h.php,
		Native:  native,
		Now:     time.Now,
		Spawn: func(args []string) error {
			h.spawned = append(h.spawned, args)
			return nil
		},
		Warn: func(err error) { t.Errorf("warning: %v", err) },
	})
	return h
}

func (h *harness) complete(t *testing.T, current int, words ...string) string {
	t.Helper()
	var out bytes.Buffer
	if err := h.engine.Complete(h.dir, complete.Request{Words: words, Current: current}, &out); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestColdTabServesStaticDefinitionsWithoutPHP(t *testing.T) {
	t.Parallel()

	h := newHarness(t, nil, false)
	if got, want := h.complete(t, 2, "artisan", ""), "Artisan Command\napp:sync\t\n"; got != want {
		t.Errorf("commands = %q, want %q", got, want)
	}
	got := h.complete(t, 3, "artisan", "app:sync", "")
	if want := "Artisan Args\ngithub\t<source> value\ngitlab\t<source> value\n--store=\t [optional value]\n--help\t"; !strings.HasPrefix(got, want) {
		t.Errorf("args = %q, want prefix %q", got, want)
	}
	if got := h.complete(t, 3, "artisan", "app:sync", "--store="); !strings.Contains(got, "--store=redis") {
		t.Errorf("catalog values missing: %q", got)
	}
	if h.php.count() != 0 {
		t.Errorf("foreground ran php: %v", h.php.calls)
	}
	if len(h.spawned) != 1 || h.spawned[0][0] != engine.CommandRefreshIfIdle {
		t.Errorf("spawned %v, want one refresh", h.spawned)
	}
}

func TestRefreshUsesPHPThenServesWithoutIt(t *testing.T) {
	t.Parallel()

	h := newHarness(t, nil, false)
	if err := h.engine.Refresh(h.dir); err != nil {
		t.Fatal(err)
	}
	if h.php.count() != 1 {
		t.Fatalf("php calls %v, want one list", h.php.calls)
	}
	if got, want := h.complete(t, 2, "artisan", ""), "Artisan Command\napp:sync\tSync from php\nqueue:retry\tRetry\n"; got != want {
		t.Errorf("commands = %q, want %q", got, want)
	}
	if got := h.complete(t, 3, "artisan", "app:sync", ""); !strings.Contains(got, "github\t<source> value") {
		t.Errorf("source values missing after refresh: %q", got)
	}
	if err := h.engine.Refresh(h.dir); err != nil {
		t.Fatal(err)
	}
	if h.php.count() != 1 {
		t.Errorf("a fresh snapshot re-ran php: %v", h.php.calls)
	}
}

func TestRefreshFallsBackToStaticWhenPHPFails(t *testing.T) {
	t.Parallel()

	phpMissing := errors.New("php: command not found")
	h := newHarness(t, phpMissing, false)
	if err := h.engine.Refresh(h.dir); !errors.Is(err, phpMissing) {
		t.Fatalf("Refresh error = %v, want the php failure reported", err)
	}
	if got, want := h.complete(t, 2, "artisan", ""), "Artisan Command\napp:sync\t\n"; got != want {
		t.Errorf("commands = %q, want %q", got, want)
	}
}

func TestNativeValuesAreCached(t *testing.T) {
	t.Parallel()

	h := newHarness(t, nil, true)
	if err := h.engine.Refresh(h.dir); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if got, want := h.complete(t, 3, "artisan", "queue:retry", ""), "Artisan Args\n7\t<id> value\n8\t<id> value\n"; got != want {
			t.Errorf("native = %q, want %q", got, want)
		}
	}
	if h.php.count() != 2 {
		t.Errorf("php calls %v, want list then one _complete", h.php.calls)
	}
}

func TestNativeBridgePassesWordsAsAttachedInputs(t *testing.T) {
	t.Parallel()

	h := newHarness(t, nil, true)
	if err := h.engine.Refresh(h.dir); err != nil {
		t.Fatal(err)
	}
	h.complete(t, 4, "artisan", "queue:retry", "--queue", "")
	want := "_complete --no-interaction -sbash -a1 -c3 --input=artisan --input=queue:retry --input=--queue --input="
	if got := h.php.calls[len(h.php.calls)-1]; got != want {
		t.Errorf("native call = %q, want %q", got, want)
	}
}

func TestHelpAndListCompleteCommandsAndNamespaces(t *testing.T) {
	t.Parallel()

	h := newHarnessWith(t, listBuiltinsFixture, nil, false)
	if err := h.engine.Refresh(h.dir); err != nil {
		t.Fatal(err)
	}
	if got, want := h.complete(t, 3, "artisan", "help", ""), "Artisan Args\napp:sync\t<command_name> value\nhelp\t<command_name> value\nlist\t<command_name> value\n"; got != want {
		t.Errorf("help = %q, want %q", got, want)
	}
	if got, want := h.complete(t, 3, "artisan", "list", ""), "Artisan Args\n_global\t<namespace> value\napp\t<namespace> value\n"; got != want {
		t.Errorf("list = %q, want %q", got, want)
	}
}

func TestRefreshIfIdleSkipsWhileAnotherRefreshRuns(t *testing.T) {
	t.Parallel()

	h := newHarness(t, nil, false)
	if err := h.cache.Ensure(); err != nil {
		t.Fatal(err)
	}
	held, err := os.OpenFile(h.cache.Project(h.dir, "test").Path(cache.SuffixLock), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	if err := syscall.Flock(int(held.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	if err := h.engine.RefreshIfIdle(h.dir); err != nil {
		t.Fatal(err)
	}
	if h.php.count() != 0 {
		t.Errorf("an idle-only refresh ran while the lock was held: %v", h.php.calls)
	}
}

func TestUnknownCommandOffersItsNamespace(t *testing.T) {
	t.Parallel()

	h := newHarness(t, nil, false)
	if got, want := h.complete(t, 3, "artisan", "app", ""), "Artisan Namespace\napp:sync\t\n"; got != want {
		t.Errorf("namespace = %q, want %q", got, want)
	}
}
