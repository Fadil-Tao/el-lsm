package sstable

import "errors"


const(
	magic = 0x454C4C534D535354 // magic number for sstable reader
	footerSize = 24
	DefaultBlockSize = 4096
	indexRowFixedSize = 24  
)

var (
	ErrBadMagic   = errors.New("sstable: not an sstable (bad magic)")
	ErrCorrupt    = errors.New("sstable: corrupt")
	ErrOutOfOrder = errors.New("sstable: entries out of order")
	ErrFinished   = errors.New("sstable: writer already finished")
)