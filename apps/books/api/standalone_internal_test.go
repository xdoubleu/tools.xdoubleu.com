package books

import bookshttp "tools.xdoubleu.com/apps/books/api/inbound/http"

// TestScanState exposes the standalone scan state to the package's external tests.
func (s Standalone) TestScanState() bookshttp.ScanState {
	return s.scanState()
}

// TestReportScanProgress records catalogue scan progress, then clears it.
func (s Standalone) TestReportScanProgress(processed, total int, report bool) {
	id := s.resyncBooksJob.ID()
	if report {
		s.services.WebSocket.UpdateProgress(id, processed, total)
		return
	}
	s.services.WebSocket.UpdateState(id, false, nil)
}
