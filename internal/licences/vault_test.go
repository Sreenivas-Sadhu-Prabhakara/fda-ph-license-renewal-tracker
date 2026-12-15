package licences

import (
	"strings"
	"testing"
)

func TestSafeExtKeepsOnlyTheExtension(t *testing.T) {
	cases := []struct {
		name    string
		file    string
		want    string
		wantErr bool
	}{
		{"a pdf", "LTO 2026.pdf", ".pdf", false},
		{"upper case", "SCAN.PDF", ".pdf", false},
		{"a photograph", "IMG_0042.JPEG", ".jpeg", false},
		{"no extension", "scan", "", true},
		{"an executable is refused", "setup.exe", "", true},
		{"a spreadsheet is refused", "fees.xlsx", "", true},
		{"nothing at all", "", "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := SafeExt(c.file)
			if (err != nil) != c.wantErr {
				t.Fatalf("SafeExt(%q) error = %v, wantErr %v", c.file, err, c.wantErr)
			}
			if !c.wantErr && got != c.want {
				t.Fatalf("SafeExt(%q) = %q, want %q", c.file, got, c.want)
			}
		})
	}
}

func TestStoredNameCarriesNoIdentifier(t *testing.T) {
	// The whole point of the vault's naming: a folder listing, a backup index
	// or a shared screen must reveal nothing. The operator's filename often
	// carries a licence number or a person's name, and none of it survives.
	doc, err := NewVaultDoc(KindFDALTO, "LTO 2026 page 1", "LTO-4000000012345 Juan dela Cruz.pdf", "")
	if err != nil {
		t.Fatalf("NewVaultDoc: %v", err)
	}
	name := doc.StoredName()
	for _, leak := range []string{"LTO", "4000000012345", "Juan", "dela", "Cruz", "2026", "page"} {
		if strings.Contains(name, leak) {
			t.Fatalf("the stored name %q carries %q from the operator's filename or title", name, leak)
		}
	}
	if !strings.HasSuffix(name, ".pdf") {
		t.Fatalf("the stored name %q lost its extension", name)
	}
	if doc.Title != "LTO 2026 page 1" {
		t.Fatalf("the title was not kept for the screen: %q", doc.Title)
	}
	if doc.ID == "" || len(doc.ID) < 8 {
		t.Fatalf("the identifier %q is too short to be opaque", doc.ID)
	}

	// An untitled document gets a placeholder, never the operator's filename.
	bare, err := NewVaultDoc("", "", "Maria Santos PRC card.png", "")
	if err != nil {
		t.Fatalf("NewVaultDoc: %v", err)
	}
	if strings.Contains(bare.Title, "Maria") || strings.Contains(bare.Title, "PRC") {
		t.Fatalf("an untitled document took its title from the filename: %q", bare.Title)
	}
}

func TestVaultIndexAndLicencePointersStayInStep(t *testing.T) {
	r := New()
	if _, err := r.AddPreset(KindFDALTO); err != nil {
		t.Fatalf("AddPreset: %v", err)
	}
	doc, err := NewVaultDoc(KindFDALTO, "LTO scan", "scan.pdf", "front page")
	if err != nil {
		t.Fatalf("NewVaultDoc: %v", err)
	}
	doc.Bytes = 2048
	doc.SHA256 = strings.Repeat("ab", 32)
	if err := r.AddVaultDoc(doc); err != nil {
		t.Fatalf("AddVaultDoc: %v", err)
	}

	licence, _ := r.Find(KindFDALTO)
	if len(licence.VaultDocs) != 1 || licence.VaultDocs[0] != doc.ID {
		t.Fatalf("the licence does not point at the document: %v", licence.VaultDocs)
	}
	if got := r.VaultFor(KindFDALTO); len(got) != 1 {
		t.Fatalf("VaultFor returned %d documents, want 1", len(got))
	}
	if r.Dashboard(Today())[0].Docs != 1 {
		t.Fatal("the dashboard does not count the document")
	}

	if err := r.AddVaultDoc(doc); err == nil {
		t.Fatal("the same identifier was filed twice")
	}

	// Removing the licence leaves the document in the vault, unfiled rather
	// than deleted.
	if !r.Remove(KindFDALTO) {
		t.Fatal("Remove did not find the licence")
	}
	r.Normalise()
	if len(r.Vault) != 1 {
		t.Fatalf("the vault holds %d documents after the licence went, want 1", len(r.Vault))
	}
	if r.Vault[0].Kind != "" {
		t.Fatalf("the orphaned document still claims licence %q", r.Vault[0].Kind)
	}

	removed, err := r.RemoveVaultDoc(doc.ID)
	if err != nil {
		t.Fatalf("RemoveVaultDoc: %v", err)
	}
	if removed.StoredName() != doc.StoredName() {
		t.Fatalf("RemoveVaultDoc returned %q, want the file to delete", removed.StoredName())
	}
	if _, err := r.RemoveVaultDoc(doc.ID); err == nil {
		t.Fatal("the same document was removed twice")
	}
}

func TestNormaliseVaultRepairsAHandEditedIndex(t *testing.T) {
	r := New()
	if _, err := r.AddPreset(KindMayorsPermit); err != nil {
		t.Fatalf("AddPreset: %v", err)
	}
	r.Vault = []VaultDoc{
		{ID: "aaaa", Kind: KindMayorsPermit, Title: "permit", Ext: ".pdf", AddedOn: MustParseDate("2026-01-01")},
		{ID: "aaaa", Kind: KindMayorsPermit, Title: "a duplicate", Ext: ".pdf"},
		{ID: "bbbb", Kind: "a-licence-that-is-gone", Title: "orphan", Ext: ".png", AddedOn: MustParseDate("2026-06-01")},
		{ID: "cccc", Title: "an executable", Ext: ".exe"},
		{ID: "", Title: "no identifier", Ext: ".pdf"},
	}
	// A licence pointing at a document that is not in the index.
	r.Licences[0].VaultDocs = []string{"zzzz"}
	r.Normalise()

	if len(r.Vault) != 2 {
		t.Fatalf("the vault holds %d documents, want the duplicate, the executable and the unidentified one dropped: %+v", len(r.Vault), r.Vault)
	}
	if r.Vault[0].ID != "bbbb" {
		t.Fatalf("the vault is not newest-first: %+v", r.Vault)
	}
	for _, doc := range r.Vault {
		if doc.Kind == "a-licence-that-is-gone" {
			t.Fatal("a document still claims a licence that is not on the register")
		}
	}
	permit, _ := r.Find(KindMayorsPermit)
	if len(permit.VaultDocs) != 1 || permit.VaultDocs[0] != "aaaa" {
		t.Fatalf("the licence's index was not repaired: %v", permit.VaultDocs)
	}
}

func TestAllowedExtensionsAndContentTypes(t *testing.T) {
	exts := AllowedExtensions()
	if len(exts) == 0 {
		t.Fatal("the vault accepts nothing")
	}
	for _, ext := range exts {
		if ContentTypeFor(ext) == "application/octet-stream" {
			t.Fatalf("%s is accepted but has no content type", ext)
		}
	}
	if got := ContentTypeFor(".exe"); got != "application/octet-stream" {
		t.Fatalf("ContentTypeFor(.exe) = %q, want the unknown fallback", got)
	}
	if got := ContentTypeFor(".PDF"); got != "application/pdf" {
		t.Fatalf("ContentTypeFor(.PDF) = %q, want it case-insensitive", got)
	}
}

func TestVaultRefusesAnOversizeDocument(t *testing.T) {
	r := New()
	doc, err := NewVaultDoc("", "huge", "huge.pdf", "")
	if err != nil {
		t.Fatalf("NewVaultDoc: %v", err)
	}
	doc.Bytes = MaxVaultFileBytes + 1
	if err := r.AddVaultDoc(doc); err == nil {
		t.Fatal("an oversize document was indexed")
	}
	if err := r.AddVaultDoc(VaultDoc{Title: "no identifier", Ext: ".pdf"}); err == nil {
		t.Fatal("a document with no identifier was indexed")
	}
}
