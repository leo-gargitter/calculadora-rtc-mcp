package main

import (
	"io"
	"time"
)

// gracefulEOFReader atrasa a propagação do EOF do stdin por uma pequena janela.
// Sem isso, um cliente que fecha a entrada imediatamente (ex.:
// `printf initialize | rtc-mcp`) pode encerrar a sessão antes de o servidor
// escrever a resposta no stdout.
type gracefulEOFReader struct {
	reader  io.ReadCloser
	grace   time.Duration
	delayed bool
}

func (r *gracefulEOFReader) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	if err == io.EOF && !r.delayed {
		r.delayed = true
		time.Sleep(r.grace)
	}
	return n, err
}

func (r *gracefulEOFReader) Close() error {
	return r.reader.Close()
}
