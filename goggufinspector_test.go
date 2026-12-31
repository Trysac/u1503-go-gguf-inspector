package goggufinspector_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	goggufinspector "github.com/Trysac/u1503-go-gguf-inspector"
)

type gb struct {
	bytes.Buffer
}

func (g *gb) u32(v uint32) {
	_ = binary.Write(g, binary.LittleEndian, v)
}

func (g *gb) u64(v uint64) {
	_ = binary.Write(g, binary.LittleEndian, v)
}

func (g *gb) str(s string) {
	g.u64(uint64(len(s)))
	g.WriteString(s)
}

func newGB(version uint32, tensors, kvs uint64) *gb {
	g := &gb{}
	g.WriteString("GGUF")
	g.u32(version)
	g.u64(tensors)
	g.u64(kvs)
	return g
}

func (g *gb) kvStr(k, v string) {
	g.str(k)
	g.u32(8)
	g.str(v)
}

func (g *gb) kvU32(k string, v uint32) {
	g.str(k)
	g.u32(4)
	g.u32(v)
}

func (g *gb) tensor(name string, dims []uint64, typ uint32) {
	g.str(name)
	g.u32(uint32(len(dims)))
	for _, d := range dims {
		g.u64(d)
	}
	g.u32(typ)
	g.u64(0)
}

func synthetic() []byte {
	g := newGB(3, 1, 2)
	g.kvStr("general.architecture", "llama")
	g.kvU32("llama.context_length", 8192)
	g.tensor("w", []uint64{1000, 1000}, 1)
	return g.Bytes()
}

func writeTemp(t *testing.T, data []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "m.gguf")
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSyntheticHeaderRoundTrip(t *testing.T) {
	h, err := goggufinspector.ParseHeader(bytes.NewReader(synthetic()))
	if err != nil {
		t.Fatal(err)
	}
	if h.Version != 3 || h.TensorCount != 1 || h.MetadataCount != 2 || len(h.Tensors) != 1 {
		t.Fatalf("unexpected header %+v", h)
	}
	if h.Metadata["general.architecture"] != "llama" {
		t.Fatalf("architecture = %v", h.Metadata["general.architecture"])
	}
	if h.Tensors[0].Name != "w" || len(h.Tensors[0].Dims) != 2 {
		t.Fatalf("tensor = %+v", h.Tensors[0])
	}
}

func TestCountsParametersAndWeightBytes(t *testing.T) {
	h, err := goggufinspector.ParseHeader(bytes.NewReader(synthetic()))
	if err != nil {
		t.Fatal(err)
	}
	rep, err := goggufinspector.Summarize(h, 0)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Parameters != 1000000 || rep.WeightBytes != 2000000 {
		t.Fatalf("params=%d bytes=%d", rep.Parameters, rep.WeightBytes)
	}
	if rep.Quantization != "F16" || rep.BitsPerWeight != 16 || rep.Fits != "unknown" {
		t.Fatalf("report = %+v", rep)
	}
}

func TestArchitectureAndContextLength(t *testing.T) {
	h, err := goggufinspector.ParseHeader(bytes.NewReader(synthetic()))
	if err != nil {
		t.Fatal(err)
	}
	rep, _ := goggufinspector.Summarize(h, 0)
	if rep.Architecture != "llama" || rep.ContextLength != 8192 {
		t.Fatalf("report = %+v", rep)
	}
}

func TestHugeMetadataCountIsRejected(t *testing.T) {
	g := newGB(3, 0, 4294967295)
	_, err := goggufinspector.ParseHeader(bytes.NewReader(g.Bytes()))
	if !errors.Is(err, goggufinspector.ErrLimit) {
		t.Fatalf("err = %v", err)
	}
}

func buildCLI(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "gguf-inspector")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	out, err := exec.Command("go", "build", "-o", bin, "./cmd/gguf-inspector").CombinedOutput()
	if err != nil {
		t.Fatalf("build failed: %v\n%s", err, out)
	}
	return bin
}

func TestTruncatedFileExitsOne(t *testing.T) {
	bin := buildCLI(t)
	p := writeTemp(t, synthetic()[:16])
	cmd := exec.Command(bin, p)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != 1 {
		t.Fatalf("err = %v", err)
	}
	if !strings.HasPrefix(stderr.String(), "error: ") {
		t.Fatalf("stderr = %q", stderr.String())
	}
	ok := exec.Command(bin, "--ram-gb", "1", writeTemp(t, synthetic()))
	out, err := ok.Output()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains("\n"+string(out), "\nArchitecture: llama\n") {
		t.Fatalf("stdout = %q", out)
	}
}

func FuzzParseHeader(f *testing.F) {
	s := synthetic()
	f.Add(s)
	f.Add(s[:16])
	f.Add([]byte("GGUF"))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = goggufinspector.ParseHeader(bytes.NewReader(data))
	})
}

func TestParseErrors(t *testing.T) {
	badKey := newGB(3, 0, 1)
	badKey.u64(2000000)
	badKind := newGB(3, 0, 1)
	badKind.str("k")
	badKind.u32(99)
	dims9 := newGB(3, 1, 0)
	dims9.str("t")
	dims9.u32(9)
	deep := newGB(3, 0, 1)
	deep.str("k")
	deep.u32(9)
	for i := 0; i < 5; i++ {
		deep.u32(9)
		deep.u64(1)
	}
	arrBad := newGB(3, 0, 1)
	arrBad.str("k")
	arrBad.u32(9)
	arrBad.u32(77)
	arrBad.u64(1)
	arrHuge := newGB(3, 0, 1)
	arrHuge.str("k")
	arrHuge.u32(9)
	arrHuge.u32(4)
	arrHuge.u64(1 << 63)
	arrShort := newGB(3, 0, 1)
	arrShort.str("k")
	arrShort.u32(9)
	arrShort.u32(4)
	arrShort.u64(1000)
	unk := newGB(3, 1, 0)
	unk.tensor("t", []uint64{4}, 99)
	mis := newGB(3, 1, 0)
	mis.tensor("t", []uint64{33}, 2)
	ov1 := newGB(3, 1, 0)
	ov1.tensor("t", []uint64{1 << 40, 1 << 40}, 0)
	ov2 := newGB(3, 1, 0)
	ov2.tensor("t", []uint64{1 << 62}, 0)
	cut := newGB(3, 1, 0)
	cut.str("t")
	tests := []struct {
		name string
		data []byte
		want error
	}{
		{"empty", nil, goggufinspector.ErrTruncated},
		{"bad magic", []byte("NOPE12345678"), goggufinspector.ErrBadMagic},
		{"version 1", newGB(1, 0, 0).Bytes(), goggufinspector.ErrUnsupportedVersion},
		{"short after version", newGB(3, 0, 0).Bytes()[:10], goggufinspector.ErrTruncated},
		{"too many tensors", newGB(3, 1<<40, 0).Bytes(), goggufinspector.ErrLimit},
		{"key too long", badKey.Bytes(), goggufinspector.ErrLimit},
		{"unknown value type", badKind.Bytes(), goggufinspector.ErrMalformed},
		{"too many dims", dims9.Bytes(), goggufinspector.ErrLimit},
		{"array too deep", deep.Bytes(), goggufinspector.ErrLimit},
		{"array bad element", arrBad.Bytes(), goggufinspector.ErrMalformed},
		{"array size overflow", arrHuge.Bytes(), goggufinspector.ErrMalformed},
		{"array truncated", arrShort.Bytes(), goggufinspector.ErrTruncated},
		{"unknown tensor type", unk.Bytes(), goggufinspector.ErrMalformed},
		{"misaligned block", mis.Bytes(), goggufinspector.ErrMalformed},
		{"element overflow", ov1.Bytes(), goggufinspector.ErrMalformed},
		{"byte overflow", ov2.Bytes(), goggufinspector.ErrMalformed},
		{"tensor truncated", cut.Bytes(), goggufinspector.ErrTruncated},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, err := goggufinspector.ParseHeader(bytes.NewReader(tt.data))
			if h != nil || !errors.Is(err, tt.want) {
				t.Fatalf("h=%v err=%v want %v", h, err, tt.want)
			}
		})
	}
}

func TestScalarAndArrayMetadata(t *testing.T) {
	g := newGB(2, 0, 14)
	g.str("u8")
	g.u32(0)
	g.WriteByte(200)
	g.str("i8")
	g.u32(1)
	g.WriteByte(0xff)
	g.str("u16")
	g.u32(2)
	g.WriteString("\x01\x01")
	g.str("i16")
	g.u32(3)
	g.WriteString("\xff\xff")
	g.kvU32("u32", 7)
	g.str("i32")
	g.u32(5)
	g.u32(0xfffffffe)
	g.str("f32")
	g.u32(6)
	g.u32(0x3fc00000)
	g.str("bool")
	g.u32(7)
	g.WriteByte(1)
	g.str("u64")
	g.u32(10)
	g.u64(9)
	g.str("i64")
	g.u32(11)
	g.u64(0xffffffffffffffff)
	g.str("f64")
	g.u32(12)
	g.u64(0x3ff8000000000000)
	g.str("arr")
	g.u32(9)
	g.u32(4)
	g.u64(3)
	g.u32(1)
	g.u32(2)
	g.u32(3)
	g.str("strs")
	g.u32(9)
	g.u32(8)
	g.u64(2)
	g.str("ab")
	g.str("")
	g.str("nested")
	g.u32(9)
	g.u32(9)
	g.u64(1)
	g.u32(4)
	g.u64(1)
	g.u32(5)
	h, err := goggufinspector.ParseHeader(bytes.NewReader(g.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"u8": uint64(200), "i8": int64(-1), "u16": uint64(257), "i16": int64(-1), "u32": uint64(7), "i32": int64(-2), "f32": 1.5, "bool": true, "u64": uint64(9), "i64": int64(-1), "f64": 1.5}
	for k, v := range want {
		if h.Metadata[k] != v {
			t.Errorf("%s = %v (%T), want %v", k, h.Metadata[k], h.Metadata[k], v)
		}
	}
	for _, k := range []string{"arr", "strs", "nested"} {
		if _, ok := h.Metadata[k]; ok {
			t.Errorf("array %s should be skipped", k)
		}
	}
}

func TestSummarizeVariants(t *testing.T) {
	rep, err := goggufinspector.Summarize(&goggufinspector.Header{Metadata: map[string]any{"general.architecture": "x", "x.context_length": int64(-5)}}, 0)
	if err != nil || rep.Quantization != "unknown" || rep.BitsPerWeight != 0 || rep.ContextLength != 0 {
		t.Fatalf("rep=%+v err=%v", rep, err)
	}
	rep, _ = goggufinspector.Summarize(&goggufinspector.Header{Metadata: map[string]any{"general.architecture": "x", "x.context_length": int64(4096)}}, 0)
	if rep.ContextLength != 4096 {
		t.Fatalf("ctx = %d", rep.ContextLength)
	}
	g := newGB(3, 2, 0)
	g.tensor("a", []uint64{64}, 8)
	g.tensor("b", []uint64{32}, 0)
	h, err := goggufinspector.ParseHeader(bytes.NewReader(g.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	rep, _ = goggufinspector.Summarize(h, 0)
	if rep.Quantization != "Q8_0" || rep.WeightBytes != 196 || rep.Parameters != 96 {
		t.Fatalf("rep = %+v", rep)
	}
	if r, _ := goggufinspector.Summarize(h, 1000); r.Fits != "yes" {
		t.Fatalf("fits = %s", r.Fits)
	}
	if r, _ := goggufinspector.Summarize(h, 200); r.Fits != "no" {
		t.Fatalf("fits = %s", r.Fits)
	}
	if r, _ := goggufinspector.Summarize(h, 100); r.Fits != "no" {
		t.Fatalf("fits = %s", r.Fits)
	}
	ov := newGB(3, 2, 0)
	ov.tensor("a", []uint64{1 << 63}, 24)
	ov.tensor("b", []uint64{1 << 63}, 24)
	h, err = goggufinspector.ParseHeader(bytes.NewReader(ov.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := goggufinspector.Summarize(h, 0); !errors.Is(err, goggufinspector.ErrMalformed) {
		t.Fatalf("err = %v", err)
	}
}

func TestIQTypes(t *testing.T) {
	sizes := map[uint32]uint64{16: 66, 17: 74, 18: 98, 19: 50, 20: 18, 21: 110, 22: 82, 23: 136, 29: 56, 34: 54, 35: 66, 39: 17}
	for typ, want := range sizes {
		g := newGB(3, 1, 0)
		g.tensor("t", []uint64{256}, typ)
		h, err := goggufinspector.ParseHeader(bytes.NewReader(g.Bytes()))
		if err != nil {
			t.Fatalf("type %d: %v", typ, err)
		}
		mult := uint64(1)
		if typ == 20 || typ == 39 {
			mult = 8
		}
		if h.Tensors[0].Bytes != want*mult {
			t.Errorf("type %d bytes = %d, want %d", typ, h.Tensors[0].Bytes, want*mult)
		}
	}
}

func TestReportString(t *testing.T) {
	h, _ := goggufinspector.ParseHeader(bytes.NewReader(synthetic()))
	rep, _ := goggufinspector.Summarize(h, 0)
	lines := strings.Split(rep.String(), "\n")
	want := []string{"Architecture: llama", "Parameters: 1000000", "Weight bytes: 2000000", "Quantization: F16", "Bits per weight: 16.00", "Context length: 8192", "Tensors: 1", "Fits in RAM: unknown"}
	for i, w := range want {
		if lines[i] != w {
			t.Errorf("line %d = %q, want %q", i, lines[i], w)
		}
	}
}

func TestErrorType(t *testing.T) {
	if errors.Is(goggufinspector.ErrBadMagic, goggufinspector.ErrLimit) {
		t.Fatal("different codes must not match")
	}
	if errors.Is(goggufinspector.ErrBadMagic, errors.New("x")) {
		t.Fatal("foreign error must not match")
	}
	if !strings.HasPrefix(goggufinspector.ErrLimit.Error(), "goggufinspector: limit_exceeded: ") {
		t.Fatal(goggufinspector.ErrLimit.Error())
	}
}

func TestInspect(t *testing.T) {
	if _, err := goggufinspector.Inspect(filepath.Join(t.TempDir(), "missing")); !errors.Is(err, goggufinspector.ErrIO) {
		t.Fatalf("err = %v", err)
	}
	if _, err := goggufinspector.Inspect(t.TempDir()); err == nil {
		t.Fatal("directory must fail")
	}
	h, err := goggufinspector.Inspect(writeTemp(t, synthetic()))
	if err != nil || h.Version != 3 {
		t.Fatalf("h=%v err=%v", h, err)
	}
}

func TestRun(t *testing.T) {
	good := writeTemp(t, synthetic())
	bad := writeTemp(t, []byte("NOPE12345678"))
	ov := newGB(3, 2, 0)
	ov.tensor("a", []uint64{1 << 63}, 24)
	ov.tensor("b", []uint64{1 << 63}, 24)
	overflow := writeTemp(t, ov.Bytes())
	tests := []struct {
		name string
		args []string
		code int
		out  string
	}{
		{"ok", []string{good}, 0, "Fits in RAM: unknown\n"},
		{"fits", []string{"--ram-gb", "1", good}, 0, "Fits in RAM: yes\n"},
		{"does not fit", []string{"--ram-gb", "0.001", good}, 0, "Fits in RAM: no\n"},
		{"help", []string{"-h"}, 0, ""},
		{"no args", nil, 2, ""},
		{"two files", []string{good, good}, 2, ""},
		{"negative ram", []string{"--ram-gb=-1", good}, 2, ""},
		{"nan ram", []string{"--ram-gb=NaN", good}, 2, ""},
		{"bad flag", []string{"--nope", good}, 2, ""},
		{"bad file", []string{bad}, 1, ""},
		{"summary overflow", []string{overflow}, 1, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errb bytes.Buffer
			code := goggufinspector.Run(tt.args, &out, &errb)
			if code != tt.code {
				t.Fatalf("code = %d, want %d (stderr %q)", code, tt.code, errb.String())
			}
			if !strings.HasSuffix(out.String(), tt.out) {
				t.Fatalf("stdout = %q", out.String())
			}
			if tt.code != 0 && errb.Len() == 0 {
				t.Fatal("stderr must explain the failure")
			}
		})
	}
}
