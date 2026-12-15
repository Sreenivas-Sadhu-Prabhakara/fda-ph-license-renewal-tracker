package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/fda-ph-license-renewal-tracker/internal/licences"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "register.json"))
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	return store
}

func TestOpenStoreLeavesNothingBehindUntilSomethingIsSaved(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "register.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("opening the store created the data file before anything was saved")
	}
	if _, err := os.Stat(store.VaultDir()); !os.IsNotExist(err) {
		t.Fatal("opening the store created the vault folder before anything was saved")
	}
	if store.VaultDir() != filepath.Join(dir, "register-vault") {
		t.Fatalf("vault folder = %s, want it beside the data file", store.VaultDir())
	}
}

func TestSaveIsOwnerOnlyAndSurvivesAReopen(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "register.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	if err := store.Write(func(r *licences.Register) error {
		r.Holder.Name = "Botika ng Barangay"
		_, err := r.AddPreset(licences.KindFDALTO)
		return err
	}); err != nil {
		t.Fatalf("Write: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	// The register holds the licence numbers of somebody's business.
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("the data file is mode %04o, want 0600", perm)
	}

	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	reopened.Read(func(r *licences.Register) {
		if r.Holder.Name != "Botika ng Barangay" {
			t.Fatalf("the holder did not survive: %q", r.Holder.Name)
		}
		if _, found := r.Find(licences.KindFDALTO); !found {
			t.Fatal("the licence did not survive")
		}
	})
}

func TestOpenStoreRefusesBrokenJSONRatherThanStartingEmpty(t *testing.T) {
	// Starting with an empty register because the file would not parse would
	// quietly lose somebody's whole register.
	path := filepath.Join(t.TempDir(), "register.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a broken data file was accepted as an empty register")
	}
}

func TestWriteRollsBackWhenTheDomainRefuses(t *testing.T) {
	store := newStore(t)
	err := store.Write(func(r *licences.Register) error {
		_, err := r.Put(licences.Licence{Label: "no code"})
		return err
	})
	if err == nil {
		t.Fatal("an invalid licence was saved")
	}
	store.Read(func(r *licences.Register) {
		if len(r.Licences) != 0 {
			t.Fatal("a rejected write left a row in memory")
		}
	})
	if _, err := os.Stat(store.Path()); !os.IsNotExist(err) {
		t.Fatal("a rejected write created the data file")
	}
}

func TestAddDocumentStoresHashesAndFilesIt(t *testing.T) {
	store := newStore(t)
	if err := store.Write(func(r *licences.Register) error {
		_, err := r.AddPreset(licences.KindFDALTO)
		return err
	}); err != nil {
		t.Fatalf("Write: %v", err)
	}

	doc, err := licences.NewVaultDoc(licences.KindFDALTO, "LTO 2026", "LTO-123 Juan dela Cruz.pdf", "front page")
	if err != nil {
		t.Fatalf("NewVaultDoc: %v", err)
	}
	saved, err := store.AddDocument(doc, strings.NewReader("a scanned permit"))
	if err != nil {
		t.Fatalf("AddDocument: %v", err)
	}
	if saved.Bytes != int64(len("a scanned permit")) {
		t.Fatalf("stored %d bytes, want %d", saved.Bytes, len("a scanned permit"))
	}
	if len(saved.SHA256) != 64 {
		t.Fatalf("checksum = %q, want a SHA-256", saved.SHA256)
	}

	// The vault folder and the file are owner-only, and the filename carries
	// nothing about the licence or the person.
	info, err := os.Stat(store.VaultDir())
	if err != nil {
		t.Fatalf("stat the vault: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o700 {
		t.Fatalf("the vault folder is mode %04o, want 0700", perm)
	}
	entries, err := os.ReadDir(store.VaultDir())
	if err != nil {
		t.Fatalf("read the vault: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("the vault holds %d files, want 1", len(entries))
	}
	name := entries[0].Name()
	for _, leak := range []string{"LTO", "123", "Juan", "Cruz", "2026"} {
		if strings.Contains(name, leak) {
			t.Fatalf("the stored filename %q carries %q", name, leak)
		}
	}
	fileInfo, err := entries[0].Info()
	if err != nil {
		t.Fatalf("info: %v", err)
	}
	if perm := fileInfo.Mode().Perm(); perm != 0o600 {
		t.Fatalf("the stored file is mode %04o, want 0600", perm)
	}

	store.Read(func(r *licences.Register) {
		licence, _ := r.Find(licences.KindFDALTO)
		if len(licence.VaultDocs) != 1 {
			t.Fatalf("the licence does not point at the document: %v", licence.VaultDocs)
		}
	})
}

func TestAddDocumentRefusesEmptyAndOversizeFiles(t *testing.T) {
	store := newStore(t)
	doc, err := licences.NewVaultDoc("", "empty", "empty.pdf", "")
	if err != nil {
		t.Fatalf("NewVaultDoc: %v", err)
	}
	if _, err := store.AddDocument(doc, strings.NewReader("")); err == nil {
		t.Fatal("an empty file was stored")
	}

	big, err := licences.NewVaultDoc("", "huge", "huge.pdf", "")
	if err != nil {
		t.Fatalf("NewVaultDoc: %v", err)
	}
	oversize := strings.NewReader(strings.Repeat("x", licences.MaxVaultFileBytes+1))
	if _, err := store.AddDocument(big, oversize); err == nil {
		t.Fatal("an oversize file was stored")
	}
	// Nothing refused may be left behind in the vault.
	if entries, err := os.ReadDir(store.VaultDir()); err == nil {
		for _, entry := range entries {
			if !strings.HasPrefix(entry.Name(), "incoming-") {
				continue
			}
			t.Fatalf("a refused upload was left in the vault as %q", entry.Name())
		}
	}
}

func TestVerifyDocumentCatchesAChangedFile(t *testing.T) {
	store := newStore(t)
	doc, err := licences.NewVaultDoc("", "a permit", "permit.pdf", "")
	if err != nil {
		t.Fatalf("NewVaultDoc: %v", err)
	}
	saved, err := store.AddDocument(doc, strings.NewReader("the original scan"))
	if err != nil {
		t.Fatalf("AddDocument: %v", err)
	}

	matches, recorded, found, err := store.VerifyDocument(saved.ID)
	if err != nil {
		t.Fatalf("VerifyDocument: %v", err)
	}
	if !matches || recorded != found {
		t.Fatalf("a freshly stored document did not verify: %v %q %q", matches, recorded, found)
	}

	// Something outside the tool rewrites the file.
	target := filepath.Join(store.VaultDir(), saved.StoredName())
	if err := os.WriteFile(target, []byte("a different scan"), 0o600); err != nil {
		t.Fatalf("rewrite: %v", err)
	}
	matches, recorded, found, err = store.VerifyDocument(saved.ID)
	if err != nil {
		t.Fatalf("VerifyDocument: %v", err)
	}
	if matches {
		t.Fatal("a changed file still verified")
	}
	if recorded == found {
		t.Fatal("the checksums match although the file changed")
	}
}

func TestOpenDocumentFailsLoudlyWhenTheFileIsGone(t *testing.T) {
	// The index promising a document the folder does not hold must be a loud
	// failure, never an empty or missing-looking document.
	store := newStore(t)
	doc, err := licences.NewVaultDoc("", "a permit", "permit.pdf", "")
	if err != nil {
		t.Fatalf("NewVaultDoc: %v", err)
	}
	saved, err := store.AddDocument(doc, strings.NewReader("the scan"))
	if err != nil {
		t.Fatalf("AddDocument: %v", err)
	}
	if err := os.Remove(filepath.Join(store.VaultDir(), saved.StoredName())); err != nil {
		t.Fatalf("remove: %v", err)
	}

	_, _, err = store.OpenDocument(saved.ID)
	if err == nil {
		t.Fatal("a document whose file is gone opened anyway")
	}
	if !strings.Contains(err.Error(), "moved or deleted outside this tool") {
		t.Fatalf("error = %q, want it to say the file is not there", err)
	}

	if _, _, err := store.OpenDocument("not-an-id"); err == nil {
		t.Fatal("an unknown identifier opened a document")
	}
}

func TestDeleteDocumentRemovesBothHalves(t *testing.T) {
	store := newStore(t)
	doc, err := licences.NewVaultDoc("", "a permit", "permit.pdf", "")
	if err != nil {
		t.Fatalf("NewVaultDoc: %v", err)
	}
	saved, err := store.AddDocument(doc, strings.NewReader("the scan"))
	if err != nil {
		t.Fatalf("AddDocument: %v", err)
	}
	if err := store.DeleteDocument(saved.ID); err != nil {
		t.Fatalf("DeleteDocument: %v", err)
	}
	if _, err := os.Stat(filepath.Join(store.VaultDir(), saved.StoredName())); !os.IsNotExist(err) {
		t.Fatal("the file is still in the vault folder")
	}
	store.Read(func(r *licences.Register) {
		if _, found := r.FindVaultDoc(saved.ID); found {
			t.Fatal("the document is still in the index")
		}
	})
	if err := store.DeleteDocument(saved.ID); err == nil {
		t.Fatal("the same document was deleted twice")
	}
}
