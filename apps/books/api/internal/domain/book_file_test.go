package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
)

func TestLibraryFiles_ReadSuggestion(t *testing.T) {
	pdf, epub := domain.FileFormatPDF, domain.FileFormatEPUB
	tests := []struct {
		name  string
		files domain.LibraryFiles
		want  *domain.ReadSuggestion
	}{
		{
			name: "figure-heavy pdf",
			files: domain.LibraryFiles{ //nolint:exhaustruct // no versions needed
				Formats: []string{pdf},
				Figures: map[string]domain.FigureStats{pdf: {Figures: 15, Pages: 100}},
			},
			want: &domain.ReadSuggestion{Format: pdf, FigureCount: 15, Pages: 100},
		},
		{
			name: "just under the threshold",
			files: domain.LibraryFiles{ //nolint:exhaustruct // no versions needed
				Formats: []string{pdf},
				Figures: map[string]domain.FigureStats{pdf: {Figures: 14, Pages: 100}},
			},
			want: &domain.ReadSuggestion{Format: epub, FigureCount: 14, Pages: 100},
		},
		{
			name: "pdf decides over epub",
			files: domain.LibraryFiles{ //nolint:exhaustruct // no versions needed
				Formats: []string{epub, pdf},
				Figures: map[string]domain.FigureStats{
					pdf:  {Figures: 0, Pages: 300},
					epub: {Figures: 90, Pages: 200},
				},
			},
			want: &domain.ReadSuggestion{Format: epub, FigureCount: 0, Pages: 300},
		},
		{
			name: "pdf not analysed yet",
			files: domain.LibraryFiles{ //nolint:exhaustruct // no versions needed
				Formats: []string{epub, pdf},
				Figures: map[string]domain.FigureStats{epub: {Figures: 90, Pages: 200}},
			},
			want: nil,
		},
		{
			name: "epub only",
			files: domain.LibraryFiles{ //nolint:exhaustruct // no versions needed
				Formats: []string{epub},
				Figures: map[string]domain.FigureStats{epub: {Figures: 90, Pages: 200}},
			},
			want: &domain.ReadSuggestion{Format: pdf, FigureCount: 90, Pages: 200},
		},
		{
			name: "unanalysable file",
			files: domain.LibraryFiles{ //nolint:exhaustruct // no versions needed
				Formats: []string{epub},
				Figures: map[string]domain.FigureStats{epub: {Figures: 0, Pages: 0}},
			},
			want: nil,
		},
		{
			name:  "no files",
			files: domain.LibraryFiles{}, //nolint:exhaustruct // empty on purpose
			want:  nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.files.ReadSuggestion())
		})
	}
}
