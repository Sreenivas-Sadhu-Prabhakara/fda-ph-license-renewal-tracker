package licences

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// The document vault.
//
// It holds the scans of licences, permits and the identity documents an office
// asked for. That is somebody's business identity and, in a clinic or a
// pharmacy, the identity documents of named professionals, so the rules are
// strict and few:
//
//   - The vault is a folder beside the data file on this machine. Nothing is
//     uploaded, nothing is synced and no copy leaves the machine. The tool
//     makes no outbound network call of any kind.
//   - A stored file is named by an opaque identifier and nothing else. No
//     licence number, no name, no date, no title appears in a filename, so a
//     backup listing or a screen-share of a folder reveals nothing.
//   - The title, the licence it belongs to and the operator's note live in the
//     data file, which is written owner-readable only.
//   - Nothing about a document is ever written to a log. The tool logs the
//     address it is listening on and the path of the data file, and nothing
//     else for the whole of its run.
//
// Each document carries a SHA-256 checksum of its bytes, so the operator can
// tell whether the file they are holding is the one they put in. That is a
// checksum and the tool calls it a checksum: there is no hash chain over the
// vault and the tool does not claim to be tamper-evident.

// VaultDoc is what the register knows about one stored document. The bytes
// themselves are a file in the vault folder, named by ID.
type VaultDoc struct {
	ID string `json:"id"`
	// Kind is the licence it belongs to, or empty for one not yet filed
	// against a licence.
	Kind Kind `json:"kind"`
	// Title is the operator's own words — "LTO 2026, page 1". It is shown on
	// the screen and never used as a filename.
	Title string `json:"title"`
	// Ext is the stored file's extension, including the dot.
	Ext     string `json:"ext"`
	Bytes   int64  `json:"bytes"`
	SHA256  string `json:"sha256"`
	AddedOn Date   `json:"addedOn"`
	Note    string `json:"note"`
}

// StoredName is the name the file has on disk: the opaque identifier and the
// extension. Nothing else, ever.
func (d VaultDoc) StoredName() string { return d.ID + d.Ext }

// allowedExts are the file types the vault takes. A scan of a permit is a PDF
// or a photograph; anything else is either not a document or not something this
// tool should be holding, and refusing it is cheaper than explaining it.
var allowedExts = map[string]string{
	".pdf":  "application/pdf",
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".webp": "image/webp",
	".heic": "image/heic",
	".txt":  "text/plain; charset=utf-8",
}

// AllowedExtensions lists the accepted types for the interface to print.
func AllowedExtensions() []string {
	out := make([]string, 0, len(allowedExts))
	for ext := range allowedExts {
		out = append(out, ext)
	}
	sort.Strings(out)
	return out
}

// ContentTypeFor is what to serve a stored document back as. An unknown
// extension can never reach here, because SafeExt refused it on the way in.
func ContentTypeFor(ext string) string {
	if ct, ok := allowedExts[strings.ToLower(ext)]; ok {
		return ct
	}
	return "application/octet-stream"
}

// SafeExt takes the name of the file the operator chose and returns just the
// extension, lower-cased, if it is one the vault accepts.
//
// Only the extension survives: the operator's filename often carries a name, a
// licence number or a date, and none of those belong in the vault folder.
func SafeExt(filename string) (string, error) {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(filename)))
	if ext == "" {
		return "", fmt.Errorf("that file has no extension, so the tool cannot tell what it is — the vault takes %s", strings.Join(AllowedExtensions(), ", "))
	}
	if _, ok := allowedExts[ext]; !ok {
		return "", fmt.Errorf("the vault does not take %s files — it takes %s", ext, strings.Join(AllowedExtensions(), ", "))
	}
	return ext, nil
}

// NewVaultDoc mints the metadata for a document about to be stored. The
// identifier is random and carries nothing about the document.
func NewVaultDoc(kind Kind, title, filename, note string) (VaultDoc, error) {
	ext, err := SafeExt(filename)
	if err != nil {
		return VaultDoc{}, err
	}
	id, err := newID()
	if err != nil {
		return VaultDoc{}, err
	}
	title = clip(title)
	if title == "" {
		// Not the operator's filename: that is exactly the string that tends
		// to carry a licence number or a person's name.
		title = "untitled document"
	}
	return VaultDoc{
		ID:      id,
		Kind:    kind,
		Title:   title,
		Ext:     ext,
		AddedOn: Today(),
		Note:    clip(note),
	}, nil
}

// AddVaultDoc files a stored document on the register and, where it belongs to
// a licence, on that licence's index.
func (r *Register) AddVaultDoc(doc VaultDoc) error {
	if doc.ID == "" {
		return fmt.Errorf("a stored document needs an identifier")
	}
	if len(r.Vault) >= MaxVaultDocs {
		return fmt.Errorf("the vault already holds %d documents, which is as many as this tool indexes", MaxVaultDocs)
	}
	if doc.Bytes > MaxVaultFileBytes {
		return fmt.Errorf("that file is larger than the %d MiB this vault takes", MaxVaultFileBytes>>20)
	}
	for _, existing := range r.Vault {
		if existing.ID == doc.ID {
			return fmt.Errorf("a document with that identifier is already in the vault")
		}
	}
	r.Vault = append(r.Vault, doc)
	if doc.Kind != "" {
		if l, err := r.at(doc.Kind); err == nil {
			l.VaultDocs = append(l.VaultDocs, doc.ID)
		}
	}
	r.normaliseVault()
	return nil
}

// FindVaultDoc looks one document up by its identifier.
func (r *Register) FindVaultDoc(id string) (VaultDoc, bool) {
	for _, doc := range r.Vault {
		if doc.ID == id {
			return doc, true
		}
	}
	return VaultDoc{}, false
}

// RemoveVaultDoc takes a document off the index and off every licence that
// pointed at it, and returns what it removed so the caller can delete the file
// itself. The metadata and the file go together or not at all.
func (r *Register) RemoveVaultDoc(id string) (VaultDoc, error) {
	for i, doc := range r.Vault {
		if doc.ID != id {
			continue
		}
		r.Vault = append(r.Vault[:i], r.Vault[i+1:]...)
		for j := range r.Licences {
			kept := r.Licences[j].VaultDocs[:0]
			for _, existing := range r.Licences[j].VaultDocs {
				if existing != id {
					kept = append(kept, existing)
				}
			}
			r.Licences[j].VaultDocs = kept
		}
		return doc, nil
	}
	return VaultDoc{}, fmt.Errorf("no document in the vault has that identifier")
}

// VaultFor lists the documents filed against one licence, newest first.
func (r *Register) VaultFor(kind Kind) []VaultDoc {
	out := []VaultDoc{}
	for _, doc := range r.Vault {
		if doc.Kind == kind {
			out = append(out, doc)
		}
	}
	return out
}

// normaliseVault tidies the index and repairs the licences' pointers into it,
// so a hand-edited data file cannot leave a licence pointing at a document that
// is not there or a document claiming a licence that is not either.
func (r *Register) normaliseVault() {
	kept := make([]VaultDoc, 0, len(r.Vault))
	seen := map[string]bool{}
	known := map[Kind]bool{}
	for _, l := range r.Licences {
		known[l.Kind] = true
	}
	for _, doc := range r.Vault {
		doc.Title = clip(doc.Title)
		doc.Note = clip(doc.Note)
		doc.Ext = strings.ToLower(strings.TrimSpace(doc.Ext))
		if doc.ID == "" || seen[doc.ID] {
			continue
		}
		if _, ok := allowedExts[doc.Ext]; !ok {
			continue
		}
		if doc.Kind != "" && !known[doc.Kind] {
			// The licence it was filed against has gone. The document stays —
			// deleting somebody's scan because they tidied a row is not a
			// trade this tool makes — but it is now unfiled, and the screen
			// shows it as such rather than hiding it.
			doc.Kind = ""
		}
		seen[doc.ID] = true
		kept = append(kept, doc)
		if len(kept) >= MaxVaultDocs {
			break
		}
	}
	sort.SliceStable(kept, func(i, j int) bool {
		if !kept[i].AddedOn.Equal(kept[j].AddedOn) {
			return kept[j].AddedOn.Before(kept[i].AddedOn)
		}
		return kept[i].Title < kept[j].Title
	})
	r.Vault = kept

	index := make(map[string]bool, len(kept))
	for _, doc := range kept {
		index[doc.ID] = true
	}
	for i := range r.Licences {
		docs := make([]string, 0, len(r.Licences[i].VaultDocs))
		for _, id := range r.Licences[i].VaultDocs {
			if index[id] {
				docs = append(docs, id)
			}
		}
		// A document filed against this licence but missing from its index —
		// from a hand edit — is put back, so the count on the dashboard and
		// the list in the vault can never disagree.
		for _, doc := range kept {
			if doc.Kind != r.Licences[i].Kind {
				continue
			}
			found := false
			for _, id := range docs {
				if id == doc.ID {
					found = true
					break
				}
			}
			if !found {
				docs = append(docs, doc.ID)
			}
		}
		r.Licences[i].VaultDocs = docs
	}
}
