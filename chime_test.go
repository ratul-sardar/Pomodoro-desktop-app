package main

import (
	"encoding/binary"
	"testing"
)

func TestChimeWAVIsValidPCM(t *testing.T) {
	for _, completedFocus := range []bool{true, false} {
		data := chimeWAV(completedFocus)
		if len(data) < 44 {
			t.Fatalf("wav is too short: %d bytes", len(data))
		}
		if got := string(data[0:4]); got != "RIFF" {
			t.Fatalf("RIFF marker = %q", got)
		}
		if got := string(data[8:12]); got != "WAVE" {
			t.Fatalf("WAVE marker = %q", got)
		}
		if got := string(data[12:16]); got != "fmt " {
			t.Fatalf("fmt marker = %q", got)
		}
		if got := string(data[36:40]); got != "data" {
			t.Fatalf("data marker = %q", got)
		}
		if got := binary.LittleEndian.Uint16(data[20:22]); got != 1 {
			t.Fatalf("audio format = %d, want PCM", got)
		}
		if got := binary.LittleEndian.Uint16(data[22:24]); got != 1 {
			t.Fatalf("channels = %d, want mono", got)
		}
		if got := binary.LittleEndian.Uint32(data[24:28]); got != chimeSampleRate {
			t.Fatalf("sample rate = %d, want %d", got, chimeSampleRate)
		}

		dataSize := int(binary.LittleEndian.Uint32(data[40:44]))
		if dataSize == 0 {
			t.Fatal("empty audio payload")
		}
		if len(data) != 44+dataSize {
			t.Fatalf("payload size = %d, file length = %d", dataSize, len(data))
		}

		nonZero := false
		for offset := 44; offset+1 < len(data); offset += 2 {
			if binary.LittleEndian.Uint16(data[offset:offset+2]) != 0 {
				nonZero = true
				break
			}
		}
		if !nonZero {
			t.Fatal("audio payload is silent")
		}
	}
}

func TestChimeFocusIsLongerThanBreak(t *testing.T) {
	focus := binary.LittleEndian.Uint32(chimeWAV(true)[40:44])
	breakChime := binary.LittleEndian.Uint32(chimeWAV(false)[40:44])
	if focus <= breakChime {
		t.Fatalf("focus chime payload = %d, break = %d; want focus longer", focus, breakChime)
	}
}
