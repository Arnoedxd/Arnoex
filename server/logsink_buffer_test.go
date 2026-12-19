package server

import "testing"

func TestLogWindow(t *testing.T) {
	s := &logSinkT{cap: 3}
	for range 11 {
		s.add(LogLine{})
	}
	for _, tc := range []struct{ since, limit, first, count int }{{0, 0, 9, 3}, {9, 3, 10, 2}, {0, 1, 11, 1}, {11, 0, 0, 0}} {
		lines, cursor := s.recent(int64(tc.since), tc.limit)
		if cursor != 11 || len(lines) != tc.count {
			t.Fatal(tc, cursor, lines)
		}
		for i, l := range lines {
			if l.Seq != int64(tc.first+i) {
				t.Fatal(tc, lines)
			}
		}
	}
}

func BenchmarkLogWindow(b *testing.B) {
	s := &logSinkT{cap: 3000}
	for range 3000 {
		s.add(LogLine{})
	}
	b.Run("append", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			s.add(LogLine{})
		}
	})
	b.Run("tail100", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			s.recent(0, 100)
		}
	})
}
