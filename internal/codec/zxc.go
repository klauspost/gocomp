package codec

import (
	"strconv"

	zxc "github.com/chmike/zxc-go"
	"github.com/klauspost/gocomp/internal/corpus"
)

const zxcMod = "github.com/chmike/zxc-go"

// The library has only one-shot calls, so no state survives between them:
// every Encode allocates a match finder (~390KB), and every Decode allocates a
// block-sized window whenever dst lacks a block of spare room. That lands in
// the timed region and dominates small files; it is the cost of the API, as
// with compress/bzip2.
//
// Checksums stay at the library default, on: the zxc CLI writes them too, and
// zstd and MinLZ frames carry theirs here.
func init() {
	var lv []Level
	for i := 1; i <= 7; i++ {
		name := strconv.Itoa(i)
		if i == 3 {
			name = "default"
		}
		lv = append(lv, Level{N: i, Name: name})
	}
	RegisterEnc(Enc{
		ID: "zxc", Name: "ZXC", Impl: "chmike/zxc-go", Format: FmtZXC,
		Module: zxcMod, Kinds: bothKinds, Conc: corpus.KindFile, Levels: lv,
		// Blocks are independent and matches reach at most 64KB back, so this
		// is the block size; the window never grows past 64KB.
		Windows: pow2s(4<<10, 2<<20), DefWindow: fixedWindow(512 << 10),
		New: func(lvl int, o Opts) (Encoder, error) {
			opts := []zxc.Option{zxc.WithLevel(lvl), zxc.WithParallel(o.LibThreads(corpus.KindFile))}
			if o.Window > 0 {
				opts = append(opts, zxc.WithBlockSize(o.Window))
			}
			return blockFn{fn: func(dst, src []byte) ([]byte, error) {
				return zxc.AppendCompress(dst[:0], src, opts...)
			}}, nil
		},
	})
	RegisterDec(Dec{
		ID: "zxc", Name: "ZXC", Impl: "chmike/zxc-go", Format: FmtZXC,
		Module: zxcMod, Kinds: bothKinds, Conc: corpus.KindFile,
		New: func(o Opts) (Decoder, error) {
			opts := []zxc.Option{zxc.WithParallel(o.LibThreads(corpus.KindFile))}
			return blockFn{fn: func(dst, src []byte) ([]byte, error) {
				return zxc.AppendDecompress(dst[:0], src, opts...)
			}}, nil
		},
	})
}
