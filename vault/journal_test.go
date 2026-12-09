package vault

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestJournalRecords(t *testing.T) {
	// V-JRN-01: every change keeps the previous bytes outside the vault.
	ctx := context.Background()
	jdir := filepath.Join(t.TempDir(), "journal")
	j, err := OpenJournal(jdir, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = j.Close() })
	if j.cap != DefaultJournalCap || DefaultJournalCap != 500<<20 {
		t.Errorf("V-JRN-02 default cap = %d", j.cap)
	}
	v, dir := openBasic(t, Options{Journal: j})
	if strings.HasPrefix(jdir, dir) {
		t.Fatal("journal inside the vault")
	}

	f := mustRead(t, v, "Other.md")
	if _, err := v.Replace(ctx, "Other.md", []byte("v2\n"), f.ETag, WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Create(ctx, "New.md", []byte("n\n"), WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	w := mustRead(t, v, "Welcome.md")
	if _, err := v.Trash(ctx, "Welcome.md", w.ETag, WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Replace(ctx, "Other.md", []byte("dry\n"), ETag([]byte("v2\n")), WriteOptions{DryRun: true}); err != nil {
		t.Fatal(err)
	}

	ents, err := j.Entries(v)
	if err != nil {
		t.Fatal(err)
	}
	var ops []string
	for _, e := range ents {
		ops = append(ops, e.Op+":"+e.Path)
	}
	if strings.Join(ops, " ") != "trash:Welcome.md create:New.md replace:Other.md" {
		t.Fatalf("V-JRN-01 entries (newest first) = %v", ops)
	}
	if got, err := j.Data(v, ents[2].ID); err != nil || string(got) != string(f.Data) {
		t.Errorf("V-JRN-01 replace kept %q, %v; want %q", got, err, f.Data)
	}
	if got, err := j.Data(v, ents[0].ID); err != nil || string(got) != string(w.Data) {
		t.Errorf("V-JRN-01 trash kept %q, %v", got, err)
	}
	if ents[0].NewPath != ".trash/Welcome.md" || ents[2].ETagBefore != f.ETag || ents[1].HasData {
		t.Errorf("V-JRN-01 entry metadata = %+v", ents)
	}
	if _, err := j.Data(v, "../x"); err == nil {
		t.Error("journal Data accepted a path")
	}

	// A second vault with the same folder name keeps its own entries.
	other := filepath.Join(t.TempDir(), filepath.Base(dir))
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	v2, err := Open(ctx, other, Options{Journal: j})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = v2.Close() }()
	if e2, _ := j.Entries(v2); len(e2) != 0 {
		t.Errorf("V-JRN-01 entries leaked between vaults: %v", e2)
	}
}

func TestJournalPrune(t *testing.T) {
	// V-JRN-02: past the cap, the oldest entries are pruned first.
	ctx := context.Background()
	j, err := OpenJournal(filepath.Join(t.TempDir(), "j"), 3000)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = j.Close() }()
	v, _ := openBasic(t, Options{Journal: j})
	body := []byte(strings.Repeat("x", 1000) + "\n")
	tag := mustRead(t, v, "Other.md").ETag
	for i := range 6 {
		next := append([]byte{byte('a' + i)}, body...)
		if _, err := v.Replace(ctx, "Other.md", next, tag, WriteOptions{}); err != nil {
			t.Fatal(err)
		}
		tag = ETag(next)
	}
	ents, err := j.Entries(v)
	if err != nil {
		t.Fatal(err)
	}
	dirs, _ := j.entryDirs("")
	var total int64
	for _, d := range dirs {
		total += d.size
	}
	if total > 3000 || len(ents) == 0 || len(ents) >= 6 {
		t.Fatalf("V-JRN-02 %d entries, %d bytes after pruning (cap 3000)", len(ents), total)
	}
	newest, _ := j.Data(v, ents[0].ID)
	if newest[0] != 'e' {
		t.Errorf("V-JRN-02 newest entry kept %q; want the bytes before the last write", newest[:1])
	}
}

func TestDefaultJournalDir(t *testing.T) {
	// V-JRN-01: the default lives in ~/.local/state/obs-mcp/journal.
	d, err := DefaultJournalDir()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(d, filepath.Join(".local", "state", "obs-mcp", "journal")) {
		t.Errorf("V-JRN-01 default journal dir = %s", d)
	}
}

// recordMany records n replace entries whose data and ETagBefore both carry
// tag, so a merged or half-written entry shows up as a mismatch.
func recordMany(t *testing.T, j *Journal, v *Vault, tag string, n int) {
	t.Helper()
	for i := range n {
		mark := fmt.Sprintf("%s-%d", tag, i)
		if _, err := j.record(v, JournalEntry{Op: "replace", Path: "Other.md", ETagBefore: mark}, []byte(mark)); err != nil {
			t.Error(err)
			return
		}
	}
}

// checkJournal asserts the journal holds exactly want entries, each with the
// data it was recorded with.
func checkJournal(t *testing.T, j *Journal, v *Vault, want int) {
	t.Helper()
	ents, err := j.Entries(v)
	if err != nil {
		t.Fatal(err)
	}
	if len(ents) != want {
		t.Fatalf("entries = %d, want %d", len(ents), want)
	}
	seen := map[string]bool{}
	for _, e := range ents {
		if seen[e.ETagBefore] {
			t.Errorf("entry %s recorded twice", e.ETagBefore)
		}
		seen[e.ETagBefore] = true
		data, err := j.Data(v, e.ID)
		if err != nil || string(data) != e.ETagBefore {
			t.Errorf("entry %s holds %q (%v)", e.ETagBefore, data, err)
		}
	}
}

func TestJournalSharedHandles(t *testing.T) {
	// V-JRN-04: two handles on one journal folder, as two processes have,
	// neither lose nor merge entries.
	jdir := filepath.Join(t.TempDir(), "journal")
	v, _ := openBasic(t, Options{})
	const writers, each = 4, 25
	var wg sync.WaitGroup
	for w := range writers {
		j, err := OpenJournal(jdir, 0)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = j.Close() })
		wg.Go(func() { recordMany(t, j, v, fmt.Sprintf("w%d", w), each) })
	}
	wg.Wait()
	j, err := OpenJournal(jdir, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = j.Close() })
	checkJournal(t, j, v, writers*each)
}

func TestJournalSharedProcesses(t *testing.T) {
	// V-JRN-04: separate processes share one journal folder safely. The
	// children are this test binary, re-run as journal writers.
	if tag := os.Getenv("OBS_MCP_TEST_JOURNAL_WRITER"); tag != "" {
		v, err := Open(context.Background(), os.Getenv("OBS_MCP_TEST_VAULT"), Options{})
		if err != nil {
			t.Fatal(err)
		}
		j, err := OpenJournal(os.Getenv("OBS_MCP_TEST_JOURNAL"), 0)
		if err != nil {
			t.Fatal(err)
		}
		recordMany(t, j, v, tag, 25)
		_ = j.Close()
		return
	}
	jdir := filepath.Join(t.TempDir(), "journal")
	v, dir := openBasic(t, Options{})
	const procs = 3
	cmds := make([]*exec.Cmd, procs)
	for i := range cmds {
		c := exec.Command(os.Args[0], "-test.run=^TestJournalSharedProcesses$")
		c.Env = append(os.Environ(),
			fmt.Sprintf("OBS_MCP_TEST_JOURNAL_WRITER=p%d", i),
			"OBS_MCP_TEST_VAULT="+dir, "OBS_MCP_TEST_JOURNAL="+jdir)
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		cmds[i] = c
	}
	for _, c := range cmds {
		if err := c.Wait(); err != nil {
			t.Fatalf("writer process: %v", err)
		}
	}
	j, err := OpenJournal(jdir, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = j.Close() })
	checkJournal(t, j, v, procs*25)
}

func TestLazyJournal(t *testing.T) {
	// V-JRN-05: the journal folder is opened by the first change, never by
	// reading, and a journal that can't be opened stops the change.
	ctx := context.Background()
	jdir := filepath.Join(t.TempDir(), "journal")
	opens, fail := 0, true
	j := LazyJournal(func() (*Journal, error) {
		opens++
		if fail {
			return nil, fmt.Errorf("no journal today")
		}
		return OpenJournal(jdir, 0)
	})
	v, dir := openBasic(t, Options{Journal: j})
	f := mustRead(t, v, "Other.md")
	for _, err := range v.List(ctx, "", true) {
		if err != nil {
			t.Fatal(err)
		}
	}
	if opens != 0 {
		t.Fatalf("V-JRN-05 reading opened the journal %d times", opens)
	}
	if _, err := os.Stat(jdir); err == nil {
		t.Fatal("V-JRN-05 reading created the journal folder")
	}

	// A change with no journal is refused and leaves the file alone.
	_, err := v.Replace(ctx, "Other.md", []byte("v2\n"), f.ETag, WriteOptions{})
	if err == nil || !strings.Contains(err.Error(), "no journal today") {
		t.Fatalf("V-JRN-05 replace with a broken journal: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "Other.md")); string(got) != string(f.Data) {
		t.Error("V-JRN-05 the file changed though the journal failed")
	}
	if _, err := v.Create(ctx, "New.md", []byte("n\n"), WriteOptions{}); err == nil {
		t.Error("V-JRN-05 create with a broken journal succeeded")
	}
	if _, err := v.Undo(ctx, WriteOptions{}); err == nil {
		t.Error("V-JRN-05 undo with a broken journal succeeded")
	}

	// The open is tried again, and from then on the journal works.
	fail = false
	before := opens
	if _, err := v.Replace(ctx, "Other.md", []byte("v2\n"), f.ETag, WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Create(ctx, "New.md", []byte("n\n"), WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	if opens != before+1 {
		t.Errorf("V-JRN-05 the journal was opened %d times; want once", opens-before)
	}
	ents, err := j.Entries(v)
	if err != nil || len(ents) != 2 {
		t.Fatalf("entries = %d, %v", len(ents), err)
	}
	if err := j.Close(); err != nil {
		t.Fatal(err)
	}

	// Closing a journal that was never used is fine.
	if err := LazyJournal(func() (*Journal, error) { t.Error("opened"); return nil, nil }).Close(); err != nil {
		t.Error(err)
	}
}

func TestOpenTempJournal(t *testing.T) {
	// V-JRN-05: the fallback journal is a private folder in the temp
	// folder; anything else there is refused.
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	dir := TempJournalDir()
	if filepath.Dir(dir) != tmp || !strings.HasSuffix(dir, fmt.Sprint("-", os.Getuid())) {
		t.Fatalf("temp journal dir = %s", dir)
	}
	for range 2 { // made, then reused
		j, err := OpenTempJournal(0)
		if err != nil {
			t.Fatal(err)
		}
		_ = j.Close()
	}
	if fi, err := os.Lstat(dir); err != nil || fi.Mode().Perm() != 0o700 {
		t.Fatalf("temp journal: %v, %v", fi, err)
	}
	if err := os.Chmod(dir, 0o755); err != nil { //nolint:gosec // the unsafe mode under test
		t.Fatal(err)
	}
	if _, err := OpenTempJournal(0); err == nil || !strings.Contains(err.Error(), "open to other users") {
		t.Errorf("V-JRN-05 a folder open to others: %v", err)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), dir); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenTempJournal(0); err == nil || !strings.Contains(err.Error(), "not a folder") {
		t.Errorf("V-JRN-05 a link in place of the folder: %v", err)
	}
}
