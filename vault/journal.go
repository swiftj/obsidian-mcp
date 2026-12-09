package vault

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// DefaultJournalCap is the journal's default size cap: 500 MB (D-001).
const DefaultJournalCap int64 = 500 << 20

// DefaultJournalDir returns ~/.local/state/obs-mcp/journal.
func DefaultJournalDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("vault: journal: %w", err)
	}
	return filepath.Join(home, ".local", "state", "obs-mcp", "journal"), nil
}

// Journal keeps the previous bytes of every change, outside the vault, so a
// change can be undone (V-JRN-01). Entries are pruned oldest first once the
// journal grows past its cap (V-JRN-02). One Journal can serve several vaults.
type Journal struct {
	root *os.Root
	cap  int64
	mu   sync.Mutex
	seq  uint64
	// lockf is flocked around every operation, so several processes can
	// share one journal folder (V-JRN-04).
	lockf *os.File
	// open, when set, opens the folder on first use (V-JRN-05).
	open   func() (*Journal, error)
	openMu sync.Mutex
}

// JournalEntry describes one recorded change.
type JournalEntry struct {
	ID         string    `json:"id"`
	Vault      string    `json:"vault"`
	Op         string    `json:"op"` // create, replace, trash, restore or move
	Path       string    `json:"path"`
	NewPath    string    `json:"new_path,omitempty"` // where trash, restore and move put the file
	Time       time.Time `json:"time"`
	ETagBefore string    `json:"etag_before,omitempty"` // "" when the file did not exist
	ETagAfter  string    `json:"etag_after,omitempty"`  // the file's etag after the change
	HasData    bool      `json:"has_data"`              // whether the previous bytes are kept
	// Batch groups the entries of one change set; Undo reverses them together.
	Batch     string `json:"batch,omitempty"`
	BatchSize int    `json:"batch_size,omitempty"` // entries in the batch
}

// OpenJournal opens or creates the journal folder dir. capBytes <= 0 means
// DefaultJournalCap.
func OpenJournal(dir string, capBytes int64) (*Journal, error) {
	if capBytes <= 0 {
		capBytes = DefaultJournalCap
	}
	if err := os.MkdirAll(dir, 0o700); err != nil { //nolint:gosec // the journal folder is the owner's setting
		return nil, fmt.Errorf("vault: journal: %w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("vault: journal: %w", err)
	}
	lockf, err := root.OpenFile(journalLockName, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		_ = root.Close()
		return nil, fmt.Errorf("vault: journal: %w", err)
	}
	return &Journal{root: root, cap: capBytes, lockf: lockf}, nil
}

// LazyJournal returns a journal whose folder is opened by open the first
// time a change is recorded or undone, so reading a vault never needs the
// journal folder (V-JRN-05). A failed open is tried again on the next use.
func LazyJournal(open func() (*Journal, error)) *Journal {
	return &Journal{open: open}
}

// TempJournalDir returns the fallback journal folder in the system temp
// folder, named for the user so that users of a shared temp folder don't
// meet.
func TempJournalDir() string {
	return filepath.Join(os.TempDir(), fmt.Sprintf("obs-mcp-journal-%d", os.Getuid()))
}

// OpenTempJournal opens the journal in TempJournalDir. It refuses a folder
// that is a link, belongs to someone else or is open to other users, since
// the journal holds note text.
func OpenTempJournal(capBytes int64) (*Journal, error) {
	dir := TempJournalDir()
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, fmt.Errorf("vault: journal: %w", err)
	}
	if err := checkPrivateDir(dir); err != nil {
		return nil, fmt.Errorf("vault: journal: %w", err)
	}
	return OpenJournal(dir, capBytes)
}

// ensure opens a lazy journal's folder.
func (j *Journal) ensure() error {
	j.openMu.Lock()
	defer j.openMu.Unlock()
	if j.root != nil {
		return nil
	}
	if j.open == nil {
		return errors.New("vault: journal: closed")
	}
	o, err := j.open()
	if err != nil {
		return err
	}
	j.root, j.cap, j.lockf = o.root, o.cap, o.lockf
	return nil
}

// journalLockName is the lock file in the journal folder. Entries live in
// folders, so listings skip it.
const journalLockName = "lock"

// Close releases the journal's lock file and folder handle.
func (j *Journal) Close() error {
	j.openMu.Lock()
	defer j.openMu.Unlock()
	j.open = nil
	if j.root == nil {
		return nil // a lazy journal that was never used
	}
	return errors.Join(j.lockf.Close(), j.root.Close())
}

// lock takes the journal for this goroutine and this process. Other
// processes using the same folder wait in flockFile. It opens a lazy
// journal first; after an error the journal is not locked.
func (j *Journal) lock() error {
	if err := j.ensure(); err != nil {
		return err
	}
	j.mu.Lock()
	flockFile(j.lockf)
	return nil
}

func (j *Journal) unlock() {
	funlockFile(j.lockf)
	j.mu.Unlock()
}

// vaultKey names a vault's journal folder: its name plus a hash of its
// absolute path, so two vaults with the same name don't mix.
func vaultKey(v *Vault) string {
	sum := sha256.Sum256([]byte(v.dir))
	name := strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r < 0x20 {
			return '_'
		}
		return r
	}, v.name)
	return strings.TrimLeft(name, ".") + "-" + hex.EncodeToString(sum[:4])
}

// record stores e and the previous bytes, then prunes. It returns the
// entry's folder so a failed change can drop it again.
func (j *Journal) record(v *Vault, e JournalEntry, before []byte) (string, error) {
	if err := j.lock(); err != nil {
		return "", err
	}
	defer j.unlock()
	e.Vault = v.name
	e.Time = time.Now().UTC()
	e.HasData = before != nil
	key := vaultKey(v)
	if err := j.root.MkdirAll(key, 0o700); err != nil {
		return "", fmt.Errorf("vault: journal: %w", err)
	}
	// Mkdir, not MkdirAll: an ID another process already took is never
	// reused, so two changes can't share an entry.
	var dir string
	for {
		j.seq++
		e.ID = fmt.Sprintf("%020d-%06d", e.Time.UnixNano(), j.seq%1_000_000)
		dir = path.Join(key, e.ID)
		err := j.root.Mkdir(dir, 0o700)
		if err == nil {
			break
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", fmt.Errorf("vault: journal: %w", err)
		}
	}
	meta, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		return "", err
	}
	if before != nil {
		if err := j.root.WriteFile(path.Join(dir, "data"), before, 0o600); err != nil {
			_ = j.root.RemoveAll(dir)
			return "", fmt.Errorf("vault: journal: %w", err)
		}
	}
	if err := j.root.WriteFile(path.Join(dir, "meta.json"), meta, 0o600); err != nil {
		_ = j.root.RemoveAll(dir)
		return "", fmt.Errorf("vault: journal: %w", err)
	}
	if err := j.prune(); err != nil {
		return "", err
	}
	return dir, nil
}

// drop removes an entry recorded for a change that then failed.
func (j *Journal) drop(dir string) {
	if j.lock() != nil {
		return
	}
	defer j.unlock()
	_ = j.root.RemoveAll(dir)
}

type entryDir struct {
	dir  string // <vault key>/<id>
	id   string
	size int64
}

func (j *Journal) entryDirs(vaultKey string) ([]entryDir, error) {
	var out []entryDir
	keys := []string{vaultKey}
	if vaultKey == "" {
		ents, err := fs.ReadDir(j.root.FS(), ".")
		if err != nil {
			return nil, err
		}
		keys = keys[:0]
		for _, e := range ents {
			if e.IsDir() {
				keys = append(keys, e.Name())
			}
		}
	}
	for _, k := range keys {
		ents, err := fs.ReadDir(j.root.FS(), k)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, e := range ents {
			if !e.IsDir() {
				continue
			}
			d := path.Join(k, e.Name())
			var size int64
			for _, f := range []string{"meta.json", "data"} {
				if fi, err := j.root.Lstat(path.Join(d, f)); err == nil {
					size += fi.Size()
				}
			}
			out = append(out, entryDir{dir: d, id: e.Name(), size: size})
		}
	}
	slices.SortFunc(out, func(a, b entryDir) int { return strings.Compare(a.id, b.id) })
	return out, nil
}

// prune removes the oldest entries, across all vaults, until the journal is
// within its cap. The caller holds the journal lock.
func (j *Journal) prune() error {
	ents, err := j.entryDirs("")
	if err != nil {
		return fmt.Errorf("vault: journal: %w", err)
	}
	var total int64
	for _, e := range ents {
		total += e.size
	}
	for i := 0; total > j.cap && i < len(ents)-1; i++ { // always keep the newest
		if err := j.root.RemoveAll(ents[i].dir); err != nil {
			return fmt.Errorf("vault: journal: %w", err)
		}
		total -= ents[i].size
	}
	return nil
}

// Entries returns v's journal entries, newest first.
func (j *Journal) Entries(v *Vault) ([]JournalEntry, error) {
	if err := j.lock(); err != nil {
		return nil, err
	}
	defer j.unlock()
	dirs, err := j.entryDirs(vaultKey(v))
	if err != nil {
		return nil, fmt.Errorf("vault: journal: %w", err)
	}
	out := make([]JournalEntry, 0, len(dirs))
	for i := len(dirs) - 1; i >= 0; i-- {
		b, err := j.root.ReadFile(path.Join(dirs[i].dir, "meta.json"))
		if err != nil {
			continue // pruned or half-written
		}
		var e JournalEntry
		if json.Unmarshal(b, &e) == nil {
			out = append(out, e)
		}
	}
	return out, nil
}

// Data returns the previous bytes kept for entry id of v.
func (j *Journal) Data(v *Vault, id string) ([]byte, error) {
	if strings.ContainsAny(id, "/\\") || id == "" || id[0] == '.' {
		return nil, fmt.Errorf("vault: journal: bad entry id %q", id)
	}
	if err := j.lock(); err != nil {
		return nil, err
	}
	defer j.unlock()
	b, err := j.root.ReadFile(path.Join(vaultKey(v), id, "data"))
	if err != nil {
		return nil, fmt.Errorf("vault: journal: %w", err)
	}
	return b, nil
}
