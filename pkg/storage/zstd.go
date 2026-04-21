package storage

import (
	"bytes"
	"io"
	"sync"

	"github.com/klauspost/compress/zstd"
)

type ZstdCodec struct {
	encoder *zstd.Encoder
	decoder *zstd.Decoder
	pool    sync.Pool
}

func NewZstdCodec() (*ZstdCodec, error) {
	enc, err := zstd.NewWriter(nil)
	if err != nil {
		return nil, err
	}
	dec, err := zstd.NewReader(nil)
	if err != nil {
		return nil, err
	}
	return &ZstdCodec{
		encoder: enc,
		decoder: dec,
		pool: sync.Pool{
			New: func() interface{} { return new(bytes.Buffer) },
		},
	}, nil
}

func (z *ZstdCodec) Compress(data []byte) ([]byte, error) {
	buf := z.pool.Get().(*bytes.Buffer)
	buf.Reset()
	defer z.pool.Put(buf)

	z.encoder.Reset(buf)
	if _, err := z.encoder.Write(data); err != nil {
		return nil, err
	}
	if err := z.encoder.Close(); err != nil {
		return nil, err
	}
	return append([]byte{}, buf.Bytes()...), nil
}

func (z *ZstdCodec) Decompress(data []byte) ([]byte, error) {
	z.decoder.Reset(bytes.NewReader(data))
	return io.ReadAll(z.decoder)
}
