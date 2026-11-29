package fetch

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// maxXZDictionary limits the LZMA2 dictionary of tar.xz archives. The decoder allocates the dictionary named in the
// block header up front (up to 4 GiB); xz -9 uses 64 MiB.
const maxXZDictionary = 64 << 20

// entryOverhead is charged against the limit for every archive entry, so that empty files, directories and links
// cannot exhaust the inodes of the host within the byte limit.
const entryOverhead = 4096

// maxXZIndex limits the index of one xz stream (a few bytes per block).
const maxXZIndex = 32 << 20

var errInvalidXZ = errors.New("invalid xz archive")

// checkXZ walks the streams of an xz file backwards through their indexes and rejects block headers whose LZMA2
// dictionary exceeds maxXZDictionary, before the decoder allocates it. The decoder verifies the indexes against the
// blocks afterwards, so an archive that describes itself differently than it decodes fails there.
func checkXZ(r io.ReaderAt, size int64) error {
	end := size
	blocks := 0
	for end > 0 {
		// Stream padding: multiples of four zero bytes between and after streams.
		var word [4]byte
		for end >= 4 {
			if _, err := r.ReadAt(word[:], end-4); err != nil {
				return err
			}
			if word != [4]byte{} {
				break
			}
			end -= 4
		}
		if end == 0 {
			return nil
		}
		if end < 24 || end%4 != 0 {
			return errInvalidXZ
		}
		var footer [12]byte
		if _, err := r.ReadAt(footer[:], end-12); err != nil {
			return err
		}
		if footer[10] != 'Y' || footer[11] != 'Z' {
			return errInvalidXZ
		}
		indexSize := (int64(binary.LittleEndian.Uint32(footer[4:8])) + 1) * 4
		indexStart := end - 12 - indexSize
		if indexStart < 12 || indexSize > maxXZIndex {
			return errInvalidXZ
		}
		index := make([]byte, indexSize)
		if _, err := r.ReadAt(index, indexStart); err != nil {
			return err
		}
		sizes, err := xzIndexBlockSizes(index)
		if err != nil {
			return err
		}
		var blocksSize int64
		for _, unpadded := range sizes {
			blocksSize += (unpadded + 3) &^ 3
			if blocksSize > indexStart {
				return errInvalidXZ
			}
		}
		streamStart := indexStart - blocksSize - 12
		if streamStart < 0 {
			return errInvalidXZ
		}
		var header [6]byte
		if _, err := r.ReadAt(header[:], streamStart); err != nil {
			return err
		}
		if !bytes.Equal(header[:], []byte{0xFD, '7', 'z', 'X', 'Z', 0x00}) {
			return errInvalidXZ
		}
		offset := streamStart + 12
		for _, unpadded := range sizes {
			blocks++
			if blocks > maxArchiveEntries {
				return errInvalidXZ
			}
			if err := checkXZBlockHeader(r, offset); err != nil {
				return err
			}
			offset += (unpadded + 3) &^ 3
		}
		end = streamStart
	}
	return nil
}

// xzIndexBlockSizes returns the unpadded sizes of the blocks listed in an xz index.
func xzIndexBlockSizes(index []byte) ([]int64, error) {
	if len(index) < 8 || index[0] != 0 {
		return nil, errInvalidXZ
	}
	buf := bytes.NewReader(index[1 : len(index)-4])
	count, err := binary.ReadUvarint(buf)
	if err != nil || count > uint64(len(index)) {
		return nil, errInvalidXZ
	}
	sizes := make([]int64, 0, count)
	for range count {
		unpadded, err := binary.ReadUvarint(buf)
		if err != nil || unpadded < 5 || unpadded > 1<<62 {
			return nil, errInvalidXZ
		}
		if _, err := binary.ReadUvarint(buf); err != nil {
			return nil, errInvalidXZ
		}
		sizes = append(sizes, int64(unpadded))
	}
	return sizes, nil
}

// checkXZBlockHeader rejects a block whose LZMA2 filter asks for a dictionary above maxXZDictionary.
func checkXZBlockHeader(r io.ReaderAt, offset int64) error {
	var first [1]byte
	if _, err := r.ReadAt(first[:], offset); err != nil {
		return err
	}
	if first[0] == 0 {
		return errInvalidXZ // index indicator where a block was expected
	}
	header := make([]byte, (int(first[0])+1)*4)
	if _, err := r.ReadAt(header, offset); err != nil {
		return err
	}
	flags := header[1]
	buf := bytes.NewReader(header[2 : len(header)-4])
	if flags&0x40 != 0 {
		if _, err := binary.ReadUvarint(buf); err != nil {
			return errInvalidXZ
		}
	}
	if flags&0x80 != 0 {
		if _, err := binary.ReadUvarint(buf); err != nil {
			return errInvalidXZ
		}
	}
	for range int(flags&0x03) + 1 {
		id, err := binary.ReadUvarint(buf)
		if err != nil {
			return errInvalidXZ
		}
		propsSize, err := binary.ReadUvarint(buf)
		if err != nil || propsSize > uint64(buf.Len()) {
			return errInvalidXZ
		}
		props := make([]byte, propsSize)
		if _, err := io.ReadFull(buf, props); err != nil {
			return errInvalidXZ
		}
		if id == 0x21 { // LZMA2
			if len(props) != 1 {
				return errInvalidXZ
			}
			if dict := xzDictionarySize(props[0]); dict > maxXZDictionary {
				return fmt.Errorf("the xz archive needs a %d MiB dictionary, at most %d MiB are allowed", dict>>20, maxXZDictionary>>20)
			}
		}
	}
	return nil
}

// xzDictionarySize decodes the LZMA2 dictionary size property.
func xzDictionarySize(prop byte) int64 {
	bits := int64(prop & 0x3F)
	if bits >= 40 {
		return 1<<32 - 1
	}
	return (2 | bits&1) << (bits/2 + 11)
}

// zipEntryCount reads the number of central directory entries from the end of central directory record (zip64
// included), so that an oversized directory is rejected before archive/zip parses it into memory.
func zipEntryCount(r io.ReaderAt, size int64) (uint64, error) {
	const eocdLen, maxComment = 22, 65535
	tail := min(size, eocdLen+maxComment)
	buf := make([]byte, tail)
	if _, err := r.ReadAt(buf, size-tail); err != nil {
		return 0, err
	}
	// The same rule as archive/zip: the last signature whose comment reaches to the end of the file, so that a fake
	// record inside the comment cannot hide the real count.
	at := -1
	for i := len(buf) - eocdLen; i >= 0; i-- {
		if bytes.Equal(buf[i:i+4], []byte("PK\x05\x06")) && i+eocdLen+int(binary.LittleEndian.Uint16(buf[i+20:])) <= len(buf) {
			at = i
			break
		}
	}
	if at < 0 {
		return 0, errors.New("invalid zip archive")
	}
	count := uint64(binary.LittleEndian.Uint16(buf[at+10:]))
	if count != 0xFFFF || at < 20 {
		return count, nil
	}
	// zip64 end of central directory locator right before the record.
	locator := buf[at-20 : at]
	if !bytes.Equal(locator[:4], []byte("PK\x06\x07")) {
		return count, nil
	}
	recordAt := int64(binary.LittleEndian.Uint64(locator[8:]))
	var record [56]byte
	if recordAt < 0 || recordAt+56 > size {
		return 0, errors.New("invalid zip64 archive")
	}
	if _, err := r.ReadAt(record[:], recordAt); err != nil {
		return 0, err
	}
	if !bytes.Equal(record[:4], []byte("PK\x06\x06")) {
		return 0, errors.New("invalid zip64 archive")
	}
	return binary.LittleEndian.Uint64(record[32:]), nil
}
