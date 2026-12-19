package server

import "net/http"

// cybOverview exposes only records that the bridge has already mirrored into
// ARTEX. It performs no outbound request and exposes no bridge credentials.
func (s *Server) cybOverview(w http.ResponseWriter, r *http.Request) {
	overview, err := s.m.pg.CYBOverview(r.Context(), 8)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取 CYB 同步概览失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, overview)
}
