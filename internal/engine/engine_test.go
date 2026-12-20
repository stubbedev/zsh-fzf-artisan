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

	"github.com/stubbedev/phpkit/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/casefile"
	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/engine"
	"github.com/stubbedev/zsh-fzf-artisan/internal/golden"
	"github.com/stubbedev/zsh-fzf-artisan/internal/hostenv/hostenvtest"
	"github.com/stubbedev/zsh-fzf-artisan/internal/php"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	projectFixture       = "project"
	listFixture          = "list.json"
	listBuiltinsFixture  = "list-builtins.json"
	nativeOutputFixture  = "native_output.txt"
	runtimeOutputFixture = "runtime_output.txt"
	dbDownFixture        = "runtime_db_down.txt"
	outdatedSnapshot     = "artisan-comp-snapshot-2 2 1 1 1 0 0 0 0\n"
	requestCases         = "requests.cases"
	fragmentCases        = "fragments.cases"

	staticCommandsGolden = "static_commands"
	phpCommandsGolden    = "php_commands"
	retryArgsGolden      = "retry_args"
	nativeCallGolden     = "native_call"
	helpArgsGolden       = "help_args"
	listArgsGolden       = "list_args"
	namespaceGolden      = "namespace"
	syncStoreGolden      = "sync_store_runtime"
	migratePathGolden    = "migrate_path"
	refreshCallsGolden   = "refresh_calls"
	ttlCallsGolden       = "ttl_calls"

	requestCommands   = "commands"
	requestSyncArgs   = "sync_args"
	requestSyncStore  = "sync_store"
	requestRetryArgs  = "retry_args"
	requestRetryQueue = "retry_queue"
	requestHelpArgs   = "help_args"
	requestListArgs   = "list_args"
	requestNamespace  = "namespace"
	requestMigrate    = "migrate_path"
	requestRetryAfter = "retry_after_id"
	liveTabCases      = "live_tabs.cases"
	liveTabFields     = 3
	nativeCases       = "native.cases"
	nativeFields      = 3

	fragmentStaticSyncArgs = "static_sync_args"
	fragmentStoreValue     = "store_value"
	fragmentSourceValue    = "source_value"
	fragmentRuntimeSource  = "runtime_source"
	fragmentDBDown         = "db_down_warning"

	testVersion   = "test"
	callSeparator = string(rune(token.CharSpace))
	callsJoin     = string(rune(token.CharNewline))
	scriptCall    = "script"
	phpNotFound   = "php: command not found"

	errWarning        = "warning: %v"
	errUnknownCase    = "%s: no case named %q"
	errArgsPrefix     = "args = %q, want prefix %q"
	errCatalogValues  = "catalog values missing: %q"
	errForegroundPHP  = "foreground ran php: %v"
	errLiveTab        = "%s=%q, Tab on %s: ran php = %v (%v), want %v"
	errRecached       = "php calls %v, want one _complete per distinct command line"
	errParseNative    = "ParseNative(%q) = %v, %v; want %v, an error: %v"
	errSpawned        = "spawned %v, want one refresh"
	errListAndRuntime = "php calls %v, want list then the runtime script"
	errSourceValues   = "source values missing after refresh: %q"
	errFreshReran     = "a fresh snapshot re-ran php: %v"
	errRefreshFailure = "Refresh error = %v, want the php failure reported"
	errNativeCalls    = "php calls %v, want list, the runtime script, then one _complete"
	errStaticRanPHP   = "php calls %v, want only the failed list"
	errMissingOutput  = "output %q lacks %q"
	errHasOutput      = "output %q has %q"
	errIdleRan        = "an idle-only refresh ran while the lock was held: %v"
)

type fakePHP struct {
	mu      sync.Mutex
	list    []byte
	native  []byte
	runtime []byte
	err     error
	calls   []string
}

func (f *fakePHP) Artisan(_ context.Context, _ project.Project, args ...string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, strings.Join(args, callSeparator))
	if f.err != nil {
		return nil, f.err
	}
	if args[0] == php.CompleteCommand {
		return f.native, nil
	}
	return f.list, nil
}

func (f *fakePHP) Script(_ context.Context, _ project.Project, _ []byte, args ...string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, strings.Join(append([]string{scriptCall}, args...), callSeparator))
	if f.err != nil {
		return nil, f.err
	}
	return f.runtime, nil
}

func (f *fakePHP) lists() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, call := range f.calls {
		if strings.HasPrefix(call, console.ListCommand) {
			n++
		}
	}
	return n
}

func (f *fakePHP) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

type harness struct {
	offset  time.Duration
	engine  *engine.Engine
	php     *fakePHP
	spawned [][]string
	dir     string
	cache   cache.Dir
}

func readFixture(tb testing.TB, name string) []byte {
	tb.Helper()
	data, err := os.ReadFile(filepath.Join(casefile.Dir, name))
	if err != nil {
		tb.Fatal(err)
	}
	return data
}

func fixtureProject(tb testing.TB) string {
	tb.Helper()
	dir, err := filepath.Abs(filepath.Join(casefile.Dir, projectFixture))
	if err != nil {
		tb.Fatal(err)
	}
	return dir
}

func namedCases(tb testing.TB, file string) map[string][]string {
	tb.Helper()
	cases := map[string][]string{}
	for _, c := range casefile.Read(tb, file) {
		cases[c[0]] = c[1:]
	}
	return cases
}

func named(tb testing.TB, cases map[string][]string, file, name string) []string {
	tb.Helper()
	c, ok := cases[name]
	if !ok {
		tb.Fatalf(errUnknownCase, file, name)
	}
	return c
}

func requests(tb testing.TB) func(name string) complete.Request {
	tb.Helper()
	cases := namedCases(tb, requestCases)
	return func(name string) complete.Request {
		tb.Helper()
		c := named(tb, cases, requestCases, name)
		return complete.Request{Current: casefile.Int(tb, c[0]), Words: c[1:]}
	}
}

func fragment(t *testing.T, name string) string {
	t.Helper()
	return named(t, namedCases(t, fragmentCases), fragmentCases, name)[0]
}

func checkGolden(t *testing.T, name, got string) {
	t.Helper()
	golden.Check(t, filepath.Join(casefile.Dir, name+golden.Extension), got)
}

func newHarness(t *testing.T, phpErr error, native engine.Native) *harness {
	t.Helper()
	return newHarnessWith(t, listFixture, phpErr, native)
}

func newHarnessWith(t *testing.T, listFile string, phpErr error, native engine.Native) *harness {
	t.Helper()
	fake := &fakePHP{list: readFixture(t, listFile), native: readFixture(t, nativeOutputFixture), runtime: readFixture(t, runtimeOutputFixture), err: phpErr}
	h := &harness{php: fake, dir: fixtureProject(t), cache: cache.Dir(t.TempDir())}
	h.engine = engine.New(engine.Config{
		Cache:   h.cache,
		Version: testVersion,
		PHP:     h.php,
		Native:  native,
		Now:     func() time.Time { return time.Now().Add(h.offset) },
		Spawn: func(args []string) error {
			h.spawned = append(h.spawned, args)
			return nil
		},
		Warn: func(err error) { t.Errorf(errWarning, err) },
		Env:  hostenvtest.Isolated(t, nil),
	})
	return h
}

func (h *harness) complete(t *testing.T, req complete.Request) string {
	t.Helper()
	var out bytes.Buffer
	if err := h.engine.Complete(h.dir, req, &out); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestColdTabServesStaticDefinitionsWithoutPHP(t *testing.T) {
	t.Parallel()

	request := requests(t)
	h := newHarness(t, nil, engine.NativeNever)
	checkGolden(t, staticCommandsGolden, h.complete(t, request(requestCommands)))
	got := h.complete(t, request(requestSyncArgs))
	if want := fragment(t, fragmentStaticSyncArgs); !strings.HasPrefix(got, want) {
		t.Errorf(errArgsPrefix, got, want)
	}
	if got := h.complete(t, request(requestSyncStore)); !strings.Contains(got, fragment(t, fragmentStoreValue)) {
		t.Errorf(errCatalogValues, got)
	}
	if h.php.count() != 0 {
		t.Errorf(errForegroundPHP, h.php.calls)
	}
	if len(h.spawned) != 1 || h.spawned[0][0] != engine.CommandRefreshIfIdle {
		t.Errorf(errSpawned, h.spawned)
	}
}

func TestRefreshUsesPHPThenServesWithoutIt(t *testing.T) {
	t.Parallel()

	request := requests(t)
	h := newHarness(t, nil, engine.NativeNever)
	if err := h.engine.Refresh(h.dir); err != nil {
		t.Fatal(err)
	}
	if h.php.count() != 2 {
		t.Fatalf(errListAndRuntime, h.php.calls)
	}
	checkGolden(t, phpCommandsGolden, h.complete(t, request(requestCommands)))
	if got := h.complete(t, request(requestSyncArgs)); !strings.Contains(got, fragment(t, fragmentSourceValue)) {
		t.Errorf(errSourceValues, got)
	}
	if err := h.engine.Refresh(h.dir); err != nil {
		t.Fatal(err)
	}
	if h.php.count() != 2 {
		t.Errorf(errFreshReran, h.php.calls)
	}
}

func TestRefreshFallsBackToStaticWhenPHPFails(t *testing.T) {
	t.Parallel()

	phpMissing := errors.New(phpNotFound)
	h := newHarness(t, phpMissing, engine.NativeNever)
	if err := h.engine.Refresh(h.dir); !errors.Is(err, phpMissing) {
		t.Fatalf(errRefreshFailure, err)
	}
	checkGolden(t, staticCommandsGolden, h.complete(t, requests(t)(requestCommands)))
	if h.php.count() != 1 {
		t.Errorf(errStaticRanPHP, h.php.calls)
	}
}

func TestRefreshPrecomputesRuntimeValues(t *testing.T) {
	t.Parallel()

	request := requests(t)
	h := newHarness(t, nil, engine.NativeAlways)
	if err := h.engine.Refresh(h.dir); err != nil {
		t.Fatal(err)
	}
	checkGolden(t, refreshCallsGolden, strings.Join(h.php.calls, callsJoin))
	calls := h.php.count()
	if got, want := h.complete(t, request(requestSyncArgs)), fragment(t, fragmentRuntimeSource); !strings.Contains(got, want) {
		t.Errorf(errMissingOutput, got, want)
	}
	checkGolden(t, syncStoreGolden, h.complete(t, request(requestSyncStore)))
	if h.php.count() != calls {
		t.Errorf(errForegroundPHP, h.php.calls[calls:])
	}
}

func TestMigrationStatusesDescribeMigrations(t *testing.T) {
	t.Parallel()

	h := newHarness(t, nil, engine.NativeNever)
	if err := h.engine.Refresh(h.dir); err != nil {
		t.Fatal(err)
	}
	checkGolden(t, migratePathGolden, h.complete(t, requests(t)(requestMigrate)))
}

func TestUnreachableDatabaseIsADoctorWarning(t *testing.T) {
	t.Parallel()

	h := newHarness(t, nil, engine.NativeNever)
	h.php.runtime = readFixture(t, dbDownFixture)
	if err := h.engine.Refresh(h.dir); err != nil {
		t.Fatal(err)
	}
	if got, status := h.complete(t, requests(t)(requestMigrate)), fragment(t, fragmentDBDown); strings.Contains(got, status) {
		t.Errorf(errHasOutput, got, status)
	}
	var report bytes.Buffer
	h.engine.Doctor(h.dir, engine.DoctorInfo{PHP: defaultPHP}, &report)
	if want := fragment(t, fragmentDBDown); !strings.Contains(report.String(), want) {
		t.Errorf(errMissingOutput, report.String(), want)
	}
}

func TestMigrationStatusesExpire(t *testing.T) {
	t.Parallel()

	h := newHarness(t, nil, engine.NativeNever)
	for _, offset := range []time.Duration{0, time.Minute / 2, 2 * time.Minute} {
		h.offset = offset
		if err := h.engine.Refresh(h.dir); err != nil {
			t.Fatal(err)
		}
	}
	checkGolden(t, ttlCallsGolden, strings.Join(h.php.calls, callsJoin))
}

func TestOutdatedSnapshotIsReplacedWithoutWarning(t *testing.T) {
	t.Parallel()

	h := newHarness(t, nil, engine.NativeNever)
	if err := h.cache.Ensure(); err != nil {
		t.Fatal(err)
	}
	path := h.cache.Project(h.dir, testVersion).Path(cache.SuffixSnapshot)
	if err := os.WriteFile(path, []byte(outdatedSnapshot), 0o600); err != nil {
		t.Fatal(err)
	}
	checkGolden(t, staticCommandsGolden, h.complete(t, requests(t)(requestCommands)))
	if err := h.engine.Refresh(h.dir); err != nil {
		t.Fatal(err)
	}
	checkGolden(t, phpCommandsGolden, h.complete(t, requests(t)(requestCommands)))
}

func defaultPHP(project.Project) (php.Resolved, error) {
	return php.Resolved{Exec: php.Exec{Binary: php.Default}}, nil
}

func TestNativeValuesAreCached(t *testing.T) {
	t.Parallel()

	request := requests(t)
	h := newHarness(t, nil, engine.NativeAlways)
	if err := h.engine.Refresh(h.dir); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		checkGolden(t, retryArgsGolden, h.complete(t, request(requestRetryArgs)))
	}
	if h.php.count() != 3 {
		t.Errorf(errNativeCalls, h.php.calls)
	}
	h.complete(t, request(requestRetryAfter))
	h.complete(t, request(requestRetryArgs))
	if h.php.count() != 4 {
		t.Errorf(errRecached, h.php.calls)
	}
}

func TestParseNative(t *testing.T) {
	t.Parallel()

	for _, c := range casefile.Fixed(t, nativeCases, nativeFields) {
		got, err := engine.ParseNative(c[0], true)
		want, _ := engine.ParseNative(c[1], true)
		if rejected := casefile.Bool(t, c[2]); got != want || (err != nil) != rejected {
			t.Errorf(errParseNative, c[0], got, err, want, rejected)
		}
	}
}

func TestLiveCompletionRunsWhereOnlyAClosureCanAnswer(t *testing.T) {
	t.Parallel()

	request := requests(t)
	for _, c := range casefile.Fixed(t, liveTabCases, liveTabFields) {
		native, err := engine.ParseNative(c[0], true)
		if err != nil {
			t.Fatal(err)
		}
		h := newHarness(t, nil, native)
		if err := h.engine.Refresh(h.dir); err != nil {
			t.Fatal(err)
		}
		before := h.php.count()
		h.complete(t, request(c[1]))
		if got, want := h.php.count() > before, casefile.Bool(t, c[2]); got != want {
			t.Errorf(errLiveTab, engine.EnvNative, c[0], c[1], got, h.php.calls[before:], want)
		}
	}
}

func TestNativeBridgePassesWordsAsAttachedInputs(t *testing.T) {
	t.Parallel()

	h := newHarness(t, nil, engine.NativeAlways)
	if err := h.engine.Refresh(h.dir); err != nil {
		t.Fatal(err)
	}
	h.complete(t, requests(t)(requestRetryQueue))
	checkGolden(t, nativeCallGolden, h.php.calls[len(h.php.calls)-1])
}

func TestHelpAndListCompleteCommandsAndNamespaces(t *testing.T) {
	t.Parallel()

	request := requests(t)
	h := newHarnessWith(t, listBuiltinsFixture, nil, engine.NativeNever)
	if err := h.engine.Refresh(h.dir); err != nil {
		t.Fatal(err)
	}
	checkGolden(t, helpArgsGolden, h.complete(t, request(requestHelpArgs)))
	checkGolden(t, listArgsGolden, h.complete(t, request(requestListArgs)))
}

func TestRefreshIfIdleSkipsWhileAnotherRefreshRuns(t *testing.T) {
	t.Parallel()

	h := newHarness(t, nil, engine.NativeNever)
	if err := h.cache.Ensure(); err != nil {
		t.Fatal(err)
	}
	held, err := os.OpenFile(h.cache.Project(h.dir, testVersion).Path(cache.SuffixLock), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	if err := syscall.Flock(int(held.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	if err := h.engine.RefreshIfIdle(h.dir, requests(t)(requestCommands)); err != nil {
		t.Fatal(err)
	}
	if h.php.count() != 0 {
		t.Errorf(errIdleRan, h.php.calls)
	}
}

func TestUnknownCommandOffersItsNamespace(t *testing.T) {
	t.Parallel()

	h := newHarness(t, nil, engine.NativeNever)
	checkGolden(t, namespaceGolden, h.complete(t, requests(t)(requestNamespace)))
}
