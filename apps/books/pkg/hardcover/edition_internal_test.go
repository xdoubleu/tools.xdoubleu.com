package hardcover

import "testing"

func TestBookToExternalBookPrefersEnglishEdition(t *testing.T) {
	//nolint:exhaustruct // only editions matter
	b := book{}
	//nolint:exhaustruct // ISBN only
	b.English = []edition{{ISBN13: "9780747532743"}}
	//nolint:exhaustruct // ISBN only
	b.Editions = []edition{{ISBN13: "9789722365543"}}
	got := bookToExternalBook(b)
	if got.ISBN13 == nil || *got.ISBN13 != "9780747532743" {
		t.Fatalf("ISBN13 = %v, want English edition", got.ISBN13)
	}

	b.English = nil
	got = bookToExternalBook(b)
	if got.ISBN13 == nil || *got.ISBN13 != "9789722365543" {
		t.Fatalf("ISBN13 = %v, want fallback edition", got.ISBN13)
	}
}
