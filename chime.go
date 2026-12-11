package main

import (
	"encoding/binary"
	"log"
	"math"
	"os"
	"os/exec"
	"sync"
)

// chimeSampleRate is the sample rate used for the generated completion chime.
const chimeSampleRate = 44100

// chimePlayer renders the completion chime as a temporary WAV file and plays it
// with the first available system audio player. It exists so the chime keeps
// working when the WebKit window is unfocused or occluded, where the Web Audio
// API is suspended by the webview.
type chimePlayer struct {
	mu          sync.Mutex
	command     []string
	resolved    bool
	loggedNoCmd bool
}

func newChimePlayer() *chimePlayer {
	return &chimePlayer{}
}

// Play renders and plays the chime for a completed focus session or break.
// Failures are logged and never block the timer.
func (c *chimePlayer) Play(completedFocus bool) {
	if c == nil {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.resolved {
		c.command = resolveChimeCommand()
		c.resolved = true
		if c.command == nil && !c.loggedNoCmd {
			log.Printf("completion chime unavailable: no audio player found (tried pw-play, paplay, canberra-gtk-play, aplay, ffplay)")
			c.loggedNoCmd = true
		}
	}
	if c.command == nil {
		return
	}

	f, err := os.CreateTemp("", "pomodoro-chime-*.wav")
	if err != nil {
		log.Printf("writing completion chime: %v", err)
		return
	}
	// Best-effort cleanup: remove the file after playback or if writing fails.
	cleanup := func() {
		_ = os.Remove(f.Name())
	}

	if _, err := f.Write(chimeWAV(completedFocus)); err != nil {
		log.Printf("writing completion chime: %v", err)
		_ = f.Close()
		cleanup()
		return
	}
	if err := f.Close(); err != nil {
		log.Printf("writing completion chime: %v", err)
		cleanup()
		return
	}

	args := append(append([]string{}, c.command[1:]...), f.Name())
	cmd := exec.Command(c.command[0], args...)
	if err := cmd.Start(); err != nil {
		log.Printf("playing completion chime with %s: %v", c.command[0], err)
		cleanup()
		return
	}

	go func() {
		_ = cmd.Wait()
		cleanup()
	}()
}

// chimeCommand describes a supported audio player and the flags it needs before
// the WAV path.
type chimeCommand struct {
	name string
	args []string
}

// Ordered by preference. The candidates cover PipeWire, PulseAudio, the
// freedesktop sound theme helper, ALSA, and finally ffmpeg's player.
var chimeCommands = []chimeCommand{
	{name: "pw-play"},
	{name: "paplay"},
	{name: "canberra-gtk-play", args: []string{"-f"}},
	{name: "aplay", args: []string{"-q"}},
	{name: "ffplay", args: []string{"-nodisp", "-autoexit", "-loglevel", "quiet"}},
}

func resolveChimeCommand() []string {
	for _, candidate := range chimeCommands {
		path, err := exec.LookPath(candidate.name)
		if err != nil {
			continue
		}
		return append([]string{path}, candidate.args...)
	}
	return nil
}

// chimeWAV renders the same note sequence the frontend used to synthesize with
// the Web Audio API: an ascending arpeggio for a completed focus session and a
// descending one for a completed break.
func chimeWAV(completedFocus bool) []byte {
	notes := []float64{523.25, 659.25, 783.99, 1046.5}
	if !completedFocus {
		notes = []float64{783.99, 659.25, 523.25}
	}

	const (
		spacing    = 0.16 // seconds between note starts
		noteLength = 0.55 // seconds until a note has decayed to silence
		startDelay = 0.03
		attack     = 0.02
		amplitude  = 0.14
	)

	totalSeconds := startDelay + float64(len(notes)-1)*spacing + noteLength
	samples := make([]int16, int(math.Ceil(totalSeconds*chimeSampleRate)))

	for index, frequency := range notes {
		startSample := int(math.Round((startDelay + float64(index)*spacing) * chimeSampleRate))
		noteSamples := int(math.Round(noteLength * chimeSampleRate))

		for offset := 0; offset < noteSamples && startSample+offset < len(samples); offset++ {
			at := float64(offset) / chimeSampleRate
			var envelope float64
			if at < attack {
				envelope = 0.0001 + (amplitude-0.0001)*(at/attack)
			} else {
				decay := (at - attack) / (noteLength - attack)
				envelope = amplitude * math.Pow(0.0001/amplitude, decay)
			}

			value := envelope * math.Sin(2*math.Pi*frequency*at)
			samples[startSample+offset] += int16(math.Max(-1, math.Min(1, value)) * 32767)
		}
	}

	dataSize := len(samples) * 2
	buf := make([]byte, 44+dataSize)

	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(36+dataSize))
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)                // fmt chunk size
	binary.LittleEndian.PutUint16(buf[20:22], 1)                 // PCM
	binary.LittleEndian.PutUint16(buf[22:24], 1)                 // mono
	binary.LittleEndian.PutUint32(buf[24:28], chimeSampleRate)   // sample rate
	binary.LittleEndian.PutUint32(buf[28:32], chimeSampleRate*2) // byte rate
	binary.LittleEndian.PutUint16(buf[32:34], 2)                 // block align
	binary.LittleEndian.PutUint16(buf[34:36], 16)                // bits per sample
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], uint32(dataSize))

	for index, sample := range samples {
		binary.LittleEndian.PutUint16(buf[44+index*2:], uint16(sample))
	}

	return buf
}
