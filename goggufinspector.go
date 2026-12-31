package goggufinspector

import (
	"bufio"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"math"
	"math/bits"
	"os"
	"strings"
)

// MaxMetadataEntries is the largest metadata count accepted in a header.
const MaxMetadataEntries = 1 << 16

// MaxTensors is the largest tensor count accepted in a header.
const MaxTensors = 1 << 20

// MaxStringLen is the longest key or string value accepted, in bytes.
const MaxStringLen = 1 << 20

// MaxDims is the largest number of dimensions accepted for a tensor.
const MaxDims = 8

// MaxArrayDepth is the deepest array nesting accepted in metadata.
const MaxArrayDepth = 4

// MaxHeaderBytes is the most bytes read from the input while parsing.
const MaxHeaderBytes = 1 << 30

// Error is the base error of the library. Code is stable and machine readable.
type Error struct {
	Code    string
	Message string
}

// Error implements the error interface.
func (e *Error) Error() string {
	return "goggufinspector: " + e.Code + ": " + e.Message
}

// Is reports whether target is an *Error with the same Code.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	return ok && t.Code == e.Code
}

// ErrBadMagic is returned when the input does not start with the GGUF magic.
var ErrBadMagic = &Error{"bad_magic", "not a GGUF file"}

// ErrUnsupportedVersion is returned for GGUF versions other than 2 and 3.
var ErrUnsupportedVersion = &Error{"unsupported_version", "unsupported GGUF version"}

// ErrTruncated is returned when the input ends before the header is complete.
var ErrTruncated = &Error{"truncated", "input ends before the header is complete"}

// ErrLimit is returned when a header field exceeds a safety limit.
var ErrLimit = &Error{"limit_exceeded", "a header field exceeds a safety limit"}

// ErrMalformed is returned for structurally invalid headers.
var ErrMalformed = malformed("malformed header")

// ErrIO is returned when the file cannot be opened.
var ErrIO = &Error{"io_error", "cannot open file"}

func malformed(msg string) *Error {
	return &Error{"malformed", msg}
}

type tensorType struct {
	id uint32

	name string

	block uint64

	size uint64
}

var tensorTypes = []tensorType{
	{0, "F32", 1, 4},
	{1, "F16", 1, 2},
	{2, "Q4_0", 32, 18},
	{3, "Q4_1", 32, 20},
	{6, "Q5_0", 32, 22},
	{7, "Q5_1", 32, 24},
	{8, "Q8_0", 32, 34},
	{9, "Q8_1", 32, 36},
	{10, "Q2_K", 256, 84},
	{11, "Q3_K", 256, 110},
	{12, "Q4_K", 256, 144},
	{13, "Q5_K", 256, 176},
	{14, "Q6_K", 256, 210},
	{15, "Q8_K", 256, 292},
	{16, "IQ2_XXS", 256, 66},
	{17, "IQ2_XS", 256, 74},
	{18, "IQ3_XXS", 256, 98},
	{19, "IQ1_S", 256, 50},
	{20, "IQ4_NL", 32, 18},
	{21, "IQ3_S", 256, 110},
	{22, "IQ2_S", 256, 82},
	{23, "IQ4_XS", 256, 136},
	{29, "IQ1_M", 256, 56},
	{34, "TQ1_0", 256, 54},
	{35, "TQ2_0", 256, 66},
	{39, "MXFP4", 32, 17},
	{24, "I8", 1, 1},
	{25, "I16", 1, 2},
	{26, "I32", 1, 4},
	{27, "I64", 1, 8},
	{28, "F64", 1, 8},
	{30, "BF16", 1, 2},
}

func lookupType(id uint32) (tensorType, bool) {
	for _, t := range tensorTypes {
		if t.id == id {
			return t, true
		}
	}
	return tensorType{}, false
}

// Tensor describes one tensor entry of the header. No tensor data is read.
type Tensor struct {
	// Name is the tensor name.
	Name string

	// Dims holds the dimensions.
	Dims []uint64

	// Type is the numeric ggml type id.
	Type uint32

	// Elements is the product of Dims.
	Elements uint64

	// Bytes is the size of the tensor data in the file.
	Bytes uint64
}

// Header is the parsed GGUF header. Array metadata values are skipped and absent.
type Header struct {
	// Version is the GGUF version.
	Version uint32

	// TensorCount is the declared tensor count.
	TensorCount uint64

	// MetadataCount is the declared metadata entry count.
	MetadataCount uint64

	// Metadata holds scalar and string values (uint64, int64, float64, bool, string).
	Metadata map[string]any

	// Tensors lists the tensor infos.
	Tensors []Tensor
}

type reader struct {
	r *bufio.Reader
}

func (r *reader) full(buf []byte) error {
	if _, err := io.ReadFull(r.r, buf); err != nil {
		return ErrTruncated
	}
	return nil
}

func (r *reader) u32() (uint32, error) {
	var b [4]byte
	if err := r.full(b[:]); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(b[:]), nil
}

func (r *reader) u64() (uint64, error) {
	var b [8]byte
	if err := r.full(b[:]); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint64(b[:]), nil
}

func (r *reader) str() (string, error) {
	n, err := r.u64()
	if err != nil {
		return "", err
	}
	if n > MaxStringLen {
		return "", ErrLimit
	}
	buf := make([]byte, n)
	if err := r.full(buf); err != nil {
		return "", err
	}
	return string(buf), nil
}

func (r *reader) discard(n uint64) error {
	if n > math.MaxInt64 {
		return ErrTruncated
	}
	if _, err := io.CopyN(io.Discard, r.r, int64(n)); err != nil {
		return ErrTruncated
	}
	return nil
}

func scalarSize(typ uint32) (uint64, bool) {
	switch typ {
	case 0, 1, 7:
		return 1, true
	case 2, 3:
		return 2, true
	case 4, 5, 6:
		return 4, true
	case 10, 11, 12:
		return 8, true
	}
	return 0, false
}

func (r *reader) skipArray(depth int) error {
	if depth >= MaxArrayDepth {
		return ErrLimit
	}
	et, err := r.u32()
	if err != nil {
		return err
	}
	n, err := r.u64()
	if err != nil {
		return err
	}
	switch et {
	case 8:
		for i := uint64(0); i < n; i++ {
			l, err := r.u64()
			if err != nil {
				return err
			}
			if err := r.discard(l); err != nil {
				return err
			}
		}
		return nil
	case 9:
		for i := uint64(0); i < n; i++ {
			if err := r.skipArray(depth + 1); err != nil {
				return err
			}
		}
		return nil
	}
	size, ok := scalarSize(et)
	if !ok {
		return malformed("unknown array element type")
	}
	if n > math.MaxUint64/size {
		return malformed("array too large")
	}
	return r.discard(n * size)
}

func (r *reader) value(typ uint32) (any, error) {
	switch typ {
	case 8:
		return r.str()
	case 9:
		return nil, r.skipArray(0)
	}
	size, ok := scalarSize(typ)
	if !ok {
		return nil, malformed("unknown metadata value type")
	}
	var b [8]byte
	if err := r.full(b[:size]); err != nil {
		return nil, err
	}
	le := binary.LittleEndian
	switch typ {
	case 0:
		return uint64(b[0]), nil
	case 1:
		return int64(int8(b[0])), nil
	case 2:
		return uint64(le.Uint16(b[:])), nil
	case 3:
		return int64(int16(le.Uint16(b[:]))), nil
	case 4:
		return uint64(le.Uint32(b[:])), nil
	case 5:
		return int64(int32(le.Uint32(b[:]))), nil
	case 6:
		return float64(math.Float32frombits(le.Uint32(b[:]))), nil
	case 7:
		return b[0] != 0, nil
	case 10:
		return le.Uint64(b[:]), nil
	case 11:
		return int64(le.Uint64(b[:])), nil
	}
	return math.Float64frombits(le.Uint64(b[:])), nil
}

func (r *reader) tensor() (Tensor, error) {
	name, err := r.str()
	if err != nil {
		return Tensor{}, err
	}
	nd, err := r.u32()
	if err != nil {
		return Tensor{}, err
	}
	if nd > MaxDims {
		return Tensor{}, ErrLimit
	}
	dims := make([]uint64, nd)
	elems := uint64(1)
	for i := range dims {
		d, err := r.u64()
		if err != nil {
			return Tensor{}, err
		}
		hi, lo := bits.Mul64(elems, d)
		if hi != 0 {
			return Tensor{}, malformed("tensor element count overflows")
		}
		elems = lo
		dims[i] = d
	}
	typ, err := r.u32()
	if err != nil {
		return Tensor{}, err
	}
	if _, err := r.u64(); err != nil {
		return Tensor{}, err
	}
	info, ok := lookupType(typ)
	if !ok {
		return Tensor{}, malformed("unknown tensor type")
	}
	if elems%info.block != 0 {
		return Tensor{}, malformed("element count is not a multiple of the block size")
	}
	hi, size := bits.Mul64(elems/info.block, info.size)
	if hi != 0 {
		return Tensor{}, malformed("tensor byte size overflows")
	}
	return Tensor{name, dims, typ, elems, size}, nil
}

// ParseHeader reads the GGUF header, metadata and tensor infos from r.
// It never reads tensor data and never panics on malformed input.
func ParseHeader(r io.Reader) (*Header, error) {
	rd := &reader{bufio.NewReader(io.LimitReader(r, MaxHeaderBytes))}
	var magic [4]byte
	if err := rd.full(magic[:]); err != nil {
		return nil, err
	}
	if string(magic[:]) != "GGUF" {
		return nil, ErrBadMagic
	}
	version, err := rd.u32()
	if err != nil {
		return nil, err
	}
	if version < 2 || version > 3 {
		return nil, ErrUnsupportedVersion
	}
	tc, err := rd.u64()
	if err != nil {
		return nil, err
	}
	mc, err := rd.u64()
	if err != nil {
		return nil, err
	}
	if mc > MaxMetadataEntries || tc > MaxTensors {
		return nil, ErrLimit
	}
	h := &Header{Version: version, TensorCount: tc, MetadataCount: mc, Metadata: make(map[string]any)}
	for i := uint64(0); i < mc; i++ {
		key, err := rd.str()
		if err != nil {
			return nil, err
		}
		typ, err := rd.u32()
		if err != nil {
			return nil, err
		}
		val, err := rd.value(typ)
		if err != nil {
			return nil, err
		}
		if val != nil {
			h.Metadata[key] = val
		}
	}
	for i := uint64(0); i < tc; i++ {
		t, err := rd.tensor()
		if err != nil {
			return nil, err
		}
		h.Tensors = append(h.Tensors, t)
	}
	return h, nil
}

// Inspect opens the file at path and parses its header only.
func Inspect(path string) (*Header, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, ErrIO
	}
	defer f.Close()
	return ParseHeader(f)
}

// Report is the summary of a header.
type Report struct {
	// Architecture is general.architecture, or empty.
	Architecture string

	// Parameters is the total element count of all tensors.
	Parameters uint64

	// WeightBytes is the total size of the tensor data.
	WeightBytes uint64

	// Quantization is the name of the type holding most parameters.
	Quantization string

	// BitsPerWeight is WeightBytes * 8 / Parameters.
	BitsPerWeight float64

	// ContextLength is <architecture>.context_length, or 0.
	ContextLength uint64

	// TensorCount is the number of tensors.
	TensorCount int

	// RAMBytes is the available RAM given by the caller, 0 if unknown.
	RAMBytes uint64

	// Fits is "yes" or "no" (weights plus 10% overhead), or "unknown".
	Fits string
}

func toUint(v any) uint64 {
	switch x := v.(type) {
	case uint64:
		return x
	case int64:
		if x > 0 {
			return uint64(x)
		}
	}
	return 0
}

// Summarize builds a Report. ramBytes is the available RAM, 0 when unknown.
func Summarize(h *Header, ramBytes uint64) (*Report, error) {
	rep := &Report{Quantization: "unknown", TensorCount: len(h.Tensors), RAMBytes: ramBytes, Fits: "unknown"}
	rep.Architecture, _ = h.Metadata["general.architecture"].(string)
	if rep.Architecture != "" {
		rep.ContextLength = toUint(h.Metadata[rep.Architecture+".context_length"])
	}
	per := make(map[uint32]uint64)
	for _, t := range h.Tensors {
		p, c1 := bits.Add64(rep.Parameters, t.Elements, 0)
		b, c2 := bits.Add64(rep.WeightBytes, t.Bytes, 0)
		if c1 != 0 || c2 != 0 {
			return nil, malformed("totals overflow")
		}
		rep.Parameters, rep.WeightBytes = p, b
		per[t.Type] += t.Elements
	}
	var best uint64
	for _, tt := range tensorTypes {
		if n := per[tt.id]; n > best {
			best = n
			rep.Quantization = tt.name
		}
	}
	if rep.Parameters > 0 {
		rep.BitsPerWeight = float64(rep.WeightBytes) * 8 / float64(rep.Parameters)
	}
	if ramBytes > 0 {
		rep.Fits = "no"
		if ramBytes >= rep.WeightBytes && ramBytes-rep.WeightBytes >= rep.WeightBytes/10 {
			rep.Fits = "yes"
		}
	}
	return rep, nil
}

// String renders the report as one "Label: value" line per fact.
func (r *Report) String() string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Architecture: %s\n", r.Architecture)
	fmt.Fprintf(&sb, "Parameters: %d\n", r.Parameters)
	fmt.Fprintf(&sb, "Weight bytes: %d\n", r.WeightBytes)
	fmt.Fprintf(&sb, "Quantization: %s\n", r.Quantization)
	fmt.Fprintf(&sb, "Bits per weight: %.2f\n", r.BitsPerWeight)
	fmt.Fprintf(&sb, "Context length: %d\n", r.ContextLength)
	fmt.Fprintf(&sb, "Tensors: %d\n", r.TensorCount)
	fmt.Fprintf(&sb, "Fits in RAM: %s\n", r.Fits)
	return sb.String()
}

// Run implements the command line: gguf-inspector [--ram-gb N] FILE.
// It returns the process exit code: 0 success, 1 error, 2 usage.
func Run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("gguf-inspector", flag.ContinueOnError)
	fs.SetOutput(stderr)
	ram := fs.Float64("ram-gb", 0, "available RAM in GiB, enables the fit estimate")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() != 1 || *ram < 0 || *ram > 1e6 || math.IsNaN(*ram) {
		fmt.Fprintln(stderr, "usage: gguf-inspector [--ram-gb N] FILE")
		return 2
	}
	h, err := Inspect(fs.Arg(0))
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	rep, err := Summarize(h, uint64(*ram*(1<<30)))
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	fmt.Fprint(stdout, rep.String())
	return 0
}
