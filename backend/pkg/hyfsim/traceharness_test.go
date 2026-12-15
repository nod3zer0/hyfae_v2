package hyfsim

import (
	"fmt"
	"os"
	"testing"
	"time"
)

type traceFile struct{ f *os.File }

func openTrace(t *testing.T) *traceFile {
	t.Helper()
	f, err := os.OpenFile("/tmp/hyfsim-ftrace.log", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return &traceFile{f}
}

func (tr *traceFile) p(format string, args ...any) {
	fmt.Fprintf(tr.f, time.Now().Format("15:04:05.000 ")+" "+format+"\n", args...)
}
