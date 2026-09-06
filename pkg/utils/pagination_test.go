package utils

import "testing"

func TestGetPaginationWithLimit(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		page        int
		size        int
		defaultSize int
		maxSize     int
		wantPage    int
		wantSize    int
		wantOffset  int
	}{
		{name: "defaults", page: 0, size: 0, defaultSize: 100, maxSize: 500, wantPage: 1, wantSize: 100, wantOffset: 0},
		{name: "clamp max", page: 1, size: 800, defaultSize: 100, maxSize: 500, wantPage: 1, wantSize: 500, wantOffset: 0},
		{name: "second page", page: 2, size: 500, defaultSize: 100, maxSize: 500, wantPage: 2, wantSize: 500, wantOffset: 500},
		{name: "invalid max falls back", page: 1, size: 20, defaultSize: 10, maxSize: 0, wantPage: 1, wantSize: 10, wantOffset: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := GetPaginationWithLimit(tt.page, tt.size, tt.defaultSize, tt.maxSize)
			if got.Page != tt.wantPage || got.Size != tt.wantSize || got.Offset != tt.wantOffset {
				t.Fatalf("got page=%d size=%d offset=%d, want page=%d size=%d offset=%d",
					got.Page, got.Size, got.Offset, tt.wantPage, tt.wantSize, tt.wantOffset)
			}
		})
	}
}
