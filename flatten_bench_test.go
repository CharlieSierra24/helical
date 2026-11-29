package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// TestFlattenScale is a measurement, not a pass/fail test: HELICAL_SCALE=1 go test -run TestFlattenScale -v
func TestFlattenScale(t *testing.T) {
	if os.Getenv("HELICAL_SCALE") == "" {
		t.Skip("set HELICAL_SCALE=1 to run")
	}
	for _, n := range []int{1000, 20000, 200000} {
		root := t.TempDir()
		per := 50
		for i := 0; i < n; i++ {
			d := filepath.Join(root, fmt.Sprintf("d%d", i/per/10), fmt.Sprintf("s%d", (i/per)%10), fmt.Sprintf("k%d", i/per))
			if i%per == 0 {
				os.MkdirAll(d, 0o755)
			}
			os.WriteFile(filepath.Join(d, fmt.Sprintf("file-%07d.txt", i)), []byte("x"), 0o644)
		}
		for _, max := range []int{20000, 0} {
			if max == 20000 && n <= 20000 {
				continue
			}
			var m0, m1 runtime.MemStats
			runtime.GC()
			runtime.ReadMemStats(&m0)
			st := time.Now()
			es, _, trunc, err := flatList(context.Background(), root, false, max)
			el := time.Since(st)
			runtime.ReadMemStats(&m1)
			b, _ := json.Marshal(es)
			fmt.Printf("files=%d cap=%d got=%d trunc=%v err=%v walk=%v heapΔ=%dMB json=%.1fMB\n",
				n, max, len(es), trunc, err, el.Round(time.Millisecond), (m1.HeapAlloc-m0.HeapAlloc)>>20, float64(len(b))/1e6)
		}
	}
}
