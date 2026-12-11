package sstable

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"os"

	"github.com/Fadil-Tao/el-lsm/internal/entry"
)

type Writer struct {
	f *os.File 
	w *bufio.Writer
	path string
	tmpPath string
	blockSize int
	block []byte
	index []byte
	offset uint64
	first entry.Entry
	last entry.Entry
	hasLast bool
	done bool
}

func NewWriter(path string, blockSize int)(*Writer, error){
	if blockSize <= 0 {
		return nil, fmt.Errorf("sstable: blocksize must be >0, got %d", blockSize)
	}
	
	tmpPath := path + ".tmp"
	file, err := os.Create(tmpPath)
	if err != nil {
		return nil, err
	}
	return &Writer{
		f: file,
		blockSize: blockSize,
		path: path,
		tmpPath: tmpPath,
		w: bufio.NewWriter(file),
	}, nil
}

func (w *Writer) Add(e entry.Entry) error{
	if w.done {
		return ErrFinished
	}

	if w.hasLast && w.last.Compare(e) >= 0  {
		return ErrOutOfOrder
	}

	if len(w.block) == 0 {
		w.first = e
	}
	
	w.block = append(w.block,  e.Encode()...)
	w.last = e 
	w.hasLast = true

	if len(w.block) >= w.blockSize {
		return w.flushBlock()
	}

	return nil
	
}


func (w *Writer) flushBlock()error{
	if _, err := w.f.Write(w.block); err != nil {
		return err
	}

	w.index = binary.BigEndian.AppendUint32(w.index, uint32(len(w.first.Key)))
	w.index = append(w.index, w.first.Key...)
	w.index = binary.BigEndian.AppendUint64(w.index, w.first.Timestamp)
	w.index = binary.BigEndian.AppendUint64(w.index, w.offset)
	w.index = binary.BigEndian.AppendUint32(w.index, uint32(len(w.block)))

	w.offset += uint64(len(w.block))
	w.block = w.block[:0] // reuse the memory for the next block

	return nil
}


func (w *Writer) Finish() (err error) {
	if w.done {
		return ErrFinished
	}

	w.done = true

	defer func ()  {
		if err != nil {
			w.cleanup()
		}
	}()

	if len(w.block) > 0 {
		if err := w.flushBlock(); err != nil {
			return err
		}
	}

	indexOffset := w.offset
	if _, err := w.w.Write(w.index); err != nil {
		return err
	}

	footer := make([]byte, 0, footerSize)
	footer = binary.BigEndian.AppendUint64(footer, indexOffset)
	footer = binary.BigEndian.AppendUint64(footer, uint64(len(w.index)))
	footer = binary.BigEndian.AppendUint64(footer, magic)

	if _, err := w.w.Write(footer); err != nil {
		return err
	}

	if err := w.w.Flush(); err != nil {
		return err
	}

	if err := w.f.Sync(); err != nil {
		return err 
	}

	if err := w.f.Close(); err != nil {
		return err
	}

	return os.Rename(w.tmpPath, w.path)
}

func (w *Writer) Abort() error {
	if w.done {
		return nil
	}

	w.done = true
	return w.cleanup()
}

func (w *Writer) cleanup() error{
	closeErr := w.f.Close()
	removeErr := os.Remove(w.tmpPath)
	
	if errors.Is(closeErr, os.ErrClosed) {
		closeErr = nil
	}

	if errors.Is(removeErr, os.ErrNotExist) {
		removeErr = nil
	}

	return errors.Join(closeErr, removeErr)
}