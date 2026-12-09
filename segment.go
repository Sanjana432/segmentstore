package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"sort"
)

const magic = "SEG1"
const width = 22
const limit = 100_000

type record struct {
	sequence uint32
	minute   int64
	meter    uint16
	reading  int32
}

type scan struct {
	records []record
	tail    int
}

type corruptRecord struct{ Offset int }

func (e *corruptRecord) Error() string { return fmt.Sprintf("corrupt record at offset %d", e.Offset) }

func encode(item record) [width]byte {
	var raw [width]byte
	binary.LittleEndian.PutUint32(raw[0:4], item.sequence)
	binary.LittleEndian.PutUint64(raw[4:12], uint64(item.minute))
	binary.LittleEndian.PutUint16(raw[12:14], item.meter)
	binary.LittleEndian.PutUint32(raw[14:18], uint32(item.reading))
	binary.LittleEndian.PutUint32(raw[18:22], crc32.ChecksumIEEE(raw[:18]))
	return raw
}

func readAll(source io.Reader) (scan, error) {
	var head [len(magic)]byte
	if _, err := io.ReadFull(source, head[:]); err != nil || !bytes.Equal(head[:], []byte(magic)) {
		return scan{}, fmt.Errorf("invalid segment header")
	}
	var report scan
	var raw [width]byte
	for {
		n, err := io.ReadFull(source, raw[:])
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			report.tail = n
			return report, nil
		}
		if err != nil {
			return scan{}, err
		}
		index := len(report.records)
		if index >= limit {
			return scan{}, fmt.Errorf("segment exceeds %d records", limit)
		}
		seq := binary.LittleEndian.Uint32(raw[0:4])
		if crc32.ChecksumIEEE(raw[:18]) != binary.LittleEndian.Uint32(raw[18:22]) || seq != uint32(index+1) {
			return report, &corruptRecord{Offset: len(magic) + index*width}
		}
		report.records = append(report.records, record{seq, int64(binary.LittleEndian.Uint64(raw[4:12])),
			binary.LittleEndian.Uint16(raw[12:14]), int32(binary.LittleEndian.Uint32(raw[14:18]))})
	}
}

type inspection struct {
	Status       string `json:"status"`
	ValidRecords int    `json:"validRecords"`
	ValidBytes   int    `json:"validBytes"`
	TailBytes    int    `json:"tailBytes"`
}

func inspectSegment(path string) (inspection, error) {
	file, err := os.Open(path)
	if err != nil {
		return inspection{}, err
	}
	defer file.Close()
	report, err := readAll(file)
	result := inspection{
		Status: "Clean", ValidRecords: len(report.records),
		ValidBytes: len(magic) + len(report.records)*width, TailBytes: report.tail,
	}
	var corrupt *corruptRecord
	if errors.As(err, &corrupt) {
		result.Status = "Corrupt record"
		result.ValidBytes = corrupt.Offset
	} else if err != nil {
		return inspection{}, err
	} else if report.tail > 0 {
		result.Status = "Incomplete tail"
	}
	return result, nil
}

type segment struct {
	file    *os.File
	records []record
	tail    int
	failed  bool
}

func recoverFile(path string) (*segment, error) {
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return nil, err
	}
	ready := false
	defer func() {
		if !ready {
			_ = file.Close()
		}
	}()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() == 0 {
		if _, err = file.WriteString(magic); err != nil {
			return nil, err
		}
		if err = file.Sync(); err != nil {
			return nil, err
		}
		if _, err = file.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
	}
	report, err := readAll(file)
	if err != nil {
		return nil, err
	}
	length := int64(len(magic) + len(report.records)*width)
	if report.tail > 0 {
		if err = file.Truncate(length); err != nil {
			return nil, err
		}
		if err = file.Sync(); err != nil {
			return nil, err
		}
	}
	if _, err = file.Seek(length, io.SeekStart); err != nil {
		return nil, err
	}
	ready = true
	return &segment{file: file, records: report.records, tail: report.tail}, nil
}

func (s *segment) append(minute int64, meter uint16, reading int32) error {
	if s.failed || len(s.records) >= limit {
		return fmt.Errorf("segment is unavailable for writes")
	}
	point := record{uint32(len(s.records) + 1), minute, meter, reading}
	raw := encode(point)
	if _, err := s.file.Write(raw[:]); err != nil {
		s.failed = true
		return err
	}
	if err := s.file.Sync(); err != nil {
		s.failed = true
		return err
	}
	s.records = append(s.records, point)
	return nil
}

func (s *segment) query(meter uint16, start, end int64) []record {
	rows := make([]record, 0)
	for _, item := range s.records {
		if item.meter == meter && item.minute >= start && item.minute < end {
			rows = append(rows, item)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].minute < rows[j].minute })
	return rows
}
