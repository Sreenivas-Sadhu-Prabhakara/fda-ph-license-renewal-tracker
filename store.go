package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/sreenivas-sadhu-prabhakara/fda-ph-license-renewal-tracker/internal/licences"
)

// Store keeps the licence register in one plain JSON file, and the document
// vault in one folder beside it.
//
// There is no database and no server. Both sit wherever the operator points
// -data at, so they can live in a folder that is already being backed up or on
// a drive that goes home at night. Writes go to a temporary file in the same
// directory and are then renamed over the old one, so a crash, a full disk or
// a closed laptop leaves the previous good file intact rather than half of a
// new one.
//
// Everything written here is owner-readable only: the data file 0600, the
// vault folder 0700, each stored document 0600. The README says plainly who
// that means.
type Store struct {
	mu       sync.RWMutex
	path     string
	vaultDir string
	register *licences.Register
}

// OpenStore loads the data file, or starts an empty register if there is not
// one yet. It does not create the file or the vault folder until something is
// saved, so running the tool to look at it leaves nothing behind.
func OpenStore(path string) (*Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("data file %s: %w", path, err)
	}
	s := &Store{
		path:     absolute,
		vaultDir: vaultDirFor(absolute),
		register: licences.New(),
	}

	raw, err := os.ReadFile(absolute)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the data file %s: %w", absolute, err)
	}
	if len(raw) == 0 {
		return s, nil
	}
	loaded := licences.New()
	if err := json.Unmarshal(raw, loaded); err != nil {
		return nil, fmt.Errorf("the data file %s is not valid JSON: %w", absolute, err)
	}
	loaded.Normalise()
	s.register = loaded
	return s, nil
}

// vaultDirFor is the folder the documents live in: the data file's name without
// its extension, plus "-vault". Keeping it beside the data file means one copy
// backs up both.
func vaultDirFor(dataPath string) string {
	base := filepath.Base(dataPath)
	if ext := filepath.Ext(base); ext != "" {
		base = strings.TrimSuffix(base, ext)
	}
	return filepath.Join(filepath.Dir(dataPath), base+"-vault")
}

// Path is where the data file lives, printed at startup and shown in the
// interface so the operator always knows which file they are editing.
func (s *Store) Path() string { return s.path }

// VaultDir is where the stored documents live.
func (s *Store) VaultDir() string { return s.vaultDir }

// Read runs fn against the register under a read lock. fn must not keep the
// pointer or change anything behind it.
func (s *Store) Read(fn func(r *licences.Register)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.register)
}

// Write runs fn against the register under a write lock and saves the file if
// fn succeeds. Nothing is saved if fn fails, and the domain validates every
// edit before it touches a row, so a rejected edit leaves memory untouched too.
func (s *Store) Write(fn func(r *licences.Register) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(s.register); err != nil {
		return err
	}
	return s.save()
}

// save writes the data file atomically: a temporary file in the same directory,
// flushed to disk, then renamed over the target.
func (s *Store) save() error {
	raw, err := json.MarshalIndent(s.register, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode the register: %w", err)
	}
	raw = append(raw, '\n')
	return writeFileAtomically(s.path, raw)
}

// writeFileAtomically is the one write path in this tool. The 0600 is not
// decoration: the register holds the licence numbers of somebody's business and
// the index of their stored documents.
func writeFileAtomically(path string, raw []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("could not create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("could not write beside %s: %w", path, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // harmless once the rename has happened

	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("could not set permissions on %s: %w", tmpName, err)
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("could not write %s: %w", tmpName, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("could not flush %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("could not close %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("could not replace %s: %w", path, err)
	}
	return nil
}

// AddDocument stores one document in the vault and files it on the register.
//
// The bytes are read first, hashed and written under the document's opaque
// identifier; only then is the register updated. If the register refuses the
// document the file is removed again, so the vault folder and the index cannot
// drift apart. Nothing about the document is logged.
func (s *Store) AddDocument(doc licences.VaultDoc, body io.Reader) (licences.VaultDoc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := os.MkdirAll(s.vaultDir, 0o700); err != nil {
		return doc, fmt.Errorf("could not create the vault folder: %w", err)
	}
	// The vault folder may pre-date this version of the tool, or have been
	// created by a copy, so its permissions are set every time rather than
	// only at creation.
	if err := os.Chmod(s.vaultDir, 0o700); err != nil {
		return doc, fmt.Errorf("could not set permissions on the vault folder: %w", err)
	}

	target := filepath.Join(s.vaultDir, doc.StoredName())
	if _, err := os.Stat(target); err == nil {
		return doc, fmt.Errorf("a file with that identifier is already in the vault")
	}

	tmp, err := os.CreateTemp(s.vaultDir, "incoming-*")
	if err != nil {
		return doc, fmt.Errorf("could not write to the vault: %w", err)
	}
	tmpName := tmp.Name()
	removeTmp := true
	defer func() {
		if removeTmp {
			os.Remove(tmpName)
		}
	}()

	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return doc, fmt.Errorf("could not set permissions in the vault: %w", err)
	}
	sum := sha256.New()
	// One byte over the cap is read deliberately, so a file at exactly the
	// limit is accepted and one above it is refused rather than silently cut.
	written, err := io.Copy(io.MultiWriter(tmp, sum), io.LimitReader(body, licences.MaxVaultFileBytes+1))
	if err != nil {
		tmp.Close()
		return doc, fmt.Errorf("could not read that file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return doc, fmt.Errorf("could not flush the vault file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return doc, fmt.Errorf("could not close the vault file: %w", err)
	}
	if written == 0 {
		return doc, fmt.Errorf("that file is empty")
	}
	if written > licences.MaxVaultFileBytes {
		return doc, fmt.Errorf("that file is larger than the %d MiB this vault takes", licences.MaxVaultFileBytes>>20)
	}

	doc.Bytes = written
	doc.SHA256 = hex.EncodeToString(sum.Sum(nil))

	if err := os.Rename(tmpName, target); err != nil {
		return doc, fmt.Errorf("could not place the file in the vault: %w", err)
	}
	removeTmp = false

	if err := s.register.AddVaultDoc(doc); err != nil {
		os.Remove(target)
		return doc, err
	}
	if err := s.save(); err != nil {
		// The register in memory now has a document the data file does not.
		// Put both back the way they were rather than leaving them disagreeing.
		if _, rollbackErr := s.register.RemoveVaultDoc(doc.ID); rollbackErr == nil {
			os.Remove(target)
		}
		return doc, err
	}
	return doc, nil
}

// OpenDocument opens a stored document for reading, after checking that the
// register knows about it. A file in the folder that the register does not
// index is not served: the index is the authority on what is in the vault.
func (s *Store) OpenDocument(id string) (*os.File, licences.VaultDoc, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	doc, ok := s.register.FindVaultDoc(id)
	if !ok {
		return nil, doc, fmt.Errorf("no document in the vault has that identifier")
	}
	file, err := os.Open(filepath.Join(s.vaultDir, doc.StoredName()))
	if err != nil {
		// Loudly. A document the index promises and the folder does not hold
		// is a failure the operator has to know about — it means a file was
		// moved or deleted outside the tool — and it must never read as an
		// empty or missing document.
		return nil, doc, fmt.Errorf("the vault index has %q but the file is not in %s — it was moved or deleted outside this tool", doc.Title, s.vaultDir)
	}
	return file, doc, nil
}

// DeleteDocument removes a document from the index and the file from the vault.
// The index is updated first: a file left behind is recoverable, an index
// pointing at nothing is not.
func (s *Store) DeleteDocument(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	doc, err := s.register.RemoveVaultDoc(id)
	if err != nil {
		return err
	}
	if err := s.save(); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(s.vaultDir, doc.StoredName())); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("the document is off the register, but its file could not be deleted: %w", err)
	}
	return nil
}

// VerifyDocument re-reads a stored file and compares its SHA-256 with the one
// recorded when it went in. It answers whether the file on disk is the one the
// operator put there — a checksum, not a tamper-evident chain, and the
// interface says so.
func (s *Store) VerifyDocument(id string) (matches bool, recorded, found string, err error) {
	file, doc, err := s.OpenDocument(id)
	if err != nil {
		return false, "", "", err
	}
	defer file.Close()

	sum := sha256.New()
	if _, err := io.Copy(sum, file); err != nil {
		return false, doc.SHA256, "", fmt.Errorf("could not read the stored file: %w", err)
	}
	found = hex.EncodeToString(sum.Sum(nil))
	return found == doc.SHA256, doc.SHA256, found, nil
}
