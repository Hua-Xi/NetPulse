// Package cctvwall publishes bounded local previews for an operator-selected camera.
package cctvwall

import (
	"bytes"
	"errors"
	"fmt"
	"github.com/bluenviron/mediacommon/pkg/codecs/h264"
	"github.com/bluenviron/mediacommon/pkg/formats/fmp4"
	"github.com/bluenviron/mediacommon/pkg/formats/fmp4/seekablebuffer"
	"time"
)

type packet struct {
	mode, codec string
	w, h        int
	init, data  []byte
	key         bool
}
type mux struct {
	sps, pps, init  []byte
	dts             *h264.DTSExtractor
	first, previous int64
	pending         *fmp4.PartSample
	seq             uint32
	w, h            int
	codec           string
}

func (m *mux) push(au [][]byte, pts int64, send func(packet)) error {
	key, picture := false, false
	for _, nal := range au {
		if len(nal) == 0 {
			continue
		}
		switch nal[0] & 31 {
		case 7:
			if m.init != nil && !bytes.Equal(m.sps, nal) {
				return errors.New("视频编码参数已改变，请重新打开预览")
			}
			m.sps = nal
		case 8:
			if m.init != nil && !bytes.Equal(m.pps, nal) {
				return errors.New("视频编码参数已改变，请重新打开预览")
			}
			m.pps = nal
		case 5:
			key = true
			picture = true
		case 1:
			picture = true
		}
	}
	if !picture {
		return nil
	}
	if m.init == nil {
		if !key || len(m.sps) < 4 || len(m.pps) == 0 {
			return nil
		}
		var s h264.SPS
		if e := s.Unmarshal(m.sps); e != nil {
			return e
		}
		m.w, m.h = s.Width(), s.Height()
		m.codec = fmt.Sprintf("avc1.%02X%02X%02X", m.sps[1], m.sps[2], m.sps[3])
		var b seekablebuffer.Buffer
		init := fmp4.Init{Tracks: []*fmp4.InitTrack{{ID: 1, TimeScale: 90000, Codec: &fmp4.CodecH264{SPS: m.sps, PPS: m.pps}}}}
		if e := init.Marshal(&b); e != nil {
			return e
		}
		m.init = b.Bytes()
		m.dts = h264.NewDTSExtractor()
		au = append([][]byte{m.sps, m.pps}, au...)
	}
	d, e := m.dts.Extract(au, time.Duration(pts)*time.Second/90000)
	if e != nil {
		return e
	}
	ticks := d.Nanoseconds() * 90 / 1000000
	if m.pending == nil {
		m.first = ticks
	} else {
		duration := ticks - m.previous
		if duration <= 0 || duration > 90000*10 {
			return errors.New("摄像头时间戳不连续")
		}
		m.pending.Duration = uint32(duration)
		m.seq++
		part := fmp4.Part{SequenceNumber: m.seq, Tracks: []*fmp4.PartTrack{{ID: 1, BaseTime: uint64(m.previous - m.first), Samples: []*fmp4.PartSample{m.pending}}}}
		var b seekablebuffer.Buffer
		if e = part.Marshal(&b); e != nil {
			return e
		}
		send(packet{"fMP4", m.codec, m.w, m.h, m.init, b.Bytes(), !m.pending.IsNonSyncSample})
	}
	m.pending, e = fmp4.NewPartSampleH26x(int32(pts-ticks), key, au)
	m.previous = ticks
	return e
}
